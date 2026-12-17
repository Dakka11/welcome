package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

const (
	unavailable = "Unavailable"
	gib         = 1 << 30
)

type system struct {
	logo                                          artwork
	platform, arch, kernel, osName                string
	osColor                                       color
	model, modelID, chip, cores, perf, efficiency string
	packages, uptime, load, thermal               string
	thermalColor                                  color
	memory                                        int64
	used                                          *int64
	wm, theme, font, processes                    string
	gpu, gpuType                                  string
	cpuMHz, gpuMHz, gpuCores                      int
	usage                                         *float64
	displays                                      []row
	disk                                          diskStats
	shell, shellVersion, terminal                 string
	terminalFamily, terminalSize                  string
}

// One worker per independent query group, never per process or package.
// Each worker owns its output fields until Wait returns.
type queryGroup struct{ sync.WaitGroup }

func (g *queryGroup) run(query func()) {
	g.Add(1)
	go func() {
		defer g.Done()
		query()
	}()
}

func collect(network networkConfig) card {
	var public publicNetwork
	public.start(network, &client)
	var u unix.Utsname
	_ = unix.Uname(&u)
	s := system{
		platform: first(unix.ByteSliceToString(u.Sysname[:]), runtime.GOOS),
		arch:     architecture(first(unix.ByteSliceToString(u.Machine[:]), runtime.GOARCH)),
		kernel:   unix.ByteSliceToString(u.Release[:]),
		shell:    os.Getenv("SHELL"), terminal: os.Getenv("TERM_PROGRAM"),
		cores: strconv.Itoa(runtime.NumCPU()), thermalColor: muted,
	}
	if runtime.GOOS == "aix" {
		// AIX reports a machine identifier rather than an ISA, and
		// stores the major and minor version in separate fields.
		s.arch = architecture(runtime.GOARCH)
		s.kernel = join(unix.ByteSliceToString(u.Version[:]), ".", s.kernel)
	}
	var jobs queryGroup
	var local []row
	jobs.run(func() { s.disk = systemDisk() })
	jobs.run(func() { local = systemLocalAddresses() })
	s.probe(&jobs)
	// Only terminal preferences depend on the main-thread desktop probe.
	font := s.terminalFont()
	jobs.Wait()
	if seconds, ok := number(os.Getenv("WELCOME_UPTIME_SECONDS")); ok {
		s.uptime = formatUptime(seconds)
	}
	return s.renderCard(public.rows(local), font)
}

func (s *system) renderCard(network []row, terminalFont string) card {
	c := card{logo: s.logo}
	c.add("OS", s.osName, accent, s.osColor)
	c.add("Host", first(s.model, "Computer")+" ("+first(s.modelID, s.arch)+")", accent, value)
	c.add("Kernel", join(s.platform, " ", s.kernel), accent, value)
	c.add("Uptime", first(s.uptime, unavailable), accent, value)
	if s.processes != "" {
		c.add("Processes", s.processes, accent, value)
	}
	if s.packages != "" {
		c.add("Packages", s.packages, accent, value)
	}
	shell := strings.TrimSpace(sanitize(filepath.Base(first(s.shell, "sh"))))
	version := strings.TrimSpace(sanitize(s.shellVersion))
	if shell == "zsh" {
		version = first(strings.TrimSpace(sanitize(os.Getenv("ZSH_VERSION"))), version)
	}
	c.add("Shell", join(shell, " ", version), blue, value)
	termProg := strings.TrimSpace(sanitize(first(os.Getenv("TERM_PROGRAM"), os.Getenv("TERM"), "Terminal")))
	termVer := strings.TrimSpace(sanitize(os.Getenv("TERM_PROGRAM_VERSION")))
	c.add("Terminal", join(termProg, " ", termVer), blue, value)
	if terminalFont != "" {
		c.add("Term Font", terminalFont, blue, value)
	}
	c.rows = append(c.rows, s.displays...)
	if s.wm != "" {
		c.add("WM", s.wm, blue, value)
	}
	if s.theme != "" {
		c.add("Theme", s.theme, blue, value)
	}
	if s.font != "" {
		c.add("Font", s.font, blue, value)
	}
	c.hardware(s)
	c.rows = append(c.rows, network...)
	c.add("Locale", first(strings.TrimSpace(sanitize(first(os.Getenv("LC_ALL"), os.Getenv("LC_CTYPE"), os.Getenv("LANG")))), "C"), magenta, value)
	c.add("Colors", "", magenta, s.osColor)
	return c
}

func formatProcesses(processes, threads int) string {
	if processes == 0 {
		return ""
	}
	if threads == 0 {
		return strconv.Itoa(processes)
	}
	unit := "threads"
	if threads == 1 {
		unit = "thread"
	}
	return fmt.Sprintf("%d · %d %s", processes, threads, unit)
}

func readText(path string) string {
	data, _ := os.ReadFile(path)
	return strings.TrimSpace(strings.TrimRight(string(data), "\x00\n"))
}

type cpuSample struct {
	total, idle int64
	at          time.Time
}

func sample(read func() (int64, int64)) cpuSample {
	total, idle := read()
	return cpuSample{total, idle, time.Now()}
}

func (start cpuSample) usage(read func() (int64, int64)) *float64 {
	if start.total <= 0 {
		return nil
	}
	time.Sleep(50*time.Millisecond - time.Since(start.at))
	total, idle := read()
	total -= start.total
	idle -= start.idle
	if total <= 0 || idle < 0 || idle > total {
		return nil
	}
	percent := 100 * float64(total-idle) / float64(total)
	return &percent
}

func (s *system) addDisplay(name, pixels string, hz float64, primary bool) {
	fields := strings.Fields(strings.NewReplacer("x", " ", "×", " ").Replace(pixels))
	if len(fields) < 2 {
		return
	}
	text := fields[0] + "×" + fields[1]
	if hz > 0 {
		text += fmt.Sprintf(" @ %.0fHz", hz)
	}
	if primary {
		text += " *"
	}
	s.displays = append(s.displays, row{key: "Display (" + first(name, "Unknown") + ")", text: text, keyColor: blue, textColor: value})
}

func (c *card) hardware(s *system) {
	cpu := first(s.chip, s.arch, unavailable)
	_, p := number(s.perf)
	_, e := number(s.efficiency)
	if p && e {
		cpu += " (" + s.perf + "P+" + s.efficiency + "E)"
	} else if _, ok := number(s.cores); ok {
		cpu += " (" + s.cores + ")"
	}
	c.add("CPU", cpu+frequency(s.cpuMHz), violet, value)
	if gpu := s.gpu; gpu != "" {
		if s.gpuCores > 0 {
			gpu += fmt.Sprintf(" (%d)", s.gpuCores)
		}
		gpu += frequency(s.gpuMHz)
		if s.gpuType != "" {
			gpu += " [" + s.gpuType + "]"
		}
		c.add("GPU", gpu, violet, value)
	}
	c.add("Load Avg", first(s.load, unavailable), green, value)
	cpuText, cpuPercent := unavailable, 0
	if s.usage != nil {
		cpuText = fmt.Sprintf("%.1f%%", *s.usage)
		cpuPercent = int(math.RoundToEven(*s.usage*10) / 10)
	}
	memText, memPercent := unavailable, 0
	if s.used != nil && s.memory > 0 {
		memPercent = int(*s.used * 100 / s.memory)
		if s.memory < gib {
			const mib = 1 << 20
			memText = fmt.Sprintf("%d/%d MiB · %d%%", *s.used/mib, max(int64(1), (s.memory+mib/2)/mib), memPercent)
		} else {
			memText = fmt.Sprintf("%.1f/%d GiB · %d%%", float64(*s.used)/gib, (s.memory+gib/2)/gib, memPercent)
		}
	}
	c.rows = append(c.rows, resource("CPU Use", cpuText, cpuPercent, 85, "┌"), resource("Memory", memText, memPercent, 90, "├"), s.disk.row())
	c.add("Thermal", first(s.thermal, unavailable), green, s.thermalColor)
}

func frequency(mhz int) string {
	if mhz > 0 {
		return fmt.Sprintf(" @ %.2f GHz", float64(mhz)/1000)
	}
	return ""
}

func resource(key, text string, percent, threshold int, rail string) row {
	c := success
	if percent >= threshold {
		c = warning
	}
	return row{key: key, text: text, keyColor: green, textColor: c, rail: rail, percent: percent}
}

type diskStats struct {
	total, used, available int64
}

func (d diskStats) row() row {
	used := d.used
	if d.total <= 0 || used < 0 || used > d.total {
		return resource("Disk (/)", unavailable, 0, 90, "└")
	}
	// df rounds up and excludes reserved blocks from usable space.
	percent := int(math.Ceil(100 * float64(used) / float64(max(1, used+d.available))))
	text := fmt.Sprintf("%.2f/%.2f GiB", float64(used)/gib, float64(d.total)/gib)
	return resource("Disk (/)", text, percent, 90, "└")
}

func (s *system) availableMemory(available int64) {
	if s.memory > 0 && available >= 0 && available <= s.memory {
		used := s.memory - available
		s.used = &used
	}
}

func uptimeSince(start, now int64) string {
	if start <= 0 || start > now {
		return ""
	}
	return formatUptime(now - start)
}

func formatUptime(seconds int64) string {
	if seconds < 60 {
		return "less than a minute"
	}
	var parts []string
	for i, n := range []int64{seconds / 86400, seconds / 3600 % 24, seconds / 60 % 60} {
		if n > 0 {
			unit := []string{"day", "hour", "minute"}[i]
			if n != 1 {
				unit += "s"
			}
			parts = append(parts, fmt.Sprintf("%d %s", n, unit))
		}
	}
	return strings.Join(parts, " · ")
}

func number(text string) (int64, bool) {
	n, err := strconv.ParseUint(text, 10, 63)
	return int64(n), err == nil
}

func field(text string, keys ...string) string {
	for _, line := range strings.Split(text, "\n") {
		key, v, ok := strings.Cut(line, ":")
		if ok {
			for _, k := range keys {
				if strings.TrimSpace(key) == k {
					return strings.TrimSpace(v)
				}
			}
		}
	}
	return ""
}

func loadAvg(line string) string {
	fields := strings.Fields(strings.Trim(line, "{} "))
	if len(fields) < 3 {
		return ""
	}
	return fmt.Sprintf("1m: %s · 5m: %s · 15m: %s", fields[0], fields[1], fields[2])
}

func architecture(arch string) string {
	switch arch {
	case "arm64", "aarch64":
		return "ARM64"
	case "x86_64", "amd64":
		return "x86-64"
	case "i386", "i486", "i586", "i686":
		return "x86"
	case "armv6l":
		return "ARMv6"
	case "ppc64le":
		return "PowerPC 64 LE"
	case "ppc64":
		return "PowerPC 64"
	case "riscv64":
		return "RISC-V 64"
	case "s390x":
		return "IBM Z"
	}
	if strings.HasPrefix(arch, "armv7") {
		return "ARMv7"
	}
	return first(arch, "unknown")
}

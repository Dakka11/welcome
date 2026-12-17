//go:build linux

package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

func dmiValue(path string) string {
	v := strings.TrimSpace(readText(path))
	switch strings.ToLower(v) {
	case "", "to be filled by o.e.m.", "default string", "system product name",
		"system manufacturer", "system version", "not specified", "none", "n/a",
		"unknown", "chassis":
		return ""
	}
	return v
}

func readOSRelease() map[string]string {
	var text string
	if path := os.Getenv("WELCOME_OS_RELEASE_FILE"); path != "" {
		text = readText(path)
	} else {
		text = first(readText("/etc/os-release"), readText("/usr/lib/os-release"))
	}
	release := map[string]string{}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if k, v, ok := strings.Cut(line, "="); ok {
			release[k] = strings.Trim(v, `"'`)
		}
	}
	return release
}

func linuxMaxCPUMHz(sys string) int {
	var maxKHz int64
	for _, pattern := range []string{
		"devices/system/cpu/cpu*/cpufreq/cpuinfo_max_freq",
		"devices/system/cpu/cpu*/cpufreq/scaling_max_freq",
	} {
		files, _ := filepath.Glob(filepath.Join(sys, pattern))
		for _, path := range files {
			if khz, ok := number(readText(path)); ok {
				maxKHz = max(maxKHz, khz)
			}
		}
		if maxKHz > 0 {
			break
		}
	}
	return int(maxKHz / 1000)
}

func linuxThermal(sys string) (string, color) {
	var hottest int64
	zones, _ := filepath.Glob(filepath.Join(sys, "class/thermal/thermal_zone*/temp"))
	for _, path := range zones {
		if temp, ok := number(readText(path)); ok && temp > 0 && temp < 150000 {
			hottest = max(hottest, temp)
		}
	}
	if hottest == 0 {
		var preferred, fallback int64
		hwmons, _ := filepath.Glob(filepath.Join(sys, "class/hwmon/hwmon*"))
		for _, dir := range hwmons {
			name := strings.ToLower(readText(filepath.Join(dir, "name")))
			isCPU := name == "coretemp" || name == "k10temp" || name == "zenpower" || name == "cpu_thermal" || name == "acpitz"
			inputs, _ := filepath.Glob(filepath.Join(dir, "temp*_input"))
			for _, path := range inputs {
				if temp, ok := number(readText(path)); ok && temp > 0 && temp < 150000 {
					fallback = max(fallback, temp)
					if isCPU {
						preferred = max(preferred, temp)
					}
				}
			}
		}
		hottest = preferred
		if hottest == 0 {
			hottest = fallback
		}
	}
	if hottest <= 0 {
		return "", muted
	}
	c := success
	if hottest >= 85000 {
		c = warning
	}
	return fmt.Sprintf("%d°C", hottest/1000), c
}

func (s *system) probe(jobs *queryGroup) {
	proc := first(os.Getenv("WELCOME_PROC_ROOT"), "/proc")
	sys := first(os.Getenv("WELCOME_SYS_ROOT"), "/sys")
	stat := filepath.Join(proc, "stat")
	read := func() (int64, int64) { return ticks(readText(stat)) }
	start := sample(read)
	jobs.run(func() { s.usage = start.usage(read) })
	jobs.run(func() { s.linuxMemory(proc) })
	jobs.run(func() { s.packages = linuxPackages() })
	jobs.run(func() { s.processes = linuxProcesses(proc) })
	jobs.run(func() { s.linuxDesktop(sys) })

	seconds, _, _ := strings.Cut(readText(filepath.Join(proc, "uptime")), " ")
	if up, err := strconv.ParseFloat(seconds, 64); err == nil && up >= 0 {
		s.uptime = formatUptime(int64(math.RoundToEven(up)))
	}
	if s.shell == "" {
		s.shell = readText(filepath.Join(proc, strconv.Itoa(os.Getppid()), "comm"))
	}
	release := readOSRelease()
	s.osName = first(release["NAME"], "Linux") + " " + first(release["VERSION_ID"], "rolling")
	if code := []rune(release["VERSION_CODENAME"]); len(code) > 0 {
		code[0] = unicode.ToUpper(code[0])
		s.osName += " (" + string(code) + ")"
	}
	s.osName += " " + s.arch
	s.osColor, s.logo.compact = linuxArt(strings.ToLower(release["ID"]))
	s.logo.gradient = []color{s.osColor, accent, blue, indigo, purple}
	dmi := filepath.Join(sys, "devices/virtual/dmi/id")
	s.model = first(dmiValue(filepath.Join(dmi, "product_name")), dmiValue(filepath.Join(dmi, "board_name")))
	s.modelID = first(dmiValue(filepath.Join(dmi, "sys_vendor")), dmiValue(filepath.Join(dmi, "board_vendor")))
	if s.model == "" {
		s.model, s.modelID = readText(filepath.Join(proc, "device-tree/model")), "Device Tree"
	}
	if s.model == "" {
		s.model, s.modelID = "Linux system", s.arch
	}
	info := readText(filepath.Join(proc, "cpuinfo"))
	s.chip = field(info, "Hardware", "model name", "Processor", "cpu model")
	cores := map[string]bool{}
	logical := 0
	for _, cpu := range strings.Split(info, "\n\n") {
		if field(cpu, "processor") != "" {
			logical++
		}
		if id := field(cpu, "core id"); id != "" {
			cores[field(cpu, "physical id")+":"+id] = true
		}
	}
	if len(cores) > 0 {
		s.cores = strconv.Itoa(len(cores))
	} else if logical > 0 {
		s.cores = strconv.Itoa(logical)
	}
	s.cpuMHz = linuxMaxCPUMHz(sys)
	s.load = loadAvg(readText(filepath.Join(proc, "loadavg")))
	s.thermal, s.thermalColor = linuxThermal(sys)
}

func (s *system) linuxMemory(proc string) {
	mem := readText(filepath.Join(proc, "meminfo"))
	kb := func(key string) int64 {
		v, _, _ := strings.Cut(field(mem, key), " ")
		n, _ := number(v)
		return n
	}
	s.memory = kb("MemTotal") * 1024
	if field(mem, "MemAvailable") != "" {
		s.availableMemory(kb("MemAvailable") * 1024)
	}
}

func linuxProcesses(proc string) string {
	processes, threads := 0, 0
	entries, _ := os.ReadDir(proc)
	for _, entry := range entries {
		if _, ok := number(entry.Name()); ok && entry.IsDir() {
			processes++
			// The parenthesized command (field 2) can contain spaces and ')'.
			stat := readText(filepath.Join(proc, entry.Name(), "stat"))
			fields := strings.Fields(stat[strings.LastIndexByte(stat, ')')+1:])
			if len(fields) >= 18 {
				n, _ := strconv.Atoi(fields[17])
				threads += n
			}
		}
	}
	return formatProcesses(processes, threads)
}

func ticks(stat string) (total, idle int64) {
	line, _, _ := strings.Cut(stat, "\n")
	fields := strings.Fields(line)
	if len(fields) < 5 || fields[0] != "cpu" {
		return 0, 0
	}
	for i, v := range fields[1:min(9, len(fields))] {
		n, _ := number(v)
		total += n
		if i == 3 || i == 4 {
			idle += n
		}
	}
	return total, idle
}

func linuxBrewCount() string {
	for _, prefix := range []string{os.Getenv("HOMEBREW_PREFIX"), "/home/linuxbrew/.linuxbrew"} {
		if prefix == "" {
			continue
		}
		entries, err := os.ReadDir(filepath.Join(prefix, "Cellar"))
		if err != nil {
			continue
		}
		n := 0
		for _, entry := range entries {
			if strings.HasPrefix(entry.Name(), ".") {
				continue
			}
			if entry.IsDir() {
				n++
			} else if entry.Type()&os.ModeSymlink != 0 {
				if info, err := os.Stat(filepath.Join(prefix, "Cellar", entry.Name())); err == nil && info.IsDir() {
					n++
				}
			}
		}
		if n > 0 {
			return fmt.Sprintf("%d brew", n)
		}
	}
	return ""
}

func linuxPackages() string {
	var parts []string
	if status := readText("/var/lib/dpkg/status"); status != "" {
		parts = append(parts, fmt.Sprintf("%d dpkg", strings.Count(status, "Status: install ok installed")+strings.Count(status, "Status: hold ok installed")))
	} else {
		for _, path := range []string{"/usr/lib/sysimage/rpm/rpmdb.sqlite", "/var/lib/rpm/rpmdb.sqlite"} {
			if count := sqlitePackages(path, "rpm"); count != "" {
				parts = append(parts, count)
				break
			}
		}
	}
	if len(parts) == 0 {
		if dirs, err := os.ReadDir("/var/lib/pacman/local"); err == nil {
			n := 0
			for _, entry := range dirs {
				if entry.IsDir() {
					n++
				}
			}
			parts = append(parts, fmt.Sprintf("%d pacman", n))
		} else if db := readText("/lib/apk/db/installed"); db != "" {
			parts = append(parts, fmt.Sprintf("%d apk", strings.Count("\n"+db, "\nP:")))
		}
	}
	if brew := linuxBrewCount(); brew != "" {
		parts = append(parts, brew)
	}
	return strings.Join(parts, " · ")
}

func linuxGPU(drm string) string {
	cards, _ := filepath.Glob(filepath.Join(drm, "card[0-9]*/device"))
	sort.Strings(cards)
	var fallback string
	for _, dev := range cards {
		if name := readText(filepath.Join(dev, "product_name")); name != "" {
			return name
		}
		for _, line := range strings.Split(readText(filepath.Join(dev, "uevent")), "\n") {
			if driver, ok := strings.CutPrefix(line, "DRIVER="); ok && driver != "" {
				if driver != "simple-framebuffer" {
					return driver
				}
				fallback = first(fallback, driver)
			}
		}
	}
	return fallback
}

func (s *system) linuxDesktop(sys string) {
	s.wm = first(os.Getenv("XDG_CURRENT_DESKTOP"), os.Getenv("DESKTOP_SESSION"))
	s.theme = os.Getenv("GTK_THEME")
	if config := xdgConfigDir(); config != "" {
		settings := readText(filepath.Join(config, "gtk-3.0/settings.ini"))
		for _, line := range strings.Split(settings, "\n") {
			k, v, _ := strings.Cut(line, "=")
			switch strings.TrimSpace(k) {
			case "gtk-theme-name":
				s.theme = first(s.theme, strings.TrimSpace(v))
			case "gtk-font-name":
				s.font = strings.TrimSpace(v)
			}
		}
	}
	drm := filepath.Join(sys, "class/drm")
	outputs, _ := filepath.Glob(filepath.Join(drm, "card*-*/status"))
	sort.Strings(outputs)
	for _, path := range outputs {
		if readText(path) != "connected" {
			continue
		}
		dir := filepath.Dir(path)
		_, name, _ := strings.Cut(filepath.Base(dir), "-")
		pixels, _, _ := strings.Cut(readText(filepath.Join(dir, "modes")), "\n")
		rate, _ := strconv.ParseFloat(readText(filepath.Join(dir, "vrefresh")), 64)
		s.addDisplay(name, pixels, rate, len(s.displays) == 0)
	}
	s.gpu = linuxGPU(drm)
}

func linuxArt(id string) (color, string) {
	if strings.HasPrefix(id, "opensuse") {
		id = "suse"
	}
	switch id {
	case "ubuntu", "pop", "elementary":
		return warning, "    ███    \n  ██   ██  \n ██  █  ██ \n  ██   ██  \n    ███    "
	case "debian", "kali", "raspbian":
		return magenta, "   █████   \n ██     ██ \n██  ███    \n██    ███  \n ██████    "
	case "fedora":
		return blue, " ████████ \n ██       \n ██████   \n ██       \n ██       "
	case "arch", "endeavouros":
		return accent, "     ██     \n    ████    \n   ██  ██   \n  ████████  \n ██      ██ "
	case "suse", "sles":
		return green, " ████████  \n██         \n ███████   \n        ██ \n████████   "
	case "rhel", "centos", "rocky", "almalinux", "ol":
		return warning, "   ██████   \n ██████████ \n████████████\n   ██████   \n  ██    ██  "
	case "linuxmint", "mint":
		return green, "██        ██\n███      ███\n██ ██████ ██\n██ ██  ██ ██\n██        ██"
	case "alpine":
		return blue, "     ██     \n    ████    \n ██ ██  ██  \n███████████ \n   ██  ██   "
	case "nixos":
		return accent, " ██  ██  ██ \n  ██ ██ ██  \n████████████\n  ██ ██ ██  \n ██  ██  ██ "
	case "manjaro":
		return green, "████  ██  ██\n████  ██  ██\n  ██  ██  ██\n  ██  ██  ██\n  ██  ██  ██"
	default:
		return value, "    ████    \n   ██████   \n   ██  ██   \n  ████████  \n ██ ████ ██ "
	}
}

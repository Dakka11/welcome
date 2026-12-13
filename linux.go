//go:build linux

package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
)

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
	release := map[string]string{}
	for _, line := range strings.Split(readText(first(os.Getenv("WELCOME_OS_RELEASE_FILE"), "/etc/os-release")), "\n") {
		if k, v, ok := strings.Cut(line, "="); ok {
			release[k] = strings.Trim(v, `"'`)
		}
	}
	s.osName = first(release["NAME"], "Linux") + " " + first(release["VERSION_ID"], "rolling")
	if code := []rune(release["VERSION_CODENAME"]); len(code) > 0 {
		code[0] = unicode.ToUpper(code[0])
		s.osName += " (" + string(code) + ")"
	}
	s.osName += " " + s.arch
	s.osColor, s.logo.compact = linuxArt(strings.ToLower(release["ID"]))
	s.logo.gradient = []color{s.osColor, accent, blue, indigo, purple}
	dmi := filepath.Join(sys, "devices/virtual/dmi/id")
	s.model = readText(filepath.Join(dmi, "product_name"))
	s.modelID = readText(filepath.Join(dmi, "sys_vendor"))
	if s.model == "" {
		s.model, s.modelID = readText(filepath.Join(proc, "device-tree/model")), "Device Tree"
	}
	if s.model == "" {
		s.model, s.modelID = "Linux system", s.arch
	}
	info := readText(filepath.Join(proc, "cpuinfo"))
	s.chip = field(info, "Hardware", "model name")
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
	mhz, _ := number(readText(filepath.Join(sys, "devices/system/cpu/cpu0/cpufreq/cpuinfo_max_freq")))
	s.cpuMHz = int(mhz / 1000)
	s.load = loadAvg(readText(filepath.Join(proc, "loadavg")))
	var hottest int64
	zones, _ := filepath.Glob(filepath.Join(sys, "class/thermal/thermal_zone*/temp"))
	for _, path := range zones {
		temp, _ := number(readText(path))
		hottest = max(hottest, temp)
	}
	if hottest > 0 {
		s.thermal, s.thermalColor = fmt.Sprintf("%d°C", hottest/1000), success
		if hottest >= 85000 {
			s.thermalColor = warning
		}
	}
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
	if processes == 0 {
		return ""
	}
	return fmt.Sprintf(`{"processes":%d,"threads":%d}`, processes, threads)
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

func linuxPackages() string {
	if status := readText("/var/lib/dpkg/status"); status != "" {
		return fmt.Sprintf("%d dpkg", strings.Count(status, "Status: install ok installed")+strings.Count(status, "Status: hold ok installed"))
	}
	for _, path := range []string{"/usr/lib/sysimage/rpm/rpmdb.sqlite", "/var/lib/rpm/rpmdb.sqlite"} {
		if count := sqlitePackages(path, "rpm"); count != "" {
			return count
		}
	}
	if dirs, err := os.ReadDir("/var/lib/pacman/local"); err == nil {
		n := 0
		for _, entry := range dirs {
			if entry.IsDir() {
				n++
			}
		}
		return fmt.Sprintf("%d pacman", n)
	}
	if db := readText("/lib/apk/db/installed"); db != "" {
		return fmt.Sprintf("%d apk", strings.Count("\n"+db, "\nP:"))
	}
	return ""
}

func (s *system) linuxDesktop(sys string) {
	s.wm = first(os.Getenv("XDG_CURRENT_DESKTOP"), os.Getenv("DESKTOP_SESSION"))
	s.theme = os.Getenv("GTK_THEME")
	home, _ := os.UserHomeDir()
	config := first(os.Getenv("XDG_CONFIG_HOME"), filepath.Join(home, ".config"))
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
	drm := filepath.Join(sys, "class/drm")
	outputs, _ := filepath.Glob(filepath.Join(drm, "card*-*/status"))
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
	dev := filepath.Join(drm, "card0/device")
	s.gpu = readText(filepath.Join(dev, "product_name"))
	if s.gpu == "" {
		for _, line := range strings.Split(readText(filepath.Join(dev, "uevent")), "\n") {
			if driver, ok := strings.CutPrefix(line, "DRIVER="); ok {
				s.gpu = driver
			}
		}
	}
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

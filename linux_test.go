//go:build linux

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestLinuxProbes(t *testing.T) {
	root := t.TempDir()
	proc := filepath.Join(root, "proc")
	sys := filepath.Join(root, "sys")
	osRelease := filepath.Join(root, "os-release")

	writeFile(t, filepath.Join(proc, "stat"), "cpu  100 10 50 800 40 0 0 0 5 1\n")
	writeFile(t, filepath.Join(proc, "uptime"), "93720.4 1000.0\n")
	writeFile(t, filepath.Join(proc, "loadavg"), "1.25 1.10 0.95 2/300 42\n")
	writeFile(t, filepath.Join(proc, "meminfo"), "MemTotal:       16777216 kB\nMemAvailable:    8388608 kB\n")
	writeFile(t, filepath.Join(proc, "cpuinfo"),
		"processor\t: 0\nphysical id\t: 0\ncore id\t\t: 0\nmodel name\t: Test Ryzen\n\n"+
			"processor\t: 1\nphysical id\t: 0\ncore id\t\t: 0\nmodel name\t: Test Ryzen\n\n"+
			"processor\t: 2\nphysical id\t: 0\ncore id\t\t: 1\nmodel name\t: Test Ryzen\n")
	// Process with spaces and ')' in comm, 3 threads (field 20 -> index 17 after ')').
	writeFile(t, filepath.Join(proc, "100", "stat"), "100 (my (proc) name) S 1 1 1 0 -1 0 0 0 0 0 0 0 0 0 20 0 3 0 10\n")
	writeFile(t, filepath.Join(proc, "200", "stat"), "200 (init) S 0 0 0 0 -1 0 0 0 0 0 0 0 0 0 20 0 1 0 10\n")

	writeFile(t, osRelease, "# comment\nNAME=\"Debian GNU/Linux\"\nID=debian\nVERSION_ID=\"13\"\nVERSION_CODENAME=trixie\n")

	// OEM placeholder product_name must fall back to board_name.
	writeFile(t, filepath.Join(sys, "devices/virtual/dmi/id/product_name"), "To Be Filled By O.E.M.\n")
	writeFile(t, filepath.Join(sys, "devices/virtual/dmi/id/board_name"), "B650 Pro\n")
	writeFile(t, filepath.Join(sys, "devices/virtual/dmi/id/sys_vendor"), "Default string\n")
	writeFile(t, filepath.Join(sys, "devices/virtual/dmi/id/board_vendor"), "BoardCo\n")

	// Multi-CPU frequency: cpu1 is faster than cpu0 (big.LITTLE / hybrid).
	writeFile(t, filepath.Join(sys, "devices/system/cpu/cpu0/cpufreq/cpuinfo_max_freq"), "2000000\n")
	writeFile(t, filepath.Join(sys, "devices/system/cpu/cpu1/cpufreq/cpuinfo_max_freq"), "4500000\n")

	// hwmon fallback when thermal_zone is absent.
	writeFile(t, filepath.Join(sys, "class/hwmon/hwmon0/name"), "k10temp\n")
	writeFile(t, filepath.Join(sys, "class/hwmon/hwmon0/temp1_input"), "54300\n")

	// DRM: card0 is simple-framebuffer, card1 is amdgpu; connected display on HDMI-A-1.
	writeFile(t, filepath.Join(sys, "class/drm/card0/device/uevent"), "DRIVER=simple-framebuffer\n")
	writeFile(t, filepath.Join(sys, "class/drm/card1/device/uevent"), "DRIVER=amdgpu\n")
	writeFile(t, filepath.Join(sys, "class/drm/card1-HDMI-A-1/status"), "connected\n")
	writeFile(t, filepath.Join(sys, "class/drm/card1-HDMI-A-1/modes"), "2560x1440\n1920x1080\n")

	xdg := t.TempDir()
	writeFile(t, filepath.Join(xdg, "gtk-3.0/settings.ini"), "[Settings]\ngtk-theme-name=Adwaita-dark\ngtk-font-name=Inter 11\n")

	t.Setenv("WELCOME_PROC_ROOT", proc)
	t.Setenv("WELCOME_SYS_ROOT", sys)
	t.Setenv("WELCOME_OS_RELEASE_FILE", osRelease)
	t.Setenv("XDG_CONFIG_HOME", xdg)
	t.Setenv("XDG_CURRENT_DESKTOP", "GNOME")
	t.Setenv("GTK_THEME", "")

	var s system
	s.arch = "x86-64"
	var jobs queryGroup
	s.probe(&jobs)
	jobs.Wait()

	if s.osName != "Debian GNU/Linux 13 (Trixie) x86-64" {
		t.Errorf("osName = %q", s.osName)
	}
	if s.model != "B650 Pro" || s.modelID != "BoardCo" {
		t.Errorf("DMI model = %q (%q)", s.model, s.modelID)
	}
	if s.chip != "Test Ryzen" || s.cores != "2" || s.cpuMHz != 4500 {
		t.Errorf("CPU = %q (%s) %d MHz", s.chip, s.cores, s.cpuMHz)
	}
	if s.uptime != "1 day · 2 hours · 2 minutes" {
		t.Errorf("uptime = %q", s.uptime)
	}
	if s.processes != "2 · 4 threads" {
		t.Errorf("processes = %q", s.processes)
	}
	if s.memory != 16*gib || s.used == nil || *s.used != 8*gib {
		t.Errorf("memory = %d, used = %v", s.memory, s.used)
	}
	if s.thermal != "54°C" || s.thermalColor != success {
		t.Errorf("thermal = %q (%d)", s.thermal, s.thermalColor)
	}
	if s.gpu != "amdgpu" || s.wm != "GNOME" || s.theme != "Adwaita-dark" || s.font != "Inter 11" {
		t.Errorf("desktop: gpu=%q wm=%q theme=%q font=%q", s.gpu, s.wm, s.theme, s.font)
	}
	if len(s.displays) != 1 || s.displays[0].key != "Display (HDMI-A-1)" || s.displays[0].text != "2560×1440 *" {
		t.Errorf("displays = %+v", s.displays)
	}
	if total, idle := ticks("cpu  100 10 50 800 40 0 0 0 5 1\n"); total != 1000 || idle != 840 {
		t.Errorf("ticks = (%d, %d), want (1000, 840)", total, idle)
	}
	for _, id := range []string{"ubuntu", "debian", "fedora", "arch", "opensuse-tumbleweed", "rhel", "mint", "alpine", "nixos", "manjaro", "other"} {
		if _, art := linuxArt(id); strings.TrimSpace(art) == "" {
			t.Errorf("empty art for %q", id)
		}
	}
}

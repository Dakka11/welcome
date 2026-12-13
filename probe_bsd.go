//go:build freebsd || netbsd || openbsd || dragonfly

package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

func (s *system) probe(jobs *queryGroup) {
	start := sample(bsdTicks)
	jobs.run(func() { s.usage = start.usage(bsdTicks) })
	jobs.run(s.bsdMemory)
	jobs.run(func() { s.packages = bsdPackages() })
	jobs.run(func() {
		if n := bsdProcessCount(); n > 0 {
			s.processes = strconv.Itoa(n)
		}
	})
	s.unixIdentity()
	s.bsdStats()
	s.logo = artwork{
		compact:  "██        ██\n ██████████ \n ██  ██  ██ \n  ████████  \n    ████    ",
		gradient: []color{warning, pink, magenta, purple, blue},
	}
	s.chip = strings.TrimSpace(kernelString("hw.model"))
	s.model = first(kernelString("hw.product"), kernelString("hw.machine"), s.model)
	s.modelID = first(kernelString("hw.vendor"), s.modelID)
	for _, key := range []string{"dev.cpu.0.freq", "hw.clockrate", "hw.cpuspeed"} {
		if mhz, err := unix.SysctlUint32(key); err == nil && mhz > 0 {
			s.cpuMHz = int(mhz)
			break
		}
	}
	if temp, err := unix.SysctlUint32("dev.cpu.0.temperature"); err == nil {
		// FreeBSD exports tenths of a kelvin.
		degrees := float64(temp)/10 - 273.15
		s.thermal, s.thermalColor = fmt.Sprintf("%.0f°C", degrees), success
		if degrees >= 85 {
			s.thermalColor = warning
		}
	}
}

func bsdProcessCount() int {
	switch runtime.GOOS {
	case "openbsd":
		n, _ := unix.SysctlUint32("kern.nprocs")
		return int(n)
	case "netbsd":
		// KERN_PROC2 accepts an element size. Request only one byte
		// per process since we need the count, not the records.
		const all = 0
		table, _ := unix.SysctlRaw("kern.proc2", all, 0, 1, 1<<31-1)
		return len(table)
	}

	// FreeBSD and DragonFly return fixed-size kinfo_proc records.
	// Ask for our own record to get the kernel's ABI size.
	self, err := unix.SysctlRaw("kern.proc.pid", os.Getpid())
	if err != nil || len(self) == 0 {
		return 0
	}
	key := "kern.proc.proc" // FreeBSD's kern.proc.all also lists threads.
	if runtime.GOOS == "dragonfly" {
		key = "kern.proc.all"
	}
	table, err := unix.SysctlRaw(key)
	if err != nil || len(table)%len(self) != 0 {
		return 0
	}
	return len(table) / len(self)
}

func bsdTicks() (total, idle int64) {
	raw, _ := unix.SysctlRaw("kern.cp_time")
	// CP_IDLE is the final counter. OpenBSD includes an extra spin state.
	switch len(raw) {
	case 20:
		for len(raw) > 0 {
			idle = int64(binary.NativeEndian.Uint32(raw))
			total += idle
			raw = raw[4:]
		}
	case 40, 48:
		for len(raw) > 0 {
			idle = int64(binary.NativeEndian.Uint64(raw))
			total += idle
			raw = raw[8:]
		}
	}
	return total, idle
}

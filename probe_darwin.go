package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

const dataVolume = "/System/Volumes/Data"

func kernelCount(key string) string {
	n, err := unix.SysctlUint32(key)
	if err != nil {
		return ""
	}
	return strconv.FormatUint(uint64(n), 10)
}

// Nested PTYs inherit TERM_PROGRAM. Only show a font for the actual owner.
func terminalOwner() string {
	for pid := os.Getppid(); pid > 1; {
		p, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
		if err != nil || int(p.Eproc.Ppid) == pid {
			break
		}
		name := strings.ToLower(strings.TrimPrefix(unix.ByteSliceToString(p.Proc.P_comm[:]), "-"))
		switch name {
		case "login", "zsh", "bash", "sh", "fish", "dash", "ksh", "nu":
			pid = int(p.Eproc.Ppid)
		default:
			return name
		}
	}
	return ""
}

func (s *system) probe(wide bool, jobs *queryGroup) {
	s.macHardware(jobs)
	jobs.run(func() { s.processes = macProcesses() })
	jobs.run(func() { s.packages = brewPackages() })

	s.bsdStats()
	s.macVersion(wide, kernelString("kern.osproductversion"), kernelString("kern.osversion"))
	s.modelID = kernelString("hw.model")
	family := strings.TrimRight(s.modelID, "0123456789,")
	s.model = map[string]string{"MacBookPro": "MacBook Pro", "MacBookAir": "MacBook Air", "Macmini": "Mac mini", "MacPro": "Mac Pro", "MacStudio": "Mac Studio"}[family]
	s.model = first(s.model, family)
	s.chip = kernelString("machdep.cpu.brand_string")
	s.cores = first(kernelCount("hw.physicalcpu"), s.cores)
	s.perf = kernelCount("hw.perflevel0.physicalcpu")
	s.efficiency = kernelCount("hw.perflevel1.physicalcpu")
	hz, _ := unix.SysctlUint64("hw.cpufrequency_max")
	s.cpuMHz = int(hz / 1000000)
	s.shell = first(s.shell, "zsh")
	if filepath.Base(s.shell) == "zsh" {
		dirs, _ := filepath.Glob("/usr/share/zsh/[0-9]*/functions")
		if len(dirs) == 1 {
			s.shellVersion = filepath.Base(filepath.Dir(dirs[0]))
		}
	}
	s.terminal = terminalOwner()
	s.macDesktop(jobs)
}

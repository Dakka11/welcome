package main

import (
	"os"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

func (s *system) probe(jobs *queryGroup) {
	// Solaris/illumos LP64 sys/procfs.h: offsetof(psinfo_t, pr_start).
	jobs.run(func() { s.procStats("/proc", 88, time.Now().Unix()) })
	jobs.run(s.solarisMemory)
	s.unixIdentity()
	s.logo = unixLogo
	if release, _, _ := strings.Cut(readText("/etc/release"), "\n"); release != "" {
		s.osName = release + " " + s.arch
	}
}

func (s *system) solarisMemory() {
	// <sys/unistd.h> on both Solaris and illumos.
	const scPhysPages, scAvphysPages = 500, 501
	page := int64(os.Getpagesize())
	if pages, err := unix.Sysconf(scPhysPages); err == nil {
		s.memory = pages * page
		if free, err := unix.Sysconf(scAvphysPages); err == nil {
			s.availableMemory(free * page)
		}
	}
}

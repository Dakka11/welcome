package main

import "time"

func (s *system) probe(jobs *queryGroup) {
	// AIX sys/procfs.h: pr_start follows eight 32-bit and eight 64-bit fields.
	jobs.run(func() { s.procStats("/proc", 96, time.Now().Unix()) })
	s.unixIdentity()
	s.logo = unixLogo
}

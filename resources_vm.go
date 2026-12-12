//go:build freebsd || dragonfly

package main

import (
	"os"

	"golang.org/x/sys/unix"
)

func bsdPackages() string {
	return sqlitePackages("/var/db/pkg/local.sqlite", "pkg")
}

func (s *system) bsdMemory() {
	mem, _ := unix.SysctlUint64("hw.physmem")
	s.memory = int64(mem)
	free, err := unix.SysctlUint32("vm.stats.vm.v_free_count")
	if err != nil {
		return
	}
	inactive, _ := unix.SysctlUint32("vm.stats.vm.v_inactive_count")
	cache, _ := unix.SysctlUint32("vm.stats.vm.v_cache_count")
	available := (int64(free) + int64(inactive) + int64(cache)) * int64(os.Getpagesize())
	s.availableMemory(available)
}

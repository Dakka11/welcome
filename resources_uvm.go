//go:build openbsd || netbsd

package main

import (
	"fmt"
	"path/filepath"
	"runtime"

	"golang.org/x/sys/unix"
)

func (s *system) bsdMemory() {
	key := "vm.uvmexp"
	if runtime.GOOS == "netbsd" {
		key = "vm.uvmexp2"
	}
	if vm, err := unix.SysctlUvmexp(key); err == nil {
		page := int64(vm.Pagesize)
		s.memory = int64(vm.Npages) * page
		s.availableMemory((int64(vm.Free) + int64(vm.Inactive)) * page)
	}
}

func bsdPackages() string {
	for _, dir := range []string{"/var/db/pkg", "/usr/pkg/pkgdb"} {
		entries, _ := filepath.Glob(filepath.Join(dir, "*", "+CONTENTS"))
		if len(entries) > 0 {
			return fmt.Sprintf("%d pkg", len(entries))
		}
	}
	return ""
}

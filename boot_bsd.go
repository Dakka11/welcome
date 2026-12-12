//go:build darwin || freebsd || openbsd || netbsd || dragonfly

package main

import (
	"encoding/binary"
	"fmt"
	"time"

	"golang.org/x/sys/unix"
)

func kernelString(key string) string {
	v, _ := unix.Sysctl(key)
	return v
}

func (s *system) bsdStats() {
	if tv, err := unix.SysctlTimeval("kern.boottime"); err == nil {
		s.uptime = uptimeSince(int64(tv.Sec), time.Now().Unix())
	}
	// struct loadavg stores three fixed-point values followed by a scale.
	// The scale is either 32-bit or an aligned 64-bit long.
	raw, _ := unix.SysctlRaw("vm.loadavg")
	var scale float64
	switch len(raw) {
	case 16:
		scale = float64(binary.NativeEndian.Uint32(raw[12:]))
	case 24:
		scale = float64(binary.NativeEndian.Uint64(raw[16:]))
	}
	if scale > 0 {
		avg := func(i int) float64 { return float64(binary.NativeEndian.Uint32(raw[i*4:])) / scale }
		s.load = fmt.Sprintf("1m: %.2f · 5m: %.2f · 15m: %.2f", avg(0), avg(1), avg(2))
	}
}

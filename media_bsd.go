//go:build freebsd || netbsd || openbsd || dragonfly

package main

import (
	"encoding/binary"
	"runtime"
	"unsafe"

	"golang.org/x/sys/unix"
)

func (networkPorts) medium(name string) string {
	fd, err := unix.Socket(unix.AF_INET, unix.SOCK_DGRAM, 0)
	if err != nil {
		return ""
	}
	defer unix.Close(fd)
	// The ioctl encodes sizeof(struct ifmediareq). A zero media count asks
	// only for current settings, without an array of supported modes.
	var req [(unix.SIOCGIFMEDIA >> 16) & 0x1fff]byte
	copy(req[:unix.IFNAMSIZ], name)
	_, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), unix.SIOCGIFMEDIA, uintptr(unsafe.Pointer(&req[0])))
	if errno != 0 {
		return ""
	}
	// ifm_current follows the name. OpenBSD widened the media word and
	// shifted the Ethernet and IEEE 802.11 type bits three places left.
	current := req[unix.IFNAMSIZ:]
	kind := binary.NativeEndian.Uint32(current) & 0xe0
	if runtime.GOOS == "openbsd" {
		kind = uint32(binary.NativeEndian.Uint64(current)&0xff00) >> 3
	}
	switch kind {
	case 0x20:
		return ethernet
	case 0x80:
		return wifi
	}
	return ""
}

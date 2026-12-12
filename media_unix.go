//go:build solaris || aix

package main

import "strings"

// Only label unambiguous driver names. Solaris netN aliases, VLANs and
// tunnels retain their interface name rather than an assumed medium.
func (networkPorts) medium(name string) string {
	driver := strings.TrimRight(name, "0123456789")
	if driver == name {
		return ""
	}
	switch driver {
	case "en", "et", "e1000g", "igb", "ixgbe", "bge", "hme", "ce", "nxge":
		return ethernet
	case "wlan", "iwn", "iwk", "iwi", "ath", "wpi":
		return wifi
	}
	return ""
}

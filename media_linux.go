package main

import (
	"os"
	"path/filepath"
	"strings"
)

func (networkPorts) medium(name string) string {
	dir := filepath.Join(first(os.Getenv("WELCOME_SYS_ROOT"), "/sys"), "class/net", name)
	// Wi-Fi also uses ARPHRD_ETHER. Check both wireless extensions and
	// cfg80211 before classifying an Ethernet device.
	if _, err := os.Stat(filepath.Join(dir, "wireless")); err == nil {
		return wifi
	}
	if _, err := os.Stat(filepath.Join(dir, "phy80211")); err == nil {
		return wifi
	}
	if readText(filepath.Join(dir, "type")) != "1" {
		return ""
	}
	// Bridges, tap and veth links can have the same link type. Prefer a
	// backing device, or a conventional Ethernet name in a container.
	if _, err := os.Stat(filepath.Join(dir, "device")); err == nil || strings.HasPrefix(name, "eth") || strings.HasPrefix(name, "en") {
		return ethernet
	}
	return ""
}

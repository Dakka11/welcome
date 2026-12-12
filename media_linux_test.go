package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLinuxMedia(t *testing.T) {
	root := t.TempDir()
	t.Setenv("WELCOME_SYS_ROOT", root)
	for _, tc := range []struct{ name, marker, want string }{
		{"renamed0", "phy80211", wifi}, {"wlan0", "wireless", wifi}, {"enp0s3", "device", ethernet},
		{"br0", "", ""}, {"veth9", "", ""}, {"eth0", "", ethernet},
	} {
		dir := filepath.Join(root, "class/net", tc.name)
		if err := os.MkdirAll(filepath.Join(dir, tc.marker), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "type"), []byte("1\n"), 0600); err != nil {
			t.Fatal(err)
		}
		if got := (networkPorts{}).medium(tc.name); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

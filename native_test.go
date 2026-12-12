package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestProcStats(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"1", "42", "self"} {
		if err := os.Mkdir(filepath.Join(root, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "99"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, offset := range []int64{88, 96} {
		data := make([]byte, offset+8)
		const now = 1_800_000_000
		binary.NativeEndian.PutUint64(data[offset:], now-93720)
		for _, size := range []int64{offset + 8, offset + 7} {
			if err := os.WriteFile(filepath.Join(root, "1", "psinfo"), data[:size], 0600); err != nil {
				t.Fatal(err)
			}
			var s system
			s.procStats(root, offset, now)
			want := ""
			if size == offset+8 {
				want = "1 day · 2 hours · 2 minutes"
			}
			if s.processes != "2" || s.uptime != want {
				t.Errorf("offset %d, size %d: processes %q, uptime %q; want 2 and %q", offset, size, s.processes, s.uptime, want)
			}
		}
	}
}

func TestLocalDate(t *testing.T) {
	now := time.Date(2026, time.January, 5, 0, 4, 0, 0, time.FixedZone("local", 9*3600))
	t.Setenv("LANG", "de_DE.UTF-8")
	t.Setenv("LC_TIME", "fr_FR.UTF-8")
	t.Setenv("LC_ALL", "C")
	const english = "Monday · January 05 · 00:04"
	if got := localDate(now); got != english {
		t.Errorf("LC_ALL should override LC_TIME: %q", got)
	}
	t.Setenv("LC_ALL", "")
	if runtime.GOOS == "darwin" {
		if got := localDate(now); got != "Lundi · janvier 05 · 00:04" {
			t.Errorf("LC_TIME should use macOS names and override LANG: %q", got)
		}
	}
	t.Setenv("LC_TIME", "unknown.invalid")
	if got := localDate(now); got != english {
		t.Errorf("invalid locale: %q", got)
	}
}

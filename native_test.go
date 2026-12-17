package main

import (
	"bytes"
	"encoding/binary"
	"math/bits"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
	"unicode/utf8"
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
	// Non-UTF-8 OS locale data (e.g. ISO8859-1) must not emit invalid UTF-8.
	t.Setenv("LC_TIME", "fr_FR.ISO8859-1")
	if got := localDate(now); !utf8.ValidString(got) {
		t.Errorf("non-UTF-8 locale produced invalid UTF-8: %q", got)
	}
}

func makeGlibcLCTime(t *testing.T, weekdays [7]string, months [12]string) []byte {
	t.Helper()
	const items = 38
	var buf bytes.Buffer
	headerLen := 8 + items*4
	buf.Write(make([]byte, headerLen))
	offsets := make([]uint32, items)
	for i := range items {
		offsets[i] = uint32(buf.Len())
		s := ""
		switch {
		case i >= 7 && i < 14:
			s = weekdays[i-7]
		case i >= 26 && i < 38:
			s = months[i-26]
		}
		buf.WriteString(s)
		buf.WriteByte(0)
	}
	data := buf.Bytes()
	binary.NativeEndian.PutUint32(data[0:], 0x20031115^2)
	binary.NativeEndian.PutUint32(data[4:], items)
	for i, off := range offsets {
		binary.NativeEndian.PutUint32(data[8+4*i:], off)
	}
	return data
}

func TestGlibcDateNamesAndArchive(t *testing.T) {
	weekdays := [7]string{"dimanche", "lundi", "mardi", "mercredi", "jeudi", "vendredi", "samedi"}
	months := [12]string{"janvier", "février", "mars", "avril", "mai", "juin", "juillet", "août", "septembre", "octobre", "novembre", "décembre"}
	lcTime := makeGlibcLCTime(t, weekdays, months)
	now := time.Date(2026, time.February, 2, 9, 0, 0, 0, time.UTC) // Monday

	day, month := glibcDateNames(bytes.NewReader(lcTime), now)
	if day != "lundi" || month != "février" {
		t.Fatalf("glibcDateNames = (%q, %q), want (lundi, février)", day, month)
	}
	// Bad magic must fail cleanly.
	bad := append([]byte(nil), lcTime...)
	bad[0] ^= 0xff
	if d, m := glibcDateNames(bytes.NewReader(bad), now); d != "" || m != "" {
		t.Fatalf("accepted bad magic: (%q, %q)", d, m)
	}

	// Build a minimal glibc locale-archive containing fr_FR.utf8.
	const locale = "fr_FR.utf8"
	const slots = 7
	hash := uint32(len(locale))
	for i := range len(locale) {
		hash = bits.RotateLeft32(hash, 9) + uint32(locale[i])
	}
	slot := hash % slots
	var arch bytes.Buffer
	const (
		tableOff = 20
		nameOff  = tableOff + slots*12
		recOff   = nameOff + 32
		dataOff  = recOff + 4 + 12*8
	)
	arch.Write(make([]byte, dataOff))
	arch.Write(lcTime)
	raw := arch.Bytes()
	binary.NativeEndian.PutUint32(raw[0:], 0xde020109)
	binary.NativeEndian.PutUint32(raw[8:], tableOff)
	binary.NativeEndian.PutUint32(raw[16:], slots)
	ent := tableOff + int(slot)*12
	binary.NativeEndian.PutUint32(raw[ent:], hash)
	binary.NativeEndian.PutUint32(raw[ent+4:], nameOff)
	binary.NativeEndian.PutUint32(raw[ent+8:], recOff)
	copy(raw[nameOff:], locale+"\x00")
	// Category 2 (LC_TIME) offset/size pair inside locrecent.
	binary.NativeEndian.PutUint32(raw[recOff+4+2*8:], dataOff)
	binary.NativeEndian.PutUint32(raw[recOff+4+2*8+4:], uint32(len(lcTime)))

	sec := archiveTime(bytes.NewReader(raw), locale)
	if sec == nil {
		t.Fatal("archiveTime did not find locale")
	}
	day, month = glibcDateNames(sec, now)
	if day != "lundi" || month != "février" {
		t.Fatalf("archive glibcDateNames = (%q, %q)", day, month)
	}
	if archiveTime(bytes.NewReader(raw), "de_DE.utf8") != nil {
		t.Fatal("archiveTime matched missing locale")
	}

	// Test LOCPATH standalone lookup with normalized codeset (UTF-8 -> utf8).
	locRoot := t.TempDir()
	dir := filepath.Join(locRoot, "fr_FR.utf8")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "LC_TIME"), lcTime, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LOCPATH", locRoot)
	day, month = linuxDateNames("fr_FR.UTF-8", now)
	if day != "lundi" || month != "février" {
		t.Fatalf("linuxDateNames = (%q, %q)", day, month)
	}
}

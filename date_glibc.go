package main

import (
	"bytes"
	"encoding/binary"
	"io"
	"math/bits"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// glibc installs LC_TIME either as a standalone file (e.g. Fedora
// langpacks) or as a section of locale-archive (e.g. Debian localedef).
func linuxDateNames(locale string, now time.Time) (string, string) {
	const root = "/usr/lib/locale"
	base, encoding, _ := strings.Cut(locale, ".")
	if encoding != "" {
		code, modifier, _ := strings.Cut(encoding, "@")
		code = strings.ToLower(strings.ReplaceAll(code, "-", ""))
		if _, numeric := number(code); numeric {
			code = "iso" + code
		}
		locale = base + "." + join(code, "@", modifier)
	}
	paths := filepath.SplitList(os.Getenv("LOCPATH"))
	if len(paths) == 0 {
		if file, err := os.Open(root + "/locale-archive"); err == nil {
			defer file.Close()
			if section := archiveTime(file, locale); section != nil {
				return glibcDateNames(section, now)
			}
		}
	}
	for _, path := range append(paths, root) {
		if file, err := os.Open(filepath.Join(path, locale, "LC_TIME")); err == nil {
			defer file.Close()
			return glibcDateNames(file, now)
		}
	}
	return "", ""
}

// Probe the name hash table in glibc's locarhead rather than reading a
// potentially hundreds-of-megabytes archive on every terminal startup.
func archiveTime(file io.ReaderAt, locale string) *io.SectionReader {
	var header [20]byte
	u32 := binary.NativeEndian.Uint32
	if _, err := file.ReadAt(header[:], 0); err != nil || u32(header[:]) != 0xde020109 {
		return nil
	}
	offset, slots := int64(u32(header[8:])), u32(header[16:])
	if slots <= 2 || len(locale) > 255 {
		return nil
	}
	hash := uint32(len(locale))
	for i := 0; i < len(locale); i++ {
		hash = bits.RotateLeft32(hash, 9) + uint32(locale[i])
	}
	if hash == 0 {
		hash = ^uint32(0)
	}
	index, step := hash%slots, 1+hash%(slots-2)
	var entry [12]byte
	var name [256]byte
	for range slots {
		if _, err := file.ReadAt(entry[:], offset+12*int64(index)); err != nil {
			return nil
		}
		nameOffset := u32(entry[4:])
		if nameOffset == 0 {
			return nil
		}
		if u32(entry[:]) == hash {
			if _, err := file.ReadAt(name[:len(locale)+1], int64(nameOffset)); err != nil {
				return nil
			}
			if name[len(locale)] == 0 && string(name[:len(locale)]) == locale {
				// locrecent starts with a reference count, then (offset, size) pairs. LC_TIME is category 2.
				record := u32(entry[8:])
				if record == 0 {
					return nil
				}
				var pair [8]byte
				if _, err := file.ReadAt(pair[:], int64(record)+4+2*8); err != nil {
					return nil
				}
				return io.NewSectionReader(file, int64(u32(pair[:])), int64(u32(pair[4:])))
			}
		}
		index = (index + step) % slots
	}
	return nil
}

func glibcDateNames(file io.ReaderAt, now time.Time) (string, string) {
	// localeinfo.h: LIMAGIC(LC_TIME), item count, then nl_langinfo offsets.
	var header [8 + 38*4]byte
	u32 := binary.NativeEndian.Uint32
	if _, err := file.ReadAt(header[:], 0); err != nil || u32(header[:]) != 0x20031115^2 || u32(header[4:]) < 38 {
		return "", ""
	}
	var buf [256]byte
	item := func(i int) string {
		n, _ := file.ReadAt(buf[:], int64(u32(header[8+4*i:])))
		if end := bytes.IndexByte(buf[:n], 0); end >= 0 {
			return string(buf[:end])
		}
		return ""
	}
	return item(7 + int(now.Weekday())), item(26 + int(now.Month()) - 1)
}

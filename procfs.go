package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strconv"
)

// AIX and Solaris expose one directory per PID and a binary psinfo file.
// PID 1's start time approximates boot time, including inside a zone.
func (s *system) procStats(root string, startOffset, now int64) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	count := 0
	for _, entry := range entries {
		if _, ok := number(entry.Name()); ok && entry.IsDir() {
			count++
		}
	}
	if count > 0 {
		s.processes = strconv.Itoa(count)
	}

	init, err := os.Open(filepath.Join(root, "1", "psinfo"))
	if err != nil {
		return
	}
	defer init.Close()
	var seconds [8]byte
	if _, err := init.ReadAt(seconds[:], startOffset); err == nil {
		s.uptime = uptimeSince(int64(binary.NativeEndian.Uint64(seconds[:])), now)
	}
}

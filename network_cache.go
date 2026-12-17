package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

const cacheTTL = 30 * time.Minute

type networkCache string

// No shared fallback: an unavailable or unsafe cache just means live results.
func userNetworkCache() networkCache {
	root := os.Getenv("XDG_CACHE_HOME")
	if root == "" {
		root, _ = os.UserCacheDir()
	}
	if !filepath.IsAbs(root) {
		return ""
	}
	dir := filepath.Join(root, "welcome")
	if os.MkdirAll(dir, 0700) != nil {
		return ""
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 || !owned(info) {
		return ""
	}
	return networkCache(dir)
}

func owned(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(stat.Uid) == os.Geteuid()
}

func (dir networkCache) path(name string) string {
	if dir == "" {
		return ""
	}
	return filepath.Join(string(dir), name)
}

func cached(path string) string {
	if path == "" {
		return ""
	}
	// WELCOME_GEO_CACHE may point outside the private directory. Validate
	// the open file itself, and don't follow links or block on a FIFO.
	f, err := os.OpenFile(path, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return ""
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || !owned(info) || info.Mode().Perm()&0077 != 0 || info.Size() > 4096 {
		return ""
	}
	if age := time.Since(info.ModTime()); age < 0 || age >= cacheTTL {
		return ""
	}
	data, err := io.ReadAll(io.LimitReader(f, 4097))
	if err != nil || len(data) > 4096 {
		return ""
	}
	return strings.TrimRight(string(data), "\n")
}

func saveCache(path, text string) {
	if path == "" || len(text)+1 > 4096 {
		return
	}
	if info, err := os.Lstat(path); err == nil && (!info.Mode().IsRegular() || !owned(info)) {
		return
	}
	// Concurrent shells must see either the old entry or a complete new one.
	f, err := os.CreateTemp(filepath.Dir(path), ".welcome-*")
	if err != nil {
		return
	}
	_, err = f.WriteString(text + "\n")
	closeErr := f.Close()
	if err != nil || closeErr != nil || os.Rename(f.Name(), path) != nil {
		_ = os.Remove(f.Name())
	}
}

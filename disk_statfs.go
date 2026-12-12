//go:build linux || darwin || freebsd || dragonfly || aix

package main

import "golang.org/x/sys/unix"

func diskUsage(path string) diskStats {
	var fs unix.Statfs_t
	if unix.Statfs(path, &fs) != nil {
		return diskStats{}
	}
	block := int64(fs.Bsize)
	return diskStats{int64(fs.Blocks) * block, (int64(fs.Blocks) - int64(fs.Bfree)) * block, int64(fs.Bavail) * block}
}

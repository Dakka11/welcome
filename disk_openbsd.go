package main

import "golang.org/x/sys/unix"

func diskUsage(path string) diskStats {
	var fs unix.Statfs_t
	if unix.Statfs(path, &fs) != nil {
		return diskStats{}
	}
	block := int64(fs.F_bsize)
	return diskStats{int64(fs.F_blocks) * block, (int64(fs.F_blocks) - int64(fs.F_bfree)) * block, fs.F_bavail * block}
}

//go:build netbsd || solaris

package main

import "golang.org/x/sys/unix"

func diskUsage(path string) diskStats {
	var fs unix.Statvfs_t
	if unix.Statvfs(path, &fs) != nil {
		return diskStats{}
	}
	block := int64(fs.Frsize)
	return diskStats{int64(fs.Blocks) * block, (int64(fs.Blocks) - int64(fs.Bfree)) * block, int64(fs.Bavail) * block}
}

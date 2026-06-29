//go:build linux
// +build linux

package scanner

import (
	"os"
	"syscall"
)

// GetHardlinkInfo returns inode info for a file (Linux-specific).
func GetHardlinkInfo(path string) (*HardlinkInfo, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return nil, err
	}

	stat, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return nil, nil
	}

	return &HardlinkInfo{
		Inode:  stat.Ino,
		Device: stat.Dev,
		Nlinks: uint64(stat.Nlink),
	}, nil
}

// IsHardlinked returns true if the file has more than 1 hard link.
func IsHardlinked(path string) bool {
	info, err := GetHardlinkInfo(path)
	if err != nil || info == nil {
		return false
	}
	return info.Nlinks > 1
}

// ShareInode returns true if two paths point to the same inode.
func ShareInode(path1, path2 string) bool {
	info1, err := GetHardlinkInfo(path1)
	if err != nil || info1 == nil {
		return false
	}
	info2, err := GetHardlinkInfo(path2)
	if err != nil || info2 == nil {
		return false
	}
	return info1.Inode == info2.Inode && info1.Device == info2.Device
}

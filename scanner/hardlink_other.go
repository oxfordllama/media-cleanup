//go:build !linux
// +build !linux

package scanner

// GetHardlinkInfo is a no-op on non-Linux platforms.
func GetHardlinkInfo(path string) (*HardlinkInfo, error) {
	return nil, nil
}

// IsHardlinked always returns false on non-Linux platforms.
func IsHardlinked(path string) bool {
	return false
}

// ShareInode always returns false on non-Linux platforms.
func ShareInode(path1, path2 string) bool {
	return false
}

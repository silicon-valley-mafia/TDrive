//go:build linux || darwin

package datadir

import "golang.org/x/sys/unix"

// FreeSpace reports the bytes available to this user on the filesystem that
// holds path.
func FreeSpace(path string) (int64, error) {
	var stat unix.Statfs_t
	if err := unix.Statfs(path, &stat); err != nil {
		return 0, err
	}
	available := uint64(stat.Bavail) * uint64(stat.Bsize)
	if available > uint64(1<<62) {
		available = 1 << 62
	}
	return int64(available), nil
}

//go:build unix

package file

import (
	"fmt"

	"golang.org/x/sys/unix"
)

func availableDiskSpace(path string) (uint64, error) {
	var stat unix.Statfs_t
	if err := unix.Statfs(path, &stat); err != nil {
		return 0, fmt.Errorf("statfs %s: %w", path, err)
	}
	blockSize := uint64(stat.Bsize)
	if blockSize == 0 {
		return 0, fmt.Errorf("statfs %s returned a zero block size", path)
	}
	blocks := uint64(stat.Bavail)
	if blocks > ^uint64(0)/blockSize {
		return ^uint64(0), nil
	}
	return blocks * blockSize, nil
}

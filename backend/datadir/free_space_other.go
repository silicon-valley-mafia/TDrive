//go:build !linux && !darwin && !windows

package datadir

import "errors"

// FreeSpace is unavailable on this platform.
func FreeSpace(string) (int64, error) {
	return 0, errors.New("datadir: free space is unavailable on this platform")
}

//go:build windows

package datadir

import "golang.org/x/sys/windows"

// FreeSpace reports the bytes available to this user on the volume that
// holds path.
func FreeSpace(path string) (int64, error) {
	pointer, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	var available, total, free uint64
	if err := windows.GetDiskFreeSpaceEx(pointer, &available, &total, &free); err != nil {
		return 0, err
	}
	if available > uint64(1<<62) {
		available = 1 << 62
	}
	return int64(available), nil
}

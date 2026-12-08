//go:build windows

package file

import (
	"fmt"

	"golang.org/x/sys/windows"
)

func availableDiskSpace(path string) (uint64, error) {
	directory, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, fmt.Errorf("convert cache path: %w", err)
	}
	var available uint64
	if err := windows.GetDiskFreeSpaceEx(directory, &available, nil, nil); err != nil {
		return 0, fmt.Errorf("get free cache space: %w", err)
	}
	return available, nil
}

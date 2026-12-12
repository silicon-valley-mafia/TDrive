//go:build windows

package app

import "golang.org/x/sys/windows"

// replaceCacheLocationFile atomically replaces the persisted preference on
// Windows. The temporary file is created in the same directory, so the move
// stays on one volume. WRITE_THROUGH asks Windows not to return until the move
// has been flushed to disk.
func replaceCacheLocationFile(source, destination string) error {
	sourcePath, err := windows.UTF16PtrFromString(source)
	if err != nil {
		return err
	}
	destinationPath, err := windows.UTF16PtrFromString(destination)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(
		sourcePath,
		destinationPath,
		windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH,
	)
}

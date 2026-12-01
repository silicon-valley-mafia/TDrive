//go:build !windows

package app

import "os"

// replaceCacheLocationFile relies on same-directory rename, which atomically
// replaces an existing file on the supported non-Windows platforms.
func replaceCacheLocationFile(source, destination string) error {
	return os.Rename(source, destination)
}

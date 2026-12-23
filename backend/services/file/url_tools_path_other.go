//go:build !windows

package file

import (
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// urlToolSystemPathDirs returns the login PATH macOS's path_helper builds
// from /etc/paths and /etc/paths.d, which apps opened from Finder or the
// Dock do not get. Other systems have no saved PATH to read.
func urlToolSystemPathDirs() []string {
	if runtime.GOOS != "darwin" {
		return nil
	}
	files := []string{"/etc/paths"}
	if extra, err := filepath.Glob("/etc/paths.d/*"); err == nil {
		sort.Strings(extra)
		files = append(files, extra...)
	}
	dirs := []string{}
	for _, name := range files {
		content, err := os.ReadFile(name)
		if err != nil || len(content) > 64<<10 {
			continue
		}
		for _, line := range strings.Split(string(content), "\n") {
			line = strings.TrimSpace(line)
			if line != "" && filepath.IsAbs(line) {
				dirs = append(dirs, line)
			}
		}
	}
	return dirs
}

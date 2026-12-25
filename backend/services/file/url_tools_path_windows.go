//go:build windows

package file

import (
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// urlToolSystemPathDirs reads the user and machine PATH as saved in the
// registry now. TDrive keeps the PATH it was started with, so a helper
// installed afterwards (or while Explorer still has the old environment) is
// only found here.
func urlToolSystemPathDirs() []string {
	sources := []struct {
		root registry.Key
		path string
	}{
		{registry.CURRENT_USER, `Environment`},
		{registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\Session Manager\Environment`},
	}
	dirs := []string{}
	for _, source := range sources {
		key, err := registry.OpenKey(source.root, source.path, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		value, _, err := key.GetStringValue("Path")
		_ = key.Close()
		if err != nil {
			continue
		}
		if expanded, expandErr := registry.ExpandString(value); expandErr == nil {
			value = expanded
		}
		for _, dir := range filepath.SplitList(value) {
			dir = strings.Trim(strings.TrimSpace(dir), `"`)
			if dir != "" && filepath.IsAbs(dir) {
				dirs = append(dirs, dir)
			}
		}
	}
	return dirs
}

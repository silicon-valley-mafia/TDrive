//go:build windows

package file

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestURLToolSystemPathDirsReadsTheSavedPATH(t *testing.T) {
	dirs := urlToolSystemPathDirs()
	if len(dirs) == 0 {
		t.Fatal("no PATH folders were read from the registry")
	}
	system32 := strings.ToLower(filepath.Join(os.Getenv("SystemRoot"), "System32"))
	found := false
	for _, dir := range dirs {
		if !filepath.IsAbs(dir) || strings.Contains(dir, "%") {
			t.Errorf("folder %q is not an expanded absolute path", dir)
		}
		if strings.ToLower(filepath.Clean(dir)) == system32 {
			found = true
		}
	}
	if !found {
		t.Errorf("System32 missing from the saved PATH %q", dirs)
	}
}

func TestWindowsURLToolDirsIncludePackageManagerFolders(t *testing.T) {
	dirs := strings.ToLower(strings.Join(windowsURLToolDirs(), "|"))
	for _, want := range []string{`microsoft\winget\links`, `scoop\shims`, `chocolatey\bin`} {
		if !strings.Contains(dirs, want) {
			t.Errorf("install folders %q miss %s", dirs, want)
		}
	}
}

package updater

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// assetTagPattern pulls the release tag out of a cached payload name so the
// cache can be pruned by version without a manifest.
var assetTagPattern = regexp.MustCompile(`^TDrive-(v[0-9][^-]*)-`)

func defaultCacheDir() string {
	return resolveDefaultCacheDir(os.UserCacheDir, os.MkdirTemp)
}

func resolveDefaultCacheDir(
	userCacheDir func() (string, error),
	makeTempDir func(string, string) (string, error),
) string {
	base, err := userCacheDir()
	if err == nil && base != "" {
		return filepath.Join(base, "TDrive", "updates")
	}

	dir, err := makeTempDir("", "TDrive-updates-*")
	if err != nil {
		return ""
	}
	return dir
}

func ensureCacheDir(dir string) error {
	return ensureCacheDirWithValidator(dir, nil)
}

// ensureCacheDirWithValidator checks the selected volume before and after
// creating the update directory. The second check detects a mount disappearing
// during directory creation and prevents subsequent payload writes.
func ensureCacheDirWithValidator(dir string, validate func() error) error {
	if validate == nil {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
		return os.Chmod(dir, 0o700)
	}

	if err := validate(); err != nil {
		return err
	}
	parent := filepath.Dir(dir)
	parentInfo, err := os.Lstat(parent)
	if err != nil {
		return fmt.Errorf("inspect update cache parent: %w", err)
	}
	if !parentInfo.IsDir() {
		return fmt.Errorf("update cache parent is not a real directory")
	}

	// The app has already created the TDrive cache parent via datadir.CacheDir.
	// Use a single-level Mkdir for updates so a replaced updates symlink is
	// never followed by MkdirAll.
	if err := os.Mkdir(dir, 0o700); err != nil && !os.IsExist(err) {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return fmt.Errorf("inspect update cache directory: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("update cache path is not a real directory")
	}
	if err := validate(); err != nil {
		return err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return err
	}
	return validate()
}

// pruneCache removes partial downloads and payloads that are no older than
// what is already running. It runs once at startup, before any download can
// begin, so it never races an in-flight transfer.
func pruneCache(dir string, current Version) {
	pruneCacheWithValidator(dir, current, nil)
}

// pruneCacheWithValidator checks the selected volume before scanning and before
// each deletion so a missing mount cannot turn its empty mount point into a
// cleanup target on the underlying filesystem.
func pruneCacheWithValidator(dir string, current Version, validate func() error) {
	if dir == "" || (validate != nil && validate() != nil) {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() {
			continue
		}
		remove := strings.HasSuffix(name, partSuffix)
		if !remove {
			match := assetTagPattern.FindStringSubmatch(name)
			if match == nil {
				continue
			}
			version, parseErr := ParseVersion(match[1])
			remove = parseErr != nil || !version.Newer(current)
		}
		if remove {
			if validate != nil && validate() != nil {
				return
			}
			_ = os.Remove(filepath.Join(dir, name))
		}
	}
}

// pruneCacheExcept drops every cached payload other than keep, so switching
// to a newer release does not leave the superseded download behind.
func pruneCacheExcept(dir, keep string) {
	pruneCacheExceptWithValidator(dir, keep, nil)
}

// pruneCacheExceptWithValidator applies the same selected-volume check to
// update-cache pruning after a release resolution.
func pruneCacheExceptWithValidator(dir, keep string, validate func() error) {
	if dir == "" || (validate != nil && validate() != nil) {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || name == keep || !assetTagPattern.MatchString(name) {
			continue
		}
		if validate != nil && validate() != nil {
			return
		}
		_ = os.Remove(filepath.Join(dir, name))
	}
}

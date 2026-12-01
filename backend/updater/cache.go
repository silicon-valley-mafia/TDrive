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

	parent := filepath.Dir(dir)
	name := filepath.Base(dir)
	// The app has already created the TDrive cache parent via datadir.CacheDir.
	// Pin that parent before creating or securing the updates child so an
	// unmount cannot redirect either operation to the underlying path.
	root, err := openValidatedCacheRoot(parent, validate)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := root.Mkdir(name, 0o700); err != nil && !os.IsExist(err) {
		return err
	}
	info, err := root.Lstat(name)
	if err != nil {
		return fmt.Errorf("inspect update cache directory: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("update cache path is not a real directory")
	}
	pathInfo, err := os.Lstat(dir)
	if err != nil || !pathInfo.IsDir() || !os.SameFile(info, pathInfo) {
		if err == nil {
			err = fmt.Errorf("update cache path changed while creating")
		}
		return fmt.Errorf("inspect update cache directory: %w", err)
	}
	if err := validate(); err != nil {
		return err
	}
	directory, err := root.Open(name)
	if err != nil {
		return fmt.Errorf("open update cache directory for securing: %w", err)
	}
	openedInfo, statErr := directory.Stat()
	if statErr != nil || !openedInfo.IsDir() || !os.SameFile(info, openedInfo) {
		_ = directory.Close()
		if statErr == nil {
			statErr = fmt.Errorf("update cache directory changed while opening for securing")
		}
		return fmt.Errorf("inspect opened update cache directory: %w", statErr)
	}
	if err := directory.Chmod(0o700); err != nil {
		_ = directory.Close()
		return err
	}
	if err := directory.Close(); err != nil {
		return fmt.Errorf("close update cache directory: %w", err)
	}
	return validate()
}

// openValidatedCacheRoot pins the cache directory so cleanup operations stay
// relative to the directory that was validated, even if a removable volume
// disappears after the final validator call.
func openValidatedCacheRoot(dir string, validate func() error) (*os.Root, error) {
	if validate != nil {
		if err := validate(); err != nil {
			return nil, err
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("open update cache directory: %w", err)
	}
	rootInfo, err := root.Stat(".")
	if err != nil {
		_ = root.Close()
		return nil, fmt.Errorf("inspect opened update cache directory: %w", err)
	}
	pathInfo, err := os.Lstat(dir)
	if err != nil || !pathInfo.IsDir() || !os.SameFile(rootInfo, pathInfo) {
		_ = root.Close()
		if err == nil {
			err = fmt.Errorf("update cache directory changed while opening")
		}
		return nil, fmt.Errorf("inspect update cache directory: %w", err)
	}
	if validate != nil {
		if err := validate(); err != nil {
			_ = root.Close()
			return nil, err
		}
	}
	return root, nil
}

func cacheEntries(root *os.Root) ([]os.DirEntry, error) {
	directory, err := root.Open(".")
	if err != nil {
		return nil, err
	}
	defer directory.Close()
	return directory.ReadDir(-1)
}

func removeCacheEntry(root *os.Root, entry os.DirEntry, validate func() error) bool {
	name := entry.Name()
	entryInfo, err := entry.Info()
	if err != nil {
		return false
	}
	currentInfo, err := root.Lstat(name)
	if err != nil || !os.SameFile(entryInfo, currentInfo) {
		return false
	}
	if validate != nil && validate() != nil {
		return true
	}
	_ = root.Remove(name)
	return false
}
// removeCacheFileWithValidator removes one updater payload relative to an opened
// cache root. It confirms the path still identifies the entry before removal,
// then revalidates the selected volume so an unmount cannot redirect cleanup.
func removeCacheFileWithValidator(dir, name string, validate func() error) error {
	if dir == "" || name == "" || name == "." || name == ".." || filepath.Base(name) != name {
		return fmt.Errorf("invalid updater cache entry name")
	}
	root, err := openValidatedCacheRoot(dir, validate)
	if err != nil {
		return err
	}
	defer root.Close()
	info, err := root.Lstat(name)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("updater cache entry is not a regular file")
	}
	pathInfo, err := os.Lstat(filepath.Join(dir, name))
	if err != nil || !os.SameFile(info, pathInfo) {
		if err == nil {
			err = fmt.Errorf("updater cache entry changed while inspecting")
		}
		return err
	}
	if validate != nil {
		if err := validate(); err != nil {
			return err
		}
	}
	currentInfo, err := root.Lstat(name)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !currentInfo.Mode().IsRegular() || !os.SameFile(info, currentInfo) {
		return fmt.Errorf("updater cache entry changed before removal")
	}
	if validate != nil {
		if err := validate(); err != nil {
			return err
		}
	}
	return root.Remove(name)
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
	if dir == "" {
		return
	}
	root, err := openValidatedCacheRoot(dir, validate)
	if err != nil {
		return
	}
	defer root.Close()
	entries, err := cacheEntries(root)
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
		if remove && removeCacheEntry(root, entry, validate) {
			return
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
	if dir == "" {
		return
	}
	root, err := openValidatedCacheRoot(dir, validate)
	if err != nil {
		return
	}
	defer root.Close()
	entries, err := cacheEntries(root)
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || name == keep || !assetTagPattern.MatchString(name) {
			continue
		}
		if removeCacheEntry(root, entry, validate) {
			return
		}
	}
}

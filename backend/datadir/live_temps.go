package datadir

import (
	"errors"
	"os"
	"sync"
)

// A transfer can keep one scratch file for longer than StaleTemporaryAge: a
// large encrypted upload is written once and may then be read for a day over a
// slow link, and its modification time never moves. Age-based cleaning (the
// scheduled run, "Clear temporary files" and the clean on sign-out) must not
// remove such a file, so this process records every scratch file and
// workspace it creates until it is removed through this package.
//
// The record is per process. Another process (the CLI) cannot see it, which is
// why `tdrive cache clear temporary` refuses to run while TDrive is running.

// maxLiveCacheEntries bounds the record. A caller that renames or removes a
// scratch file without RemoveTempFile leaves its name behind; when the record
// is full, names whose files are gone are dropped.
const maxLiveCacheEntries = 4096

var (
	liveMu      sync.Mutex
	liveEntries = map[string]string{}
)

// markLiveCacheEntry records a scratch file or workspace by its base name;
// path is where it was created, used only to prune the record.
func markLiveCacheEntry(name, path string) {
	if name == "" {
		return
	}
	liveMu.Lock()
	defer liveMu.Unlock()
	if len(liveEntries) >= maxLiveCacheEntries {
		pruneLiveCacheEntriesLocked()
	}
	liveEntries[name] = path
}

func pruneLiveCacheEntriesLocked() {
	for name, path := range liveEntries {
		if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			delete(liveEntries, name)
		}
	}
}

// releaseLiveCacheEntry forgets a scratch file or workspace.
func releaseLiveCacheEntry(name string) {
	liveMu.Lock()
	delete(liveEntries, name)
	liveMu.Unlock()
}

// liveCacheEntry reports whether this process created name and still uses it.
func liveCacheEntry(name string) bool {
	liveMu.Lock()
	defer liveMu.Unlock()
	_, ok := liveEntries[name]
	return ok
}

// liveCacheEntryCount is the size of the record, for leak tests.
func liveCacheEntryCount() int {
	liveMu.Lock()
	defer liveMu.Unlock()
	return len(liveEntries)
}

// ReleaseCacheTemp tells age-based cleaning that a scratch file created by
// CreateCacheTemp is no longer in use without removing it, for callers that
// move the file somewhere else. RemoveTempFile and RemoveCacheTemp release
// the file themselves.
func ReleaseCacheTemp(file *os.File) {
	if file == nil {
		return
	}
	releaseLiveCacheEntry(baseName(file.Name()))
}

func baseName(path string) string {
	for index := len(path) - 1; index >= 0; index-- {
		if os.IsPathSeparator(path[index]) {
			return path[index+1:]
		}
	}
	return path
}

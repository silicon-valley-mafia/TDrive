package datadir

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

// PortableDirName turns on portable mode: when a folder with this name sits
// next to the TDrive executable (next to TDrive.app on macOS, next to the
// AppImage on Linux), TDrive keeps its data and cache inside it instead of the
// user's profile, so the whole install can live on a USB stick.
const PortableDirName = "TDrive-portable"

var (
	portableOnce  sync.Once
	portableMu    sync.RWMutex
	portableRoot  string
	portableIssue string
)

// ApplyPortableMode switches data and cache to the portable folder when one
// exists. It runs once per process and must be called before any path is
// resolved. It returns the portable folder, or "" when portable mode is off.
func ApplyPortableMode() string {
	portableOnce.Do(func() {
		if runtime.GOOS == "android" || runtime.GOOS == "ios" {
			return
		}
		root := findPortableRoot(portableCandidates())
		if root == "" {
			return
		}
		data := filepath.Join(root, "data")
		cache := filepath.Join(root, "cache")
		for _, dir := range []string{data, cache} {
			if err := preparePortableDir(dir); err != nil {
				// A locked stick or read-only share would leave TDrive unable
				// to save anything; keep the profile folders instead and say why.
				portableMu.Lock()
				portableIssue = fmt.Sprintf("portable folder %s is not writable, using the profile folders instead: %v", root, err)
				portableMu.Unlock()
				return
			}
		}
		Set(data)
		SetCache(cache)
		portableMu.Lock()
		portableRoot = root
		portableMu.Unlock()
	})
	return PortableRoot()
}

// preparePortableDir creates dir and proves files can be written in it.
func preparePortableDir(dir string) error {
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%s is not a real directory", dir)
	}
	probe, err := os.CreateTemp(dir, ".tdrive-portable-probe-*")
	if err != nil {
		return err
	}
	name := probe.Name()
	_, writeErr := probe.Write([]byte("ok"))
	closeErr := probe.Close()
	removeErr := os.Remove(name)
	for _, err := range []error{writeErr, closeErr, removeErr} {
		if err != nil {
			return err
		}
	}
	return nil
}

// PortableRoot reports the active portable folder ("" when off).
func PortableRoot() string {
	portableMu.RLock()
	defer portableMu.RUnlock()
	return portableRoot
}

// PortableIssue explains why a portable folder next to the executable was
// not used ("" when there was none or it is active).
func PortableIssue() string {
	portableMu.RLock()
	defer portableMu.RUnlock()
	return portableIssue
}

// portableCandidates lists the folders that may hold TDrive-portable.
func portableCandidates() []string {
	var candidates []string
	if image := os.Getenv("APPIMAGE"); image != "" && filepath.IsAbs(image) {
		candidates = append(candidates, filepath.Dir(image))
	}
	executable, err := os.Executable()
	if err != nil {
		return candidates
	}
	if resolved, err := filepath.EvalSymlinks(executable); err == nil {
		executable = resolved
	}
	dir := filepath.Dir(executable)
	candidates = append(candidates, dir)
	// TDrive.app/Contents/MacOS/TDrive: also look next to the bundle.
	if bundle := strings.Index(dir, ".app"+string(filepath.Separator)+"Contents"); bundle >= 0 {
		candidates = append(candidates, filepath.Dir(dir[:bundle+len(".app")]))
	}
	return candidates
}

func findPortableRoot(candidates []string) string {
	for _, dir := range candidates {
		root := filepath.Join(dir, PortableDirName)
		info, err := os.Lstat(root)
		if err == nil && info.IsDir() && info.Mode()&os.ModeSymlink == 0 {
			return root
		}
	}
	return ""
}

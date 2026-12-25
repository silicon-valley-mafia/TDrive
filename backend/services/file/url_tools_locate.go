package file

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// Where a helper tool was found, as reported to Settings.
const (
	// URLToolSourceOverride: an explicit TDRIVE_*_PATH environment variable.
	URLToolSourceOverride = "override"
	// URLToolSourcePath: the system PATH, as TDrive was started with it or as
	// it is saved now (a tool installed while TDrive runs).
	URLToolSourcePath = "path"
	// URLToolSourceFolder: a well-known install folder (TDrive's tools folder,
	// winget, Scoop, Chocolatey, pip/pipx, Homebrew, MacPorts, Snap).
	URLToolSourceFolder = "folder"
	// URLToolSourceDownloaded: TDrive's own per-user tools folder, where
	// Settings > Imports downloads the helpers that are missing.
	URLToolSourceDownloaded = "downloaded"

	urlToolMaxGlobMatches = 200
)

// Test seams.
var (
	urlToolLookPath       = exec.LookPath
	urlToolSystemPathFunc = urlToolSystemPathDirs
	urlToolSearchDirsFunc = urlToolSearchDirs
)

// urlToolNames lists the file names one tool may be installed under, without
// the Windows .exe suffix. yt-dlp's standalone release builds keep their
// platform suffix when they are downloaded by hand.
func urlToolNames(name string) []string {
	names := []string{name}
	if name == URLToolYTDLP {
		switch runtime.GOOS {
		case "windows":
			names = append(names, "yt-dlp_x86")
		case "darwin":
			names = append(names, "yt-dlp_macos")
		case "linux":
			names = append(names, "yt-dlp_linux")
		}
	}
	return names
}

// locateURLTool resolves a tool deterministically and reports where it came
// from: an explicit environment override wins, then the PATH TDrive started
// with, then the PATH as saved now, then a fixed list of install folders and
// last the folder TDrive downloads helpers into.
// The result is an absolute path; tools are never run through a shell.
func locateURLTool(name string) (string, string, error) {
	if envName := urlToolEnv[name]; envName != "" {
		if override := strings.TrimSpace(os.Getenv(envName)); override != "" {
			if !filepath.IsAbs(override) || !regularExecutable(override) {
				return "", "", fmt.Errorf("%w: %s points to an unusable file", ErrURLToolMissing, envName)
			}
			return override, URLToolSourceOverride, nil
		}
	}
	names := urlToolNames(name)
	for _, candidate := range names {
		if found, err := urlToolLookPath(urlToolExecutableName(candidate)); err == nil {
			if absolute, absErr := filepath.Abs(found); absErr == nil && regularExecutable(absolute) {
				return absolute, URLToolSourcePath, nil
			}
		}
	}
	// A desktop app keeps the PATH it was started with: a tool installed by
	// winget, Scoop or pip while TDrive (or Explorer) runs is only on the
	// saved PATH, and GUI apps on macOS start with a minimal PATH.
	if found := findURLToolIn(urlToolSystemPathFunc(), names); found != "" {
		return found, URLToolSourcePath, nil
	}
	if found := findURLToolIn(urlToolSearchDirsFunc(), names); found != "" {
		return found, URLToolSourceFolder, nil
	}
	// Downloaded copies come last, so a tool the user installs later wins.
	if found := findURLToolIn([]string{urlToolDownloadDirFunc()}, names); found != "" {
		return found, URLToolSourceDownloaded, nil
	}
	return "", "", fmt.Errorf("%w: %s", ErrURLToolMissing, name)
}

// findURLToolIn returns the first regular executable named one of names in
// dirs, skipping relative and repeated folders.
func findURLToolIn(dirs []string, names []string) string {
	seen := map[string]bool{}
	for _, dir := range dirs {
		dir = strings.Trim(strings.TrimSpace(dir), `"`)
		if dir == "" || !filepath.IsAbs(dir) {
			continue
		}
		key := filepath.Clean(dir)
		if runtime.GOOS == "windows" {
			key = strings.ToLower(key)
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		for _, candidate := range names {
			path := filepath.Join(dir, urlToolExecutableName(candidate))
			if regularExecutable(path) {
				return path
			}
		}
	}
	return ""
}

// globURLToolDirs expands a folder pattern, newest-looking names first (so
// Python313 wins over Python39), capped so a huge folder cannot stall lookup.
func globURLToolDirs(pattern string) []string {
	matches, err := filepath.Glob(pattern)
	if err != nil || len(matches) == 0 {
		return nil
	}
	sort.Sort(sort.Reverse(sort.StringSlice(matches)))
	if len(matches) > urlToolMaxGlobMatches {
		matches = matches[:urlToolMaxGlobMatches]
	}
	dirs := make([]string, 0, len(matches))
	for _, match := range matches {
		if info, statErr := os.Stat(match); statErr == nil && info.IsDir() {
			dirs = append(dirs, match)
		}
	}
	return dirs
}

// urlToolSearchDirs are checked after PATH: folders package managers install
// helpers into even when they are not (yet) on the PATH TDrive can see.
func urlToolSearchDirs() []string {
	dirs := []string{}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		dirs = append(dirs, filepath.Join(dir, "tools"), dir)
	}
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "darwin":
		dirs = append(dirs, "/opt/homebrew/bin", "/usr/local/bin", "/opt/local/bin")
		if home != "" {
			dirs = append(dirs, filepath.Join(home, ".local", "bin"), filepath.Join(home, "bin"))
			dirs = append(dirs, globURLToolDirs(filepath.Join(home, "Library", "Python", "*", "bin"))...)
		}
		dirs = append(dirs, globURLToolDirs("/Library/Frameworks/Python.framework/Versions/*/bin")...)
	case "linux", "freebsd", "openbsd", "netbsd":
		dirs = append(dirs, "/usr/local/bin", "/usr/bin", "/snap/bin", "/home/linuxbrew/.linuxbrew/bin")
		if home != "" {
			dirs = append(dirs, filepath.Join(home, ".local", "bin"), filepath.Join(home, "bin"), filepath.Join(home, ".linuxbrew", "bin"))
		}
	case "windows":
		dirs = append(dirs, windowsURLToolDirs()...)
	}
	return dirs
}

func windowsURLToolDirs() []string {
	dirs := []string{}
	local := os.Getenv("LOCALAPPDATA")
	roaming := os.Getenv("APPDATA")
	profile := os.Getenv("USERPROFILE")
	programData := os.Getenv("ProgramData")
	if programData == "" {
		programData = `C:\ProgramData`
	}
	if local != "" {
		winget := filepath.Join(local, "Microsoft", "WinGet")
		dirs = append(dirs, filepath.Join(winget, "Links"))
	}
	// Scoop (per user, custom and global) and Chocolatey shims.
	if scoop := os.Getenv("SCOOP"); scoop != "" {
		dirs = append(dirs, filepath.Join(scoop, "shims"))
	}
	if profile != "" {
		dirs = append(dirs, filepath.Join(profile, "scoop", "shims"))
	}
	if scoopGlobal := os.Getenv("SCOOP_GLOBAL"); scoopGlobal != "" {
		dirs = append(dirs, filepath.Join(scoopGlobal, "shims"))
	}
	dirs = append(dirs, filepath.Join(programData, "scoop", "shims"))
	if choco := os.Getenv("ChocolateyInstall"); choco != "" {
		dirs = append(dirs, filepath.Join(choco, "bin"))
	}
	dirs = append(dirs, filepath.Join(programData, "chocolatey", "bin"))
	// pip --user, python.org installs and pipx.
	if roaming != "" {
		dirs = append(dirs, globURLToolDirs(filepath.Join(roaming, "Python", "Python*", "Scripts"))...)
	}
	if local != "" {
		dirs = append(dirs, globURLToolDirs(filepath.Join(local, "Programs", "Python", "Python*", "Scripts"))...)
	}
	if programFiles := os.Getenv("ProgramFiles"); programFiles != "" {
		dirs = append(dirs, globURLToolDirs(filepath.Join(programFiles, "Python*", "Scripts"))...)
	}
	if profile != "" {
		dirs = append(dirs, filepath.Join(profile, ".local", "bin"))
	}
	// winget portable packages whose Links shortcut could not be created.
	if local != "" {
		packages := filepath.Join(local, "Microsoft", "WinGet", "Packages")
		dirs = append(dirs, globURLToolDirs(filepath.Join(packages, "*"))...)
		dirs = append(dirs, globURLToolDirs(filepath.Join(packages, "*", "*"))...)
		dirs = append(dirs, globURLToolDirs(filepath.Join(packages, "*", "*", "bin"))...)
	}
	return dirs
}

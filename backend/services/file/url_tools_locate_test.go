package file

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// isolateURLToolLookup clears overrides, PATH and the folder seams so a test
// only sees the tools it creates.
func isolateURLToolLookup(t *testing.T, pathDir string, systemDirs, folders []string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell-script helper fakes are Unix-only")
	}
	resetURLToolCache()
	t.Cleanup(resetURLToolCache)
	for _, envName := range urlToolEnv {
		t.Setenv(envName, "")
	}
	t.Setenv("PATH", pathDir)
	systemBefore, foldersBefore, downloadBefore := urlToolSystemPathFunc, urlToolSearchDirsFunc, urlToolDownloadDirFunc
	urlToolSystemPathFunc = func() []string { return systemDirs }
	urlToolSearchDirsFunc = func() []string { return folders }
	urlToolDownloadDirFunc = func() string { return "" }
	t.Cleanup(func() {
		urlToolSystemPathFunc, urlToolSearchDirsFunc, urlToolDownloadDirFunc = systemBefore, foldersBefore, downloadBefore
	})
}

func writeNamedFakeTool(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestFindURLToolUsesHelpersAlreadyOnPATH(t *testing.T) {
	dir := t.TempDir()
	isolateURLToolLookup(t, dir, nil, nil)
	ytdlp := writeNamedFakeTool(t, dir, "yt-dlp", "echo '2026.12.01'\n")
	aria2c := writeNamedFakeTool(t, dir, "aria2c", "echo 'aria2 version 1.37.0'\n")
	for name, want := range map[string]string{URLToolYTDLP: ytdlp, URLToolAria2c: aria2c} {
		found, err := FindURLTool(context.Background(), name)
		if err != nil {
			t.Fatalf("%s on PATH not found: %v", name, err)
		}
		if found.Path != want || found.Source != URLToolSourcePath || found.Version == "" {
			t.Fatalf("%s = %+v, want %s from PATH", name, found, want)
		}
	}
}

func TestFindURLToolReadsTheSavedPATH(t *testing.T) {
	saved := t.TempDir()
	isolateURLToolLookup(t, t.TempDir(), []string{"relative/ignored", saved}, nil)
	want := writeNamedFakeTool(t, saved, "yt-dlp", "echo '2026.12.01'\n")
	found, err := FindURLTool(context.Background(), URLToolYTDLP)
	if err != nil || found.Path != want || found.Source != URLToolSourcePath {
		t.Fatalf("tool on the saved PATH = %+v, %v; want %s", found, err, want)
	}
}

func TestFindURLToolSearchesInstallFolders(t *testing.T) {
	folder := t.TempDir()
	isolateURLToolLookup(t, t.TempDir(), nil, []string{folder})
	want := writeNamedFakeTool(t, folder, "aria2c", "echo 'aria2 version 1.37.0'\n")
	found, err := FindURLTool(context.Background(), URLToolAria2c)
	if err != nil || found.Path != want || found.Source != URLToolSourceFolder {
		t.Fatalf("tool in an install folder = %+v, %v; want %s", found, err, want)
	}
}

func TestFindURLToolAcceptsYTDLPReleaseName(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("release file name checked on Linux")
	}
	dir := t.TempDir()
	isolateURLToolLookup(t, dir, nil, nil)
	want := writeNamedFakeTool(t, dir, "yt-dlp_linux", "echo '2026.12.01'\n")
	found, err := FindURLTool(context.Background(), URLToolYTDLP)
	if err != nil || found.Path != want {
		t.Fatalf("yt-dlp_linux = %+v, %v; want %s", found, err, want)
	}
}

func TestFindURLToolPrefersPATHOverFolders(t *testing.T) {
	onPath, folder := t.TempDir(), t.TempDir()
	isolateURLToolLookup(t, onPath, nil, []string{folder})
	want := writeNamedFakeTool(t, onPath, "yt-dlp", "echo 'path copy'\n")
	writeNamedFakeTool(t, folder, "yt-dlp", "echo 'folder copy'\n")
	found, err := FindURLTool(context.Background(), URLToolYTDLP)
	if err != nil || found.Path != want || found.Version != "path copy" {
		t.Fatalf("found %+v, %v; want the PATH copy", found, err)
	}
}

func TestURLImportToolStatusesFindsAToolInstalledAfterAMiss(t *testing.T) {
	folder := t.TempDir()
	isolateURLToolLookup(t, t.TempDir(), nil, []string{folder})
	if _, err := FindURLTool(context.Background(), URLToolYTDLP); !errors.Is(err, ErrURLToolMissing) {
		t.Fatalf("missing tool: err = %v", err)
	}
	want := writeNamedFakeTool(t, folder, "yt-dlp", "echo '2026.12.01'\n")
	if _, err := FindURLTool(context.Background(), URLToolYTDLP); !errors.Is(err, ErrURLToolMissing) {
		t.Fatalf("miss was not cached: err = %v", err)
	}
	statuses := URLImportToolStatuses(context.Background())
	if len(statuses) != 3 || statuses[0].Name != URLToolYTDLP {
		t.Fatalf("statuses = %+v", statuses)
	}
	got := statuses[0]
	if !got.Available || got.Path != want || got.Source != URLToolSourceFolder || got.Version != "2026.12.01" {
		t.Fatalf("yt-dlp status after install = %+v; want it found in %s", got, want)
	}
	if statuses[1].Available || statuses[2].Available {
		t.Fatalf("absent tools reported available: %+v", statuses)
	}
}

func TestFindURLToolDropsCacheWhenTheFileIsRemoved(t *testing.T) {
	dir := t.TempDir()
	isolateURLToolLookup(t, dir, nil, nil)
	path := writeNamedFakeTool(t, dir, "aria2c", "echo 'aria2 version 1.37.0'\n")
	if _, err := FindURLTool(context.Background(), URLToolAria2c); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if found, err := FindURLTool(context.Background(), URLToolAria2c); err == nil {
		t.Fatalf("removed tool still reported: %+v", found)
	}
}

func TestFindURLToolDoesNotCacheASlowFirstStart(t *testing.T) {
	dir := t.TempDir()
	isolateURLToolLookup(t, dir, nil, nil)
	before := urlToolVersionTimeout
	urlToolVersionTimeout = 200 * time.Millisecond
	t.Cleanup(func() { urlToolVersionTimeout = before })
	writeNamedFakeTool(t, dir, "yt-dlp", "/bin/sleep 2\necho slow\n")
	if _, err := FindURLTool(context.Background(), URLToolYTDLP); !errors.Is(err, ErrURLToolMissing) {
		t.Fatalf("slow probe: err = %v", err)
	}
	urlToolCacheMu.Lock()
	_, cached := urlToolCache[URLToolYTDLP]
	urlToolCacheMu.Unlock()
	if cached {
		t.Fatal("a version probe that timed out was cached as missing")
	}
}

func TestFindURLToolInSkipsRelativeAndRepeatedFolders(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script helper fakes are Unix-only")
	}
	dir := t.TempDir()
	want := writeNamedFakeTool(t, dir, "aria2c", "echo ok\n")
	if got := findURLToolIn([]string{"", ".", "bin", `"` + dir + `"`, dir}, []string{"aria2c"}); got != want {
		t.Fatalf("findURLToolIn = %q, want %q", got, want)
	}
	if got := findURLToolIn([]string{"."}, []string{"aria2c"}); got != "" {
		t.Fatalf("relative folder used: %q", got)
	}
}

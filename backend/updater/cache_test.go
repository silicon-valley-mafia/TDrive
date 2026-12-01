package updater

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func touch(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestResolveDefaultCacheDirKeepsPersistentUserCache(t *testing.T) {
	tempCalled := false
	got := resolveDefaultCacheDir(
		func() (string, error) { return filepath.Join("home", "cache"), nil },
		func(_, _ string) (string, error) {
			tempCalled = true
			return "", nil
		},
	)

	want := filepath.Join("home", "cache", "TDrive", "updates")
	if got != want {
		t.Fatalf("default cache dir = %q, want %q", got, want)
	}
	if tempCalled {
		t.Fatal("private temporary fallback must not run when the user cache is available")
	}
}

func TestResolveDefaultCacheDirCreatesPrivateUnpredictableFallback(t *testing.T) {
	tempRoot := t.TempDir()
	var requestedRoot, requestedPattern string
	makeTemp := func(root, pattern string) (string, error) {
		requestedRoot, requestedPattern = root, pattern
		return os.MkdirTemp(tempRoot, pattern)
	}
	userCacheUnavailable := func() (string, error) {
		return "", errors.New("user cache unavailable")
	}

	first := resolveDefaultCacheDir(userCacheUnavailable, makeTemp)
	second := resolveDefaultCacheDir(userCacheUnavailable, makeTemp)

	if first == "" || second == "" {
		t.Fatal("private temporary fallback must return a usable directory")
	}
	if first == second {
		t.Fatalf("fallback cache directories must be unpredictable, both were %q", first)
	}
	if filepath.Dir(first) != tempRoot || filepath.Dir(second) != tempRoot {
		t.Fatalf("fallback cache directories must come from MkdirTemp: %q and %q", first, second)
	}
	if requestedRoot != "" || requestedPattern != "TDrive-updates-*" {
		t.Fatalf("MkdirTemp called with root %q and pattern %q", requestedRoot, requestedPattern)
	}
	if runtime.GOOS != "windows" {
		for _, dir := range []string{first, second} {
			info, err := os.Stat(dir)
			if err != nil {
				t.Fatalf("stat fallback cache %q: %v", dir, err)
			}
			if got := info.Mode().Perm(); got != 0o700 {
				t.Fatalf("fallback cache permissions = %#o, want 0700", got)
			}
		}
	}
}

func TestResolveDefaultCacheDirFailsClosedWhenPrivateFallbackFails(t *testing.T) {
	got := resolveDefaultCacheDir(
		func() (string, error) { return "", errors.New("user cache unavailable") },
		func(_, _ string) (string, error) { return "", errors.New("temp unavailable") },
	)
	if got != "" {
		t.Fatalf("cache dir = %q, want empty path so download fails closed", got)
	}
}

func TestNewWithUnavailableCacheDoesNotPruneWorkingDirectory(t *testing.T) {
	work := t.TempDir()
	t.Chdir(work)
	name := "TDrive-v1.6.0-macos-arm64.zip"
	if err := os.WriteFile(name, []byte("working directory file"), 0o600); err != nil {
		t.Fatalf("write working-directory payload: %v", err)
	}

	New(Options{CurrentVersion: "1.7.0", CacheDir: "", Installer: &fakeInstaller{}, Source: &fakeSource{}})

	if !exists(filepath.Join(work, name)) {
		t.Fatalf("empty cache path must not prune matching files from the working directory")
	}
}

func TestCheckDoesNotReuseWorkingDirectoryPayloadWhenCacheIsUnavailable(t *testing.T) {
	f := newFixture(t, "1.6.0", "1.7.0")
	f.service.opts.CacheDir = "" // Simulate failure to allocate the private fallback.
	t.Chdir(t.TempDir())
	if err := os.WriteFile(f.assetName, f.payload, 0o600); err != nil {
		t.Fatalf("write working-directory payload: %v", err)
	}

	got := f.service.Check(t.Context())
	if got.Phase != PhaseAvailable || got.Installable || got.InstallHint == "" {
		t.Fatalf("unavailable cache must disable automatic install, got %+v", got)
	}
	var notInstallable *NotInstallableError
	if err := f.service.StartDownload(); !errors.As(err, &notInstallable) {
		t.Fatalf("StartDownload = %v, want NotInstallableError", err)
	}
}

func TestRemoveCacheFileWithValidatorPinsRootAgainstPathReplacement(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("renaming an opened update cache directory is not supported on Windows")
	}
	dir := filepath.Join(t.TempDir(), "updates")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	name := "TDrive-v1.6.0-macos-arm64.zip"
	if err := os.WriteFile(filepath.Join(dir, name), []byte("selected-volume payload"), 0o600); err != nil {
		t.Fatal(err)
	}
	openedDir := dir + "-opened"
	calls := 0
	validate := func() error {
		calls++
		if calls == 3 {
			if err := os.Rename(dir, openedDir); err != nil {
				return err
			}
			if err := os.Mkdir(dir, 0o700); err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(dir, name), []byte("underlying replacement"), 0o600); err != nil {
				return err
			}
		}
		return nil
	}

	if err := removeCacheFileWithValidator(dir, name, validate); err != nil {
		t.Fatalf("remove rooted cache file: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(got) != "underlying replacement" {
		t.Fatalf("underlying replacement changed: contents=%q err=%v", got, err)
	}
	if _, err := os.Stat(filepath.Join(openedDir, name)); !os.IsNotExist(err) {
		t.Fatalf("opened cache entry was not removed: %v", err)
	}
}
func TestNewDoesNotPruneCacheWhenSelectedVolumeIsUnavailable(t *testing.T) {
	dir := t.TempDir()
	oldPayload := filepath.Join(dir, "TDrive-v1.6.0-macos-arm64.zip")
	touch(t, dir, filepath.Base(oldPayload))

	svc := New(Options{
		CurrentVersion: "1.7.0",
		CacheDir:       dir,
		CacheValidator: func() error { return errors.New("selected cache volume is unavailable") },
		Installer:      &fakeInstaller{},
		Source:         &fakeSource{},
	})
	defer svc.Close()

	if !exists(oldPayload) {
		t.Fatal("updater constructor pruned cache files while the selected volume was unavailable")
	}
}

func TestEnsureCacheDirCreatesOwnerOnlyDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "TDrive", "updates")
	if err := ensureCacheDir(dir); err != nil {
		t.Fatalf("ensure cache dir: %v", err)
	}
	if runtime.GOOS == "windows" {
		return
	}

	info, err := os.Stat(dir)
	if err != nil {
		t.Fatalf("stat cache dir: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o700 {
		t.Fatalf("cache permissions = %#o, want 0700", got)
	}
}

func TestEnsureCacheDirTightensExistingDirectory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not expose Unix permission bits")
	}
	dir := filepath.Join(t.TempDir(), "updates")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatalf("create legacy cache dir: %v", err)
	}
	if err := ensureCacheDir(dir); err != nil {
		t.Fatalf("ensure cache dir: %v", err)
	}

	info, err := os.Stat(dir)
	if err != nil {
		t.Fatalf("stat cache dir: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o700 {
		t.Fatalf("legacy cache permissions = %#o, want 0700", got)
	}
}

func TestEnsureCacheDirWithValidatorPinsParentAgainstPathReplacement(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("renaming an opened update parent is not supported on Windows")
	}
	parent := filepath.Join(t.TempDir(), "cache")
	if err := os.Mkdir(parent, 0o700); err != nil {
		t.Fatal(err)
	}
	updates := filepath.Join(parent, "updates")
	openedParent := parent + "-opened"
	calls := 0
	validate := func() error {
		calls++
		if calls == 2 {
			if err := os.Rename(parent, openedParent); err != nil {
				return err
			}
			if err := os.Mkdir(parent, 0o700); err != nil {
				return err
			}
		}
		return nil
	}

	if err := ensureCacheDirWithValidator(updates, validate); err == nil {
		t.Fatal("expected ensure to reject a cache path replaced during creation")
	}
	if info, err := os.Stat(filepath.Join(openedParent, "updates")); err != nil || !info.IsDir() {
		t.Fatalf("opened cache parent did not receive updates directory: info=%v err=%v", info, err)
	}
	if _, err := os.Lstat(updates); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("replacement parent was modified: %v", err)
	}
}
func TestEnsureCacheDirWithValidatorRejectsUpdatesSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating directory symlinks may require elevated privileges on Windows")
	}
	parent := t.TempDir()
	outside := t.TempDir()
	updates := filepath.Join(parent, "updates")
	if err := os.Symlink(outside, updates); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	if err := ensureCacheDirWithValidator(updates, func() error { return nil }); err == nil {
		t.Fatal("expected symlinked updates directory to be rejected")
	}
	entries, err := os.ReadDir(outside)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("updates symlink target was modified: %v", entries)
	}
}

func TestEnsureCacheDirWithValidatorDoesNotChmodReplacementTarget(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating directory symlinks may require elevated privileges on Windows")
	}
	parent := t.TempDir()
	updates := filepath.Join(parent, "updates")
	outside := filepath.Join(parent, "outside")
	if err := os.Mkdir(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	calls := 0
	validate := func() error {
		calls++
		if calls == 3 {
			if err := os.Remove(updates); err != nil {
				return err
			}
			if err := os.Symlink(outside, updates); err != nil {
				return err
			}
		}
		return nil
	}

	if err := ensureCacheDirWithValidator(updates, validate); err == nil {
		t.Fatal("expected an updates path replaced with a symlink to fail")
	}
	info, err := os.Stat(outside)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o755 {
		t.Fatalf("replacement target permissions = %#o, want 0755", got)
	}
}
func TestEnsureCacheDirWithValidatorFailsBeforeCreatingDirectory(t *testing.T) {
	base := filepath.Join(t.TempDir(), "unmounted", "updates")
	validate := func() error { return errors.New("selected cache volume is unavailable") }

	if err := ensureCacheDirWithValidator(base, validate); err == nil {
		t.Fatal("expected unavailable cache volume to prevent directory creation")
	}
	if _, err := os.Stat(base); !os.IsNotExist(err) {
		t.Fatalf("update cache directory was created on an unavailable volume: %v", err)
	}
}

func TestPruneCacheWithValidatorDoesNotDeleteWhenVolumeIsUnavailable(t *testing.T) {
	dir := t.TempDir()
	oldPayload := filepath.Join(dir, "TDrive-v1.6.0-macos-arm64.zip")
	partial := filepath.Join(dir, "TDrive-v1.8.0-macos-arm64.zip.part")
	touch(t, dir, filepath.Base(oldPayload))
	touch(t, dir, filepath.Base(partial))

	pruneCacheWithValidator(dir, mustVersion(t, "1.7.0"), func() error {
		return errors.New("selected cache volume is unavailable")
	})
	if !exists(oldPayload) || !exists(partial) {
		t.Fatal("cache pruning modified files while the selected volume was unavailable")
	}
}

func TestPruneCacheRevalidatesBeforeEachDeletion(t *testing.T) {
	dir := t.TempDir()
	oldPayload := filepath.Join(dir, "TDrive-v1.6.0-macos-arm64.zip")
	partial := filepath.Join(dir, "TDrive-v1.8.0-macos-arm64.zip.part")
	touch(t, dir, filepath.Base(oldPayload))
	touch(t, dir, filepath.Base(partial))

	calls := 0
	pruneCacheWithValidator(dir, mustVersion(t, "1.7.0"), func() error {
		calls++
		if calls >= 3 {
			return errors.New("volume disappeared")
		}
		return nil
	})
	if calls < 3 {
		t.Fatalf("validator calls = %d, want per-entry revalidation before deletion", calls)
	}
	if !exists(oldPayload) || !exists(partial) {
		t.Fatal("prune deleted an entry after the selected cache volume became unavailable")
	}
}

func TestPruneCacheExceptWithValidatorPreservesFilesWhenUnavailable(t *testing.T) {
	dir := t.TempDir()
	oldPayload := filepath.Join(dir, "TDrive-v1.7.0-macos-arm64.zip")
	keepPayload := filepath.Join(dir, "TDrive-v1.8.0-macos-arm64.zip")
	touch(t, dir, filepath.Base(oldPayload))
	touch(t, dir, filepath.Base(keepPayload))

	pruneCacheExceptWithValidator(dir, filepath.Base(keepPayload), func() error {
		return errors.New("selected cache volume is unavailable")
	})
	if !exists(oldPayload) || !exists(keepPayload) {
		t.Fatal("cache pruning modified files while the selected volume was unavailable")
	}
}

func TestPruneCacheDropsOldAndPartialPayloads(t *testing.T) {
	dir := t.TempDir()
	touch(t, dir, "TDrive-v1.6.0-macos-arm64.zip")
	touch(t, dir, "TDrive-v1.7.0-macos-arm64.zip")
	touch(t, dir, "TDrive-v1.8.0-macos-arm64.zip")
	touch(t, dir, "TDrive-v1.8.0-macos-arm64.zip.part")
	touch(t, dir, "unrelated.txt")

	pruneCache(dir, mustVersion(t, "1.7.0"))

	if exists(filepath.Join(dir, "TDrive-v1.6.0-macos-arm64.zip")) || exists(filepath.Join(dir, "TDrive-v1.7.0-macos-arm64.zip")) {
		t.Fatalf("payloads at or below the running version must be removed")
	}
	if exists(filepath.Join(dir, "TDrive-v1.8.0-macos-arm64.zip.part")) {
		t.Fatalf("partial downloads must be removed")
	}
	if !exists(filepath.Join(dir, "TDrive-v1.8.0-macos-arm64.zip")) || !exists(filepath.Join(dir, "unrelated.txt")) {
		t.Fatalf("newer payloads and foreign files must survive")
	}
}

func TestPruneCacheExceptKeepsOnlyTheNamedPayload(t *testing.T) {
	dir := t.TempDir()
	touch(t, dir, "TDrive-v1.7.0-macos-arm64.zip")
	touch(t, dir, "TDrive-v1.8.0-macos-arm64.zip")
	pruneCacheExcept(dir, "TDrive-v1.8.0-macos-arm64.zip")
	if exists(filepath.Join(dir, "TDrive-v1.7.0-macos-arm64.zip")) {
		t.Fatalf("superseded payload must be removed")
	}
	if !exists(filepath.Join(dir, "TDrive-v1.8.0-macos-arm64.zip")) {
		t.Fatalf("kept payload must survive")
	}
}

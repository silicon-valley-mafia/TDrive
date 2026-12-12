package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"TDrive/backend/updater"
)

func TestRestartCommandWaitsForThisProcess(t *testing.T) {
	t.Setenv("APPIMAGE", "")
	command, err := restartCommand("linux", 4242)
	if err != nil {
		t.Fatal(err)
	}
	args := strings.Join(command.Args[1:], " ")
	if args != updater.WaitForPIDFlag+" 4242" {
		t.Fatalf("restart args = %q", args)
	}
	if pid, ok := updater.WaitPIDFromArgs(command.Args[1:]); !ok || pid != 4242 {
		t.Fatalf("relaunched process would not wait: %d %t", pid, ok)
	}
}

func TestRestartCommandPrefersAppImage(t *testing.T) {
	image := filepath.Join(t.TempDir(), "TDrive.AppImage")
	t.Setenv("APPIMAGE", image)
	command, err := restartCommand("linux", 7)
	if err != nil {
		t.Fatal(err)
	}
	if command.Path != image && command.Args[0] != image {
		t.Fatalf("restart uses %q, want the AppImage", command.Args[0])
	}
}

func TestCopyThumbnailTreeKeepsExistingAndTimes(t *testing.T) {
	source := t.TempDir()
	target := filepath.Join(t.TempDir(), "thumbnails")
	old := time.Now().Add(-72 * time.Hour).Truncate(time.Second)
	files := map[string]string{
		filepath.Join("ab", "one"): "first",
		filepath.Join("cd", "two"): "second",
		"index":                    "idx",
	}
	for name, content := range files {
		path := filepath.Join(source, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(target, "cd"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "cd", "two"), []byte("newer"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(source, "index"), filepath.Join(source, "link")); err != nil {
		t.Logf("symlink unsupported: %v", err)
	}

	result, err := copyThumbnailTree(source, target)
	if err != nil {
		t.Fatal(err)
	}
	if result.Files != 2 || result.Skipped != 1 {
		t.Fatalf("result = %+v, want 2 copied and 1 skipped", result)
	}
	content, err := os.ReadFile(filepath.Join(target, "cd", "two"))
	if err != nil || string(content) != "newer" {
		t.Fatalf("existing file overwritten: %q %v", content, err)
	}
	info, err := os.Stat(filepath.Join(target, "ab", "one"))
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModTime().Equal(old) {
		t.Fatalf("mtime = %v, want %v", info.ModTime(), old)
	}
	if _, err := os.Lstat(filepath.Join(target, "link")); !os.IsNotExist(err) {
		t.Fatal("symlinks must not be copied")
	}
}

func TestCopyThumbnailTreeWithoutSource(t *testing.T) {
	result, err := copyThumbnailTree(filepath.Join(t.TempDir(), "missing"), filepath.Join(t.TempDir(), "thumbnails"))
	if err != nil || result.Files != 0 {
		t.Fatalf("missing source: %+v %v", result, err)
	}
}

func TestFormatBytes(t *testing.T) {
	for size, want := range map[int64]string{
		512:     "512 B",
		2048:    "2.0 KB",
		5 << 30: "5.0 GB",
	} {
		if got := formatBytes(size); got != want {
			t.Fatalf("formatBytes(%d) = %q, want %q", size, got, want)
		}
	}
}

func TestStorageDiagnosticsText(t *testing.T) {
	text := storageDiagnosticsText(StorageDiagnostics{
		Version: "1.2.3", OS: "linux/amd64", CacheDirectory: "/c/TDrive",
		CacheFreeBytes: -1, Portable: true, PortableRoot: "/usb/TDrive-portable",
		CacheIssue: "volume missing",
	})
	for _, want := range []string{"Version: 1.2.3", "Cache folder: /c/TDrive", "Cache disk free: unknown", "Portable folder: /usb/TDrive-portable", "Cache issue: volume missing", "Temporary files folder: cache folder"} {
		if !strings.Contains(text, want) {
			t.Fatalf("diagnostics missing %q:\n%s", want, text)
		}
	}
}

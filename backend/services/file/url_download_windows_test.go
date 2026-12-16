//go:build windows

package file

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestURLDownloaderWindowsLongStagingPathAndReservedNames stages into a
// directory deeper than MAX_PATH and serves names Windows reserves.
func TestURLDownloaderWindowsLongStagingPathAndReservedNames(t *testing.T) {
	deep := t.TempDir()
	for len(deep) < 300 {
		deep = filepath.Join(deep, strings.Repeat("d", 40))
	}
	if err := os.MkdirAll(deep, 0o700); err != nil {
		t.Fatalf("create long staging path: %v", err)
	}
	for disposition, want := range map[string]string{
		`attachment; filename="CON.txt"`:             "_CON.txt",
		`attachment; filename="lpt1"`:                "_lpt1",
		`attachment; filename="report.pdf. . "`:      "report.pdf",
		`attachment; filename="data:stream.bin"`:     "datastream.bin",
		`attachment; filename*=UTF-8''%E2%80%AE.exe`: ".exe",
	} {
		disposition, want := disposition, want
		t.Run(want, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Disposition", disposition)
				_, _ = w.Write([]byte{0x89, 'P', 'N', 'G', 1, 2, 3})
			}))
			defer server.Close()
			d := hardenedTestDownloader(t, server.Listener)
			result, err := d.Download(context.Background(), testServerURL(t, server, "win.example")+"/x", deep, nil)
			if err != nil {
				t.Fatalf("Download into long path: %v", err)
			}
			if result.Name != want {
				t.Fatalf("name = %q, want %q", result.Name, want)
			}
			// The staged name can be reused as a real Windows file name.
			target := filepath.Join(filepath.Dir(result.Path), result.Name)
			if err := os.Rename(result.Path, target); err != nil {
				t.Fatalf("rename staged file to %q: %v", result.Name, err)
			}
			if err := os.RemoveAll(filepath.Dir(result.Path)); err != nil {
				t.Fatalf("remove stage with an open-free handle: %v", err)
			}
		})
	}
}

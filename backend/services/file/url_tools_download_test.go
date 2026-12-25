package file

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// useFakeGitHub points release and API lookups at a local server.
func useFakeGitHub(t *testing.T, handler http.Handler) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	base, api := urlToolGitHubBase, urlToolGitHubAPIBase
	urlToolGitHubBase, urlToolGitHubAPIBase = server.URL, server.URL
	t.Cleanup(func() { urlToolGitHubBase, urlToolGitHubAPIBase = base, api })
	return server
}

func zipWith(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for name, data := range files {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func folderEntries(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func TestDownloadURLToolSavesAVerifiedYTDLP(t *testing.T) {
	body := []byte("#!/bin/sh\necho 2026.12.01\n")
	mux := http.NewServeMux()
	mux.HandleFunc("/yt-dlp/yt-dlp/releases/latest/download/yt-dlp_linux", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(body)
	})
	mux.HandleFunc("/yt-dlp/yt-dlp/releases/latest/download/SHA2-256SUMS", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, "%s  yt-dlp.exe\n%s  yt-dlp_linux\n", strings.Repeat("0", 64), sha256Hex(body))
	})
	useFakeGitHub(t, mux)
	dir := filepath.Join(t.TempDir(), "tools")

	saved, err := downloadURLTool(context.Background(), URLToolYTDLP, dir, "linux", "amd64")
	if err != nil {
		t.Fatalf("download: %v", err)
	}
	if saved != filepath.Join(dir, "yt-dlp") {
		t.Fatalf("saved as %s", saved)
	}
	got, err := os.ReadFile(saved)
	if err != nil || !bytes.Equal(got, body) {
		t.Fatalf("saved content = %q, %v", got, err)
	}
	if runtime.GOOS != "windows" {
		if info, _ := os.Stat(saved); info.Mode().Perm()&0o111 == 0 {
			t.Fatalf("saved tool is not executable: %v", info.Mode())
		}
	}
	if names := folderEntries(t, dir); len(names) != 1 {
		t.Fatalf("tools folder holds %v, want only yt-dlp", names)
	}
}

func TestDownloadURLToolRejectsAChecksumMismatch(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/yt-dlp/yt-dlp/releases/latest/download/yt-dlp_macos", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("tampered"))
	})
	mux.HandleFunc("/yt-dlp/yt-dlp/releases/latest/download/SHA2-256SUMS", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, "%s  yt-dlp_macos\n", sha256Hex([]byte("original")))
	})
	useFakeGitHub(t, mux)
	dir := t.TempDir()

	if _, err := downloadURLTool(context.Background(), URLToolYTDLP, dir, "darwin", "arm64"); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("err = %v, want a checksum mismatch", err)
	}
	if names := folderEntries(t, dir); len(names) != 0 {
		t.Fatalf("a rejected download left %v behind", names)
	}
}

func TestDownloadURLToolUnpacksFFmpegFromTheWindowsZip(t *testing.T) {
	ffmpeg := []byte("MZ ffmpeg")
	archive := zipWith(t, map[string][]byte{
		"ffmpeg-master-latest-win64-gpl/LICENSE.txt":     []byte("GPL"),
		"ffmpeg-master-latest-win64-gpl/bin/ffprobe.exe": []byte("MZ ffprobe"),
		"ffmpeg-master-latest-win64-gpl/bin/ffmpeg.exe":  ffmpeg,
	})
	mux := http.NewServeMux()
	mux.HandleFunc("/BtbN/FFmpeg-Builds/releases/download/latest/ffmpeg-master-latest-win64-gpl.zip", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(archive)
	})
	mux.HandleFunc("/BtbN/FFmpeg-Builds/releases/download/latest/checksums.sha256", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, "%s  ffmpeg-master-latest-win64-gpl.zip\n", sha256Hex(archive))
	})
	useFakeGitHub(t, mux)
	dir := t.TempDir()

	saved, err := downloadURLTool(context.Background(), URLToolFFmpeg, dir, "windows", "amd64")
	if err != nil {
		t.Fatalf("download: %v", err)
	}
	got, _ := os.ReadFile(saved)
	if filepath.Base(saved) != "ffmpeg.exe" || !bytes.Equal(got, ffmpeg) {
		t.Fatalf("saved %s = %q", saved, got)
	}
	if names := folderEntries(t, dir); len(names) != 1 {
		t.Fatalf("tools folder holds %v, want only ffmpeg.exe", names)
	}
}

func TestDownloadURLToolUnpacksFFmpegFromTheLinuxTarXZ(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("tar.xz builds are used on Linux")
	}
	for _, tool := range []string{"tar", "xz"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not installed", tool)
		}
	}
	source := t.TempDir()
	bin := filepath.Join(source, "ffmpeg-master-latest-linux64-gpl", "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	ffmpeg := []byte("#!/bin/sh\necho ffmpeg version test\n")
	if err := os.WriteFile(filepath.Join(bin, "ffmpeg"), ffmpeg, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "ffprobe"), []byte("probe"), 0o755); err != nil {
		t.Fatal(err)
	}
	archivePath := filepath.Join(t.TempDir(), "build.tar.xz")
	if output, err := exec.Command("tar", "-cJf", archivePath, "-C", source, "ffmpeg-master-latest-linux64-gpl").CombinedOutput(); err != nil {
		t.Fatalf("tar: %v: %s", err, output)
	}
	archive, err := os.ReadFile(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/BtbN/FFmpeg-Builds/releases/download/latest/ffmpeg-master-latest-linux64-gpl.tar.xz", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(archive)
	})
	mux.HandleFunc("/BtbN/FFmpeg-Builds/releases/download/latest/checksums.sha256", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, "%s  ffmpeg-master-latest-linux64-gpl.tar.xz\n", sha256Hex(archive))
	})
	useFakeGitHub(t, mux)
	dir := t.TempDir()

	saved, err := downloadURLTool(context.Background(), URLToolFFmpeg, dir, "linux", "amd64")
	if err != nil {
		t.Fatalf("download: %v", err)
	}
	got, _ := os.ReadFile(saved)
	if saved != filepath.Join(dir, "ffmpeg") || !bytes.Equal(got, ffmpeg) {
		t.Fatalf("saved %s = %q", saved, got)
	}
	if names := folderEntries(t, dir); len(names) != 1 {
		t.Fatalf("tools folder holds %v, want only ffmpeg", names)
	}
}

func TestDownloadURLToolFindsAria2InTheLatestRelease(t *testing.T) {
	aria2c := []byte("MZ aria2c")
	archive := zipWith(t, map[string][]byte{
		"aria2-1.37.0-win-64bit-build1/README.html": []byte("readme"),
		"aria2-1.37.0-win-64bit-build1/aria2c.exe":  aria2c,
	})
	for _, test := range []struct {
		name    string
		digest  string
		wantErr string
	}{
		{name: "verified", digest: "sha256:" + sha256Hex(archive)},
		{name: "no digest published"},
		{name: "digest mismatch", digest: "sha256:" + sha256Hex([]byte("other")), wantErr: "checksum"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var mu sync.Mutex
			userAgent := ""
			mux := http.NewServeMux()
			mux.HandleFunc("/repos/aria2/aria2/releases/latest", func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				userAgent = r.Header.Get("User-Agent")
				mu.Unlock()
				release := `{"tag_name":"release-1.37.0","assets":[` +
					`{"name":"aria2-1.37.0-win-32bit-build1.zip","browser_download_url":"%[1]s/aria2/aria2/releases/download/release-1.37.0/aria2-1.37.0-win-32bit-build1.zip","digest":null},` +
					`{"name":"aria2-1.37.0-win-64bit-build1.zip","browser_download_url":"%[1]s/aria2/aria2/releases/download/release-1.37.0/aria2-1.37.0-win-64bit-build1.zip","digest":%[2]q}]}`
				fmt.Fprintf(w, release, "http://"+r.Host, test.digest)
			})
			mux.HandleFunc("/aria2/aria2/releases/download/release-1.37.0/aria2-1.37.0-win-64bit-build1.zip", func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write(archive)
			})
			useFakeGitHub(t, mux)
			dir := t.TempDir()

			saved, err := downloadURLTool(context.Background(), URLToolAria2c, dir, "windows", "amd64")
			mu.Lock()
			defer mu.Unlock()
			if userAgent == "" {
				t.Fatal("the GitHub API was called without a User-Agent")
			}
			if test.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantErr) {
					t.Fatalf("err = %v, want %q", err, test.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("download: %v", err)
			}
			got, _ := os.ReadFile(saved)
			if filepath.Base(saved) != "aria2c.exe" || !bytes.Equal(got, aria2c) {
				t.Fatalf("saved %s = %q", saved, got)
			}
		})
	}
}

func TestDownloadURLToolRefusesReleaseLinksOutsideGitHub(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/repos/aria2/aria2/releases/latest", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"assets":[{"name":"aria2-1.37.0-win-64bit-build1.zip","browser_download_url":"https://example.invalid/aria2.zip"}]}`))
	})
	useFakeGitHub(t, mux)
	if _, err := downloadURLTool(context.Background(), URLToolAria2c, t.TempDir(), "windows", "amd64"); err == nil || !strings.Contains(err.Error(), "outside GitHub") {
		t.Fatalf("err = %v, want the foreign link refused", err)
	}
}

func TestURLToolDownloadPlanExplainsToolsWithoutABuild(t *testing.T) {
	for _, test := range []struct{ name, goos, goarch, want string }{
		{URLToolAria2c, "linux", "amd64", "package manager"},
		{URLToolAria2c, "darwin", "arm64", "brew install aria2"},
		{URLToolFFmpeg, "darwin", "arm64", "brew install ffmpeg"},
		{URLToolYTDLP, "freebsd", "amd64", "pip"},
	} {
		if _, err := urlToolDownloadPlan(context.Background(), test.name, test.goos, test.goarch); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s on %s/%s: err = %v, want a hint with %q", test.name, test.goos, test.goarch, err, test.want)
		}
	}
}

func TestDownloadURLToolFailsWhenTheTransferStalls(t *testing.T) {
	before := urlToolDownloadIdle
	urlToolDownloadIdle = 200 * time.Millisecond
	t.Cleanup(func() { urlToolDownloadIdle = before })
	mux := http.NewServeMux()
	mux.HandleFunc("/yt-dlp/yt-dlp/releases/latest/download/yt-dlp_linux", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "1000")
		_, _ = w.Write([]byte("partial"))
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
		case <-time.After(10 * time.Second):
		}
	})
	mux.HandleFunc("/yt-dlp/yt-dlp/releases/latest/download/SHA2-256SUMS", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, "%s  yt-dlp_linux\n", strings.Repeat("a", 64))
	})
	useFakeGitHub(t, mux)
	dir := t.TempDir()

	start := time.Now()
	_, err := downloadURLTool(context.Background(), URLToolYTDLP, dir, "linux", "amd64")
	if err == nil || !strings.Contains(err.Error(), "no data arrived") {
		t.Fatalf("err = %v, want a stalled download", err)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("a stalled download took %s to fail", elapsed)
	}
	if names := folderEntries(t, dir); len(names) != 0 {
		t.Fatalf("a stalled download left %v behind", names)
	}
}

func TestFindURLToolUsesTheDownloadedCopyLast(t *testing.T) {
	folder, downloaded := t.TempDir(), t.TempDir()
	isolateURLToolLookup(t, t.TempDir(), nil, []string{folder})
	urlToolDownloadDirFunc = func() string { return downloaded }
	want := writeNamedFakeTool(t, downloaded, "aria2c", "echo 'aria2 version 1.37.0'\n")
	found, err := FindURLTool(context.Background(), URLToolAria2c)
	if err != nil || found.Path != want || found.Source != URLToolSourceDownloaded {
		t.Fatalf("downloaded tool = %+v, %v; want %s", found, err, want)
	}

	resetURLToolCache()
	installed := writeNamedFakeTool(t, folder, "aria2c", "echo 'aria2 version 1.36.0'\n")
	found, err = FindURLTool(context.Background(), URLToolAria2c)
	if err != nil || found.Path != installed || found.Source != URLToolSourceFolder {
		t.Fatalf("with an installed copy found %+v, %v; want %s", found, err, installed)
	}
}

func TestDownloadURLImportToolsFetchesOnlyMissingTools(t *testing.T) {
	onPath, downloaded := t.TempDir(), filepath.Join(t.TempDir(), "tools")
	isolateURLToolLookup(t, onPath, nil, nil)
	urlToolDownloadDirFunc = func() string { return downloaded }
	writeNamedFakeTool(t, onPath, "ffmpeg", "echo 'ffmpeg version 7.1'\n")
	plan, err := urlToolDownloadPlan(context.Background(), URLToolYTDLP, runtime.GOOS, runtime.GOARCH)
	if err != nil {
		t.Skipf("no yt-dlp build for this platform: %v", err)
	}
	script := []byte("#!/bin/sh\necho 2026.12.01\n")
	var mu sync.Mutex
	requests := []string{}
	useFakeGitHub(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests = append(requests, r.URL.Path)
		mu.Unlock()
		switch {
		case strings.HasSuffix(r.URL.Path, "/SHA2-256SUMS"):
			fmt.Fprintf(w, "%s  %s\n", sha256Hex(script), plan.name)
		case r.URL.Path == "/yt-dlp/yt-dlp/releases/latest/download/"+plan.name:
			_, _ = w.Write(script)
		default:
			http.NotFound(w, r)
		}
	}))

	statuses := DownloadURLImportTools(context.Background())
	if len(statuses) != 3 {
		t.Fatalf("statuses = %+v", statuses)
	}
	byName := map[string]URLToolStatus{}
	for _, status := range statuses {
		byName[status.Name] = status
	}
	ytdlp := byName[URLToolYTDLP]
	if !ytdlp.Available || ytdlp.Source != URLToolSourceDownloaded || ytdlp.Path != filepath.Join(downloaded, "yt-dlp") || ytdlp.Message != "" {
		t.Fatalf("yt-dlp after download = %+v", ytdlp)
	}
	if ffmpeg := byName[URLToolFFmpeg]; !ffmpeg.Available || ffmpeg.Source != URLToolSourcePath {
		t.Fatalf("installed FFmpeg = %+v, want the PATH copy kept", ffmpeg)
	}
	mu.Lock()
	defer mu.Unlock()
	for _, path := range requests {
		if strings.Contains(path, "FFmpeg") {
			t.Fatalf("an installed tool was downloaded: %v", requests)
		}
	}
	if aria2c := byName[URLToolAria2c]; aria2c.Available || !strings.Contains(aria2c.Message, "aria2") {
		t.Fatalf("aria2c = %+v, want an install hint", aria2c)
	}
}

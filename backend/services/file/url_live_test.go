//go:build livenet

package file

// Live checks against real Google Drive and X endpoints. They need network
// access and are not part of CI; run them with
//
//	go test -tags livenet -run TestLive -v -count=1 ./backend/services/file

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

const (
	// Public test folder from the gdown project (files, subfolders, Docs).
	liveDriveFolder = "15uNXeRBIhVvZJIhL4yTw4IsStMhUaaxl"
	liveDriveText   = "1cKSdgtWrPgvEsBGmjWALOH33taGyVXKb"            // spam.txt
	liveDriveDoc    = "1TFYNzuZJTgNGzGmjraZ58ZVOh9_YoKeBnU-opWgXQL4" // gdown.docx (a Google Doc)
	liveDriveImage  = "1F-xvZEnQHGYVhe_5mUfPyy9vsgP5YNTo"            // a public JPEG
)

func liveContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	t.Cleanup(cancel)
	return ctx
}

func TestLiveGoogleDriveFileLinks(t *testing.T) {
	ctx := liveContext(t)
	d := NewURLDownloader()
	for _, raw := range []string{
		"https://drive.google.com/file/d/" + liveDriveImage + "/view?usp=sharing",
		"https://drive.google.com/file/u/0/d/" + liveDriveImage + "/view?usp=drive_link",
		"https://drive.google.com/u/1/file/d/" + liveDriveImage + "/view",
		"https://drive.google.com/open?id=" + liveDriveImage,
		"https://drive.google.com/uc?id=" + liveDriveImage + "&export=download",
		"https://drive.usercontent.google.com/download?id=" + liveDriveImage + "&export=download",
	} {
		result := d.Resolve(ctx, raw)
		t.Logf("preflight %s -> state=%s provider=%q name=%q type=%q size=%d message=%q", raw, result.State, result.Provider, result.Name, result.ContentType, result.Size, result.Message)
		if result.State != URLImportPreflightValid && result.State != URLImportPreflightUnknownSize {
			t.Errorf("preflight %s = %s, want valid", raw, result.State)
		}
	}
	stage := t.TempDir()
	downloaded, err := d.Download(ctx, "https://drive.google.com/file/u/0/d/"+liveDriveImage+"/view?usp=sharing", stage, nil)
	if err != nil {
		t.Fatalf("download image: %v", err)
	}
	t.Logf("downloaded image %q, %d bytes", downloaded.Name, downloaded.Size)
	if downloaded.Size < 1000 {
		t.Fatalf("image is only %d bytes", downloaded.Size)
	}
	head := make([]byte, 3)
	file, err := os.Open(downloaded.Path)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = file.Read(head)
	_ = file.Close()
	if head[0] != 0xff || head[1] != 0xd8 {
		t.Fatalf("image does not start like a JPEG: % x", head)
	}
}

func TestLiveGoogleDriveFolder(t *testing.T) {
	ctx := liveContext(t)
	d := NewURLDownloader()
	result := d.Resolve(ctx, "https://drive.google.com/drive/folders/"+liveDriveFolder+"?usp=sharing")
	t.Logf("folder preflight: state=%s platform=%q name=%q message=%q", result.State, result.Platform, result.Name, result.Message)
	if result.State != URLImportPreflightArchive || result.Archive == nil {
		t.Fatalf("folder preflight = %+v, want an archive review", result)
	}
	listing := result.Archive
	t.Logf("identifier=%s entries=%d rejected=%d truncated=%v warnings=%q", listing.Identifier, len(listing.Entries), listing.Rejected, listing.Truncated, listing.Warnings)
	folders := map[string]int{}
	for index, entry := range listing.Entries {
		if index < 15 {
			t.Logf("  %s  %s  %q", entry.Path, entry.DisplayPath, entry.Format)
		}
		folders[filepath.Dir(entry.DisplayPath)]++
	}
	t.Logf("files per folder: %v", folders)
	if len(folders) < 2 {
		t.Errorf("only %d folders listed; subfolders were not walked", len(folders))
	}

	// The gdown test files are downloaded by many CI runners, so Drive may
	// refuse some of them with its quota page; one success is enough, and
	// every quota page is dumped to confirm it really is one.
	acquired := 0
	for _, entry := range listing.Entries {
		if entry.Format != "" || acquired >= 3 {
			continue
		}
		if entry.Path != liveDriveText && !strings.HasPrefix(entry.DisplayPath, "files_1/") && !strings.HasPrefix(entry.DisplayPath, "deep_folder/") && !strings.HasSuffix(entry.DisplayPath, ".pptx") {
			continue
		}
		file, err := d.AcquireDriveFolderFile(ctx, liveDriveFolder, entry.Path, t.TempDir(), nil)
		if err != nil {
			t.Logf("acquire %s: %v", entry.DisplayPath, err)
			liveDumpDrivePage(t, entry.Path)
			continue
		}
		body, _ := os.ReadFile(file.Path)
		preview := string(body)
		if len(preview) > 40 {
			preview = preview[:40]
		}
		t.Logf("acquired %q as %q, %d bytes: %q", entry.DisplayPath, file.Name, file.Size, strings.TrimSpace(preview))
		acquired++
	}
	if acquired == 0 {
		t.Error("no file of the folder could be downloaded")
	}

	doc, err := d.AcquireArchiveFile(ctx, URLImportDriveFolderPrefix+liveDriveFolder, liveDriveDoc, -1, "", t.TempDir(), nil)
	if err != nil {
		t.Fatalf("acquire Google Doc: %v", err)
	}
	t.Logf("acquired Google Doc as %q, %d bytes", doc.Name, doc.Size)
	if !strings.HasSuffix(doc.Name, ".docx") || doc.Size == 0 {
		t.Errorf("doc = %+v", doc)
	}
}

// liveDumpDrivePage logs the title and start of the page Drive returns for a
// file, to tell a real quota page from a misread one.
func liveDumpDrivePage(t *testing.T, id string) {
	t.Helper()
	response, err := http.Get("https://drive.usercontent.google.com/download?export=download&confirm=t&id=" + id)
	if err != nil {
		t.Logf("  raw fetch: %v", err)
		return
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(response.Body, 64<<10))
	text := string(body)
	title := ""
	if match := driveFolderTitlePattern.FindStringSubmatch(text); match != nil {
		title = match[1]
	}
	visible := strings.Join(strings.Fields(driveFolderTagPattern.ReplaceAllString(text, " ")), " ")
	if len(visible) > 400 {
		visible = visible[:400]
	}
	t.Logf("  raw page: HTTP %d %s, title %q, text %q", response.StatusCode, response.Header.Get("Content-Type"), title, visible)
}

func TestLiveXPhotoPost(t *testing.T) {
	ctx := liveContext(t)
	const post = "https://x.com/TheEllenShow/status/440322224407314432"
	for _, backups := range []bool{true, false} {
		SetURLImportXBackups(backups)
		d := NewURLDownloader()
		page, err := d.ResolvePlatform(ctx, post)
		kinds := []string{}
		for _, media := range page.Media {
			kinds = append(kinds, media.Kind)
		}
		t.Logf("backups=%v resolver=%q media=%v err=%v", backups, page.Resolver, kinds, err)
		if backups && (err != nil || len(page.Media) == 0) {
			t.Errorf("with backups on the photo post did not resolve: %v", err)
		}
	}
	SetURLImportXBackups(true)
}

// TestLiveInstalledTools expects yt-dlp and aria2c installed by the workflow
// where the PATH this test runs with cannot see them; LIVE_EXPECT_YTDLP names
// the yt-dlp copy that must be picked.
func TestLiveInstalledTools(t *testing.T) {
	minimal := "/nonexistent"
	if runtime.GOOS == "windows" {
		minimal = filepath.Join(os.Getenv("SystemRoot"), "System32")
	}
	t.Setenv("PATH", minimal)
	for _, envName := range urlToolEnv {
		t.Setenv(envName, "")
	}
	resetURLToolCache()
	t.Cleanup(resetURLToolCache)
	start := time.Now()
	for _, status := range URLImportToolStatuses(liveContext(t)) {
		t.Logf("%s available=%v version=%q source=%q path=%q", status.Name, status.Available, status.Version, status.Source, status.Path)
	}
	t.Logf("status check took %s", time.Since(start).Round(time.Millisecond))
	for _, name := range []string{URLToolYTDLP, URLToolAria2c} {
		if _, err := FindURLTool(liveContext(t), name); err != nil {
			t.Errorf("%s installed but not found: %v", name, err)
		}
	}
	if want := os.Getenv("LIVE_EXPECT_YTDLP"); want != "" {
		tool, err := FindURLTool(liveContext(t), URLToolYTDLP)
		if err == nil && !strings.EqualFold(filepath.Clean(tool.Path), filepath.Clean(want)) {
			t.Errorf("yt-dlp = %s, want %s", tool.Path, want)
		}
	}
}

// TestLiveDownloadURLImportTools downloads every helper this system has an
// official build for into an empty tools folder and runs each one.
func TestLiveDownloadURLImportTools(t *testing.T) {
	before := urlToolVersionTimeout
	urlToolVersionTimeout = 2 * time.Minute
	t.Cleanup(func() { urlToolVersionTimeout = before })
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	dir := filepath.Join(t.TempDir(), "tools")
	for _, name := range []string{URLToolYTDLP, URLToolAria2c, URLToolFFmpeg} {
		if _, err := urlToolDownloadPlan(ctx, name, runtime.GOOS, runtime.GOARCH); err != nil {
			t.Logf("%s: no download for this system: %v", name, err)
			continue
		}
		start := time.Now()
		saved, err := downloadURLTool(ctx, name, dir, runtime.GOOS, runtime.GOARCH)
		if err != nil {
			t.Errorf("download %s: %v", name, err)
			continue
		}
		info, err := os.Stat(saved)
		if err != nil {
			t.Errorf("%s was not saved: %v", name, err)
			continue
		}
		version, err := urlToolVersion(ctx, name, saved)
		t.Logf("%s: %s, %d MB in %s, version %q", name, saved, info.Size()>>20, time.Since(start).Round(time.Second), version)
		if err != nil || version == "" {
			t.Errorf("downloaded %s does not run: %v", name, err)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") {
			t.Errorf("temporary file %s was left in the tools folder", entry.Name())
		}
	}
}

package file

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func driveTestEntry(id, href, title string) string {
	return `<div class="flip-entry" id="entry-` + id + `" tabindex="0" role="link"><div class="flip-entry-info"><a href="` + href + `" target="_blank"><div class="flip-entry-visual"><div class="flip-entry-visual-card"></div></div><div class="flip-entry-title">` + title + `</div></a></div><div class="flip-entry-last-modified"><div>6/25/22</div></div></div>`
}

func driveTestPage(title string, entries ...string) string {
	return `<!DOCTYPE html><html><head><title>` + title + `</title></head><body class="flip-embedded"><div id="flip-contents" class="flip-contents flip-list-view"><div class="flip-list-header"></div><div class="flip-entries">` + strings.Join(entries, "") + `</div></div></body></html>`
}

// driveTestServer serves embeddedfolderview pages by folder ID; unknown
// IDs answer 404 like a folder that is not shared.
func driveTestServer(t *testing.T, pages map[string]string) (*URLDownloader, *httptest.Server) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/embeddedfolderview" {
			http.NotFound(w, r)
			return
		}
		page, ok := pages[r.URL.Query().Get("id")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, page)
	}))
	t.Cleanup(server.Close)
	d := testURLDownloader()
	d.dialOverride = localURLDialer(t, server.Listener)
	d.driveFolderBaseURL = testServerURL(t, server, "drive.test")
	return d, server
}

func sampleDriveFolderPages(root, sub string) map[string]string {
	return map[string]string{
		root: driveTestPage("Shared &amp; Stuff",
			driveTestEntry(sub, "https://drive.google.com/drive/folders/"+sub, "Photos"),
			driveTestEntry("PrivFolder0001", "https://drive.google.com/drive/folders/PrivFolder0001", "Private"),
			driveTestEntry("FileAAAA0001", "https://drive.google.com/file/d/FileAAAA0001/view?usp=drive_web", "notes.txt"),
			driveTestEntry("FileAAAA0002", "https://drive.google.com/file/d/FileAAAA0002/view?usp=drive_web", "notes.txt"),
			driveTestEntry("DocAAAAA0001", "https://docs.google.com/document/d/DocAAAAA0001/edit?usp=drive_web", "Plan"),
			driveTestEntry("FormAAAA0001", "https://docs.google.com/forms/d/FormAAAA0001/viewform", "Survey"),
		),
		sub: driveTestPage("Photos",
			driveTestEntry("FileBBBB0001", "https://drive.google.com/file/d/FileBBBB0001/view?usp=drive_web", "beach.jpg"),
			// A link back to the parent must not loop.
			driveTestEntry(root, "https://drive.google.com/drive/folders/"+root, "Back to parent"),
		),
	}
}

func TestParseDriveFolderPageReadsFilesFoldersAndDocs(t *testing.T) {
	pages := sampleDriveFolderPages("RootFolder0001", "SubFolder0001")
	page, ok := parseDriveFolderPage([]byte(pages["RootFolder0001"]))
	if !ok {
		t.Fatal("folder page not recognised")
	}
	if page.title != "Shared & Stuff" || page.skipped != 1 || len(page.items) != 5 {
		t.Fatalf("page = %+v, want title, 5 items and 1 skipped form", page)
	}
	if !page.items[0].folder || page.items[0].id != "SubFolder0001" || page.items[0].name != "Photos" {
		t.Fatalf("first item = %+v, want the Photos folder", page.items[0])
	}
	if doc := page.items[4]; doc.folder || doc.export != ".docx" || doc.id != "DocAAAAA0001" {
		t.Fatalf("doc item = %+v, want a .docx export", doc)
	}
	if _, ok := parseDriveFolderPage([]byte(`<html><title>Sign in - Google Accounts</title></html>`)); ok {
		t.Fatal("a sign-in page was read as a folder")
	}
}

func TestResolveDriveFolderLinkListsTheTree(t *testing.T) {
	d, _ := driveTestServer(t, sampleDriveFolderPages("RootFolder0001", "SubFolder0001"))
	result := d.Resolve(context.Background(), "https://drive.google.com/drive/folders/RootFolder0001?usp=sharing")
	if result.State != URLImportPreflightArchive || result.Archive == nil {
		t.Fatalf("preflight = %+v, want an archive review", result)
	}
	if result.Platform != "gdrive" || result.Provider != CloudShareGoogleDrive || result.Name != "Shared & Stuff" {
		t.Fatalf("preflight = %+v, want a Google Drive folder named Shared & Stuff", result)
	}
	listing := result.Archive
	if listing.Identifier != "gdrive:RootFolder0001" || listing.Kind != URLImportArchiveKindItem || listing.ManifestVersion == "" {
		t.Fatalf("listing = %+v", listing)
	}
	want := map[string]string{
		"FileAAAA0001": "notes.txt",
		"FileAAAA0002": "notes (2).txt",
		"DocAAAAA0001": "Plan.docx",
		"FileBBBB0001": "Photos/beach.jpg",
	}
	if len(listing.Entries) != len(want) {
		t.Fatalf("entries = %+v, want %d", listing.Entries, len(want))
	}
	for _, entry := range listing.Entries {
		if want[entry.Path] != entry.DisplayPath || entry.Size != -1 || entry.Group != URLImportArchiveGroupOriginal {
			t.Errorf("entry %+v, want display path %q", entry, want[entry.Path])
		}
	}
	// The form and the unshared subfolder are counted, not listed.
	if listing.Rejected != 2 {
		t.Fatalf("rejected = %d, want 2", listing.Rejected)
	}
}

func TestResolveDriveFolderReportsPrivateFolders(t *testing.T) {
	d, _ := driveTestServer(t, map[string]string{
		"SignInFolder01": `<html><head><title>Sign in - Google Accounts</title></head><body></body></html>`,
	})
	for _, raw := range []string{
		"https://drive.google.com/drive/folders/SignInFolder01",
		"https://drive.google.com/drive/u/0/folders/MissingFolder1",
	} {
		result := d.Resolve(context.Background(), raw)
		if result.State != URLImportPreflightUnavailable || !strings.Contains(result.Message, "Anyone with the link") {
			t.Errorf("Resolve(%q) = %+v, want unavailable with the sharing hint", raw, result)
		}
	}
}

func TestResolveDriveFolderWithoutFilesIsUnavailable(t *testing.T) {
	d, _ := driveTestServer(t, map[string]string{"EmptyFolder001": driveTestPage("Empty")})
	result := d.Resolve(context.Background(), "https://drive.google.com/drive/folders/EmptyFolder001")
	if result.State != URLImportPreflightUnavailable || !strings.Contains(result.Message, "no files") {
		t.Fatalf("preflight = %+v, want unavailable for an empty folder", result)
	}
}

func TestAcquireDriveFolderFileRefusesFilesOutsideTheFolder(t *testing.T) {
	d, _ := driveTestServer(t, sampleDriveFolderPages("RootFolder0002", "SubFolder0002"))
	_, err := d.AcquireDriveFolderFile(context.Background(), "RootFolder0002", "NotInFolder001", t.TempDir(), nil)
	if !errors.Is(err, ErrURLArchiveChanged) || !strings.Contains(err.Error(), "Google Drive folder") {
		t.Fatalf("error = %v, want a changed-folder error", err)
	}
	_, err = d.AcquireArchiveFile(context.Background(), "gdrive:RootFolder0002", "NotInFolder001", -1, "", t.TempDir(), nil)
	if !errors.Is(err, ErrURLArchiveChanged) {
		t.Fatalf("AcquireArchiveFile error = %v, want the Drive folder path", err)
	}
	if _, err := d.AcquireArchiveFile(context.Background(), "gdrive:../../x", "FileAAAA0001", -1, "", t.TempDir(), nil); !errors.Is(err, ErrURLDownloadInvalid) {
		t.Fatalf("bad folder identifier error = %v, want invalid", err)
	}
}

func TestDriveFolderIdentifierAndSourceURL(t *testing.T) {
	if id, ok := driveFolderIdentifier("gdrive:RootFolder0001"); !ok || id != "RootFolder0001" {
		t.Fatalf("driveFolderIdentifier = %q, %v", id, ok)
	}
	for _, bad := range []string{"RootFolder0001", "gdrive:", "gdrive:short", "gdrive:a/b/c/d/e/f"} {
		if _, ok := driveFolderIdentifier(bad); ok {
			t.Errorf("driveFolderIdentifier(%q) accepted", bad)
		}
	}
	if got := URLImportArchiveSourceURL("gdrive:RootFolder0001", "FileAAAA0001"); got != "https://drive.google.com/file/d/FileAAAA0001/view" {
		t.Fatalf("Drive source URL = %q", got)
	}
	if got := URLImportArchiveSourceURL("some-item", "a/b.txt"); got != "https://archive.org/download/some-item/a/b.txt" {
		t.Fatalf("archive source URL = %q", got)
	}
}

func TestXBackupsSettingSkipsFixTweetAndVxTwitter(t *testing.T) {
	resetURLToolCache()
	t.Cleanup(resetURLToolCache)
	t.Setenv("TDRIVE_YTDLP_PATH", "/definitely/missing/yt-dlp")
	SetURLImportXBackups(false)
	t.Cleanup(func() { SetURLImportXBackups(true) })
	if URLImportXBackupsEnabled() {
		t.Fatal("backups still enabled")
	}
	var syndication, backups atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/tweet-result") {
			syndication.Add(1)
		} else {
			backups.Add(1)
		}
		http.Error(w, "forbidden", http.StatusForbidden)
	}))
	defer server.Close()
	d := testURLDownloader()
	d.dialOverride = localURLDialer(t, server.Listener)
	d.syndicationEndpoint = testServerURL(t, server, "syndication.test") + "/tweet-result"
	d.fixTweetEndpoint = testServerURL(t, server, "fixtweet.test") + "/status/"
	d.vxTwitterEndpoint = testServerURL(t, server, "vxtwitter.test") + "/i/status/"
	_, _ = d.ResolvePlatform(context.Background(), "https://x.com/TheEllenShow/status/440322224407314432")
	if syndication.Load() != 1 || backups.Load() != 0 {
		t.Fatalf("syndication calls = %d, backup calls = %d; want 1 and 0", syndication.Load(), backups.Load())
	}

	SetURLImportXBackups(true)
	_, _ = d.ResolvePlatform(context.Background(), "https://x.com/TheEllenShow/status/440322224407314432")
	if backups.Load() != 2 {
		t.Fatalf("backup calls with the setting on = %d, want 2", backups.Load())
	}
}

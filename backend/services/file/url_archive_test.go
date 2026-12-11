package file

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func resetArchiveManifestCache() {
	archiveManifestCache.Lock()
	archiveManifestCache.entries = map[string]archiveCachedManifest{}
	archiveManifestCache.Unlock()
}

func TestArchiveURLKindRecognizesItemsAndRejectsTraversal(t *testing.T) {
	cases := []struct {
		raw        string
		identifier string
		subpath    string
		class      archiveURLClass
	}{
		{"https://archive.org/details/nasa_apollo", "nasa_apollo", "", archiveURLItem},
		{"https://www.archive.org/details/nasa_apollo?tab=about", "nasa_apollo", "", archiveURLItem},
		{"https://archive.org/download/nasa_apollo/", "nasa_apollo", "", archiveURLItem},
		{"https://archive.org/download/nasa_apollo/Docs/book.pdf", "nasa_apollo", "Docs/book.pdf", archiveURLItem},
		{"https://archive.org/download/nasa_apollo/Docs%20Old/a%20b.pdf", "nasa_apollo", "Docs Old/a b.pdf", archiveURLItem},
		{"https://archive.org/download/nasa_apollo/Docs/../../etc", "nasa_apollo", "", archiveURLInvalid},
		{"https://archive.org/download/nasa_apollo/a%2F..%2Fb", "nasa_apollo", "", archiveURLInvalid},
		{"https://archive.org/download/nasa_apollo/%2e%2e/x", "nasa_apollo", "", archiveURLInvalid},
		// Direct file hosts keep the ordinary single-file flow.
		{"https://ia800300.us.archive.org/1/items/nasa_apollo/a.mp4", "", "", archiveURLNone},
		{"https://archive.org/details/@someone", "", "", archiveURLNone},
		{"https://archive.org/search?query=nasa", "", "", archiveURLNone},
		{"https://example.com/details/nasa", "", "", archiveURLNone},
	}
	for _, tc := range cases {
		u, err := url.Parse(tc.raw)
		if err != nil {
			t.Fatal(err)
		}
		identifier, subpath, class := archiveURLKind(u)
		if class != tc.class || (class == archiveURLItem && (identifier != tc.identifier || subpath != tc.subpath)) {
			t.Errorf("%s: got (%q, %q, %v), want (%q, %q, %v)", tc.raw, identifier, subpath, class, tc.identifier, tc.subpath, tc.class)
		}
	}
}

func TestNormalizeArchivePathRejectsUnsafePaths(t *testing.T) {
	for _, bad := range []string{"", "/etc/passwd", "a/../b", "./a", "a//b", "a\\b", "a/\x00b", "..", strings.Repeat("a/", 40) + "x"} {
		if _, err := normalizeArchivePath(bad); err == nil {
			t.Errorf("normalizeArchivePath(%q) accepted an unsafe path", bad)
		}
	}
	if got, err := normalizeArchivePath("Docs/notes/chapter 1.pdf"); err != nil || got != "Docs/notes/chapter 1.pdf" {
		t.Fatalf("valid path = %q, %v", got, err)
	}
}

func TestBuildArchiveListingClassifiesAndResolvesCollisions(t *testing.T) {
	manifest := &archiveManifest{identifier: "item1", title: "Item One", files: []archiveManifestFile{
		{name: "Docs/book.pdf", size: 10, md5: strings.Repeat("a", 32), source: "original", format: "Text PDF"},
		{name: "docs/Book.pdf", size: 11, source: "original"},
		{name: "Docs/book_djvu.txt", size: 3, source: "derivative", format: "DjVuTXT"},
		{name: "item1_meta.xml", size: 1, source: "metadata", format: "Metadata"},
		{name: "item1_archive.torrent", size: 1, source: "metadata", format: "Archive BitTorrent"},
		{name: "__ia_thumb.jpg", size: 1, source: "original", format: "Item Tile"},
		{name: "notes.xml", size: 5, source: "original", format: "XML"},
		{name: "mystery.bin", size: -1},
		{name: "../escape.txt", size: 1, source: "original"},
		{name: "private.mp4", size: 1, source: "original", restricted: true},
		{name: "Media", size: 2, source: "original"},
		{name: "Media/lecture.mp4", size: 100, source: "original"},
	}}
	listing := buildArchiveListing(manifest)
	byPath := map[string]URLImportArchiveEntry{}
	for _, entry := range listing.Entries {
		byPath[entry.Path] = entry
	}
	if listing.Rejected != 2 {
		t.Fatalf("rejected = %d, want 2 (traversal + restricted); warnings %v", listing.Rejected, listing.Warnings)
	}
	if _, ok := byPath["../escape.txt"]; ok {
		t.Fatal("traversal entry was listed")
	}
	// "Docs" and "docs" merge into one folder; the second book gets a suffix.
	if got := byPath["Docs/book.pdf"].DisplayPath; got != "Docs/book.pdf" {
		t.Fatalf("first book display = %q", got)
	}
	if got := byPath["docs/Book.pdf"].DisplayPath; got != "Docs/Book (2).pdf" {
		t.Fatalf("colliding book display = %q, want Docs/Book (2).pdf", got)
	}
	// A file may not take a folder's name.
	if got := byPath["Media"].DisplayPath; got != "Media (2)" {
		t.Fatalf("file named like a folder = %q, want Media (2)", got)
	}
	groups := map[string]string{
		"Docs/book.pdf": URLImportArchiveGroupOriginal, "Docs/book_djvu.txt": URLImportArchiveGroupDerivative,
		"item1_meta.xml": URLImportArchiveGroupMetadata, "item1_archive.torrent": URLImportArchiveGroupMetadata,
		"__ia_thumb.jpg": URLImportArchiveGroupMetadata, "notes.xml": URLImportArchiveGroupOriginal,
		"mystery.bin": URLImportArchiveGroupUnclassified,
	}
	for name, want := range groups {
		if got := byPath[name].Group; got != want {
			t.Errorf("%s group = %q, want %q", name, got, want)
		}
	}
	if byPath["mystery.bin"].Size != -1 || len(byPath["mystery.bin"].Warnings) == 0 {
		t.Fatalf("unknown-size entry = %+v, want size -1 with warnings", byPath["mystery.bin"])
	}
	if byPath["Docs/book.pdf"].MD5 == "" || byPath["docs/Book.pdf"].MD5 != "" {
		t.Fatal("MD5 must be kept only when it is a valid hex digest")
	}
	if again := buildArchiveListing(manifest); again.ManifestVersion != listing.ManifestVersion || listing.ManifestVersion == "" {
		t.Fatal("manifest fingerprint is not deterministic")
	}
	if archiveKnownTotal(listing.Entries) != -1 {
		t.Fatal("a listing with an unknown size must not report an exact total")
	}
}

func TestParseArchiveMetadataToleratesOddFieldTypes(t *testing.T) {
	body := `{"metadata":{"title":["First","Second"],"mediatype":"texts"},"files":[
		{"name":"a.pdf","size":12,"md5":"0123456789abcdef0123456789abcdef","source":"original"},
		{"name":"b.pdf","size":"bogus","format":{"x":1}},
		{"size":"5"},
		{"name":"c.pdf","private":"true"}]}`
	manifest, err := parseArchiveMetadata("item", []byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if manifest.title != "First" || len(manifest.files) != 3 {
		t.Fatalf("manifest = %+v", manifest)
	}
	if manifest.files[0].size != 12 || manifest.files[1].size != -1 || !manifest.files[2].restricted {
		t.Fatalf("files = %+v", manifest.files)
	}
	if _, err := parseArchiveMetadata("missing", []byte(`{}`)); !errors.Is(err, ErrURLMediaUnavailable) {
		t.Fatalf("empty metadata error = %v, want unavailable", err)
	}
	if _, err := parseArchiveMetadata("dark", []byte(`{"is_dark":true}`)); !errors.Is(err, ErrURLMediaUnavailable) {
		t.Fatalf("dark item error = %v, want unavailable", err)
	}
	if _, err := parseArchiveMetadata("bad", []byte(`not json`)); err == nil {
		t.Fatal("malformed metadata was accepted")
	}
}

type archiveTestServer struct {
	server   *httptest.Server
	metadata atomic.Value // map[string]string
	files    map[string][]byte
	searches atomic.Int32
}

func newArchiveTestServer(t *testing.T, metadata map[string]string, files map[string][]byte) (*archiveTestServer, *URLDownloader) {
	t.Helper()
	resetArchiveManifestCache()
	t.Cleanup(resetArchiveManifestCache)
	fixture := &archiveTestServer{files: files}
	fixture.metadata.Store(metadata)
	fixture.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/metadata/"):
			body, ok := fixture.metadata.Load().(map[string]string)[strings.TrimPrefix(r.URL.Path, "/metadata/")]
			if !ok {
				_, _ = io.WriteString(w, `{}`)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, body)
		case r.URL.Path == "/advancedsearch.php":
			fixture.searches.Add(1)
			page := r.URL.Query().Get("page")
			if r.URL.Query().Get("q") != `collection:"coll"` {
				http.Error(w, "bad query", http.StatusBadRequest)
				return
			}
			docs := []string{}
			start := 0
			if page == "2" {
				start = 100
			}
			for index := start; index < start+100 && index < 230; index++ {
				docs = append(docs, fmt.Sprintf(`{"identifier":"member%03d","title":"Member %d","item_size":%d,"mediatype":"movies"}`, index, index, index))
			}
			docs = append(docs, `{"identifier":"../evil","title":"x"}`)
			fmt.Fprintf(w, `{"response":{"numFound":230,"start":%d,"docs":[%s]}}`, start, strings.Join(docs, ","))
		case strings.HasPrefix(r.URL.Path, "/download/"):
			data, ok := fixture.files[strings.TrimPrefix(r.URL.Path, "/download/")]
			if !ok {
				http.NotFound(w, r)
				return
			}
			if strings.HasSuffix(r.URL.Path, ".html") {
				w.Header().Set("Content-Type", "text/html")
			} else {
				w.Header().Set("Content-Type", "application/octet-stream")
			}
			w.Header().Set("Content-Length", fmt.Sprint(len(data)))
			_, _ = w.Write(data)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(fixture.server.Close)
	d := testURLDownloader()
	d.DisableAria2c = true
	d.dialOverride = localURLDialer(t, fixture.server.Listener)
	d.archiveBaseURL = testServerURL(t, fixture.server, "archive.test")
	return fixture, d
}

func md5Hex(data []byte) string {
	sum := md5.Sum(data)
	return hex.EncodeToString(sum[:])
}

func TestResolveArchiveItemPreflightListsManifestAndPreselection(t *testing.T) {
	book := []byte("%PDF book")
	_, d := newArchiveTestServer(t, map[string]string{
		"item1": fmt.Sprintf(`{"metadata":{"title":"Lectures","mediatype":"texts"},"files":[
			{"name":"Docs/book.pdf","size":"%d","md5":"%s","source":"original","format":"Text PDF"},
			{"name":"Docs/notes/ch1.pdf","size":"4","source":"original"},
			{"name":"item1_meta.xml","size":"1","source":"metadata","format":"Metadata"}]}`, len(book), md5Hex(book)),
	}, nil)
	result := d.Resolve(context.Background(), "https://archive.org/download/item1/Docs/notes")
	if result.State != URLImportPreflightArchive || result.Archive == nil {
		t.Fatalf("preflight = %+v, want archive", result)
	}
	archive := result.Archive
	if archive.Kind != URLImportArchiveKindItem || archive.Title != "Lectures" || len(archive.Entries) != 3 || archive.Preselect != "Docs/notes" {
		t.Fatalf("archive = %+v", archive)
	}
	if result.Size != int64(len(book))+5 || result.Name != "Lectures" {
		t.Fatalf("result size/name = %d %q", result.Size, result.Name)
	}

	missing := d.Resolve(context.Background(), "https://archive.org/details/nope")
	if missing.State != URLImportPreflightUnavailable || missing.Message == "" {
		t.Fatalf("missing item preflight = %+v, want unavailable with a reason", missing)
	}
	invalid := d.Resolve(context.Background(), "https://archive.org/download/item1/a/../../b")
	if invalid.State != URLImportPreflightInvalid {
		t.Fatalf("traversal preflight = %+v, want invalid", invalid)
	}
}

func TestResolveArchiveCollectionPaginatesWithinBounds(t *testing.T) {
	fixture, d := newArchiveTestServer(t, map[string]string{
		"coll": `{"metadata":{"title":"Big collection","mediatype":"collection"},"files":[]}`,
	}, nil)
	result := d.Resolve(context.Background(), "https://archive.org/details/coll")
	if result.State != URLImportPreflightArchive || result.Archive == nil {
		t.Fatalf("preflight = %+v", result)
	}
	archive := result.Archive
	if archive.Kind != URLImportArchiveKindCollection || len(archive.Members) != URLImportArchiveMaxMembers || archive.TotalMembers != 230 || !archive.Truncated {
		t.Fatalf("collection = kind %q members %d total %d truncated %v", archive.Kind, len(archive.Members), archive.TotalMembers, archive.Truncated)
	}
	for _, member := range archive.Members {
		if !validArchiveIdentifier(member.Identifier) {
			t.Fatalf("invalid member identifier %q was listed", member.Identifier)
		}
	}
	if fixture.searches.Load() != 2 {
		t.Fatalf("search pages = %d, want 2", fixture.searches.Load())
	}
	if _, err := d.ResolveArchiveItem(context.Background(), "coll"); !errors.Is(err, ErrURLMediaUnavailable) {
		t.Fatalf("nested collection error = %v, want unavailable", err)
	}
}

func TestAcquireArchiveFileVerifiesManifestAndChecksum(t *testing.T) {
	book := []byte("%PDF the real book")
	page := []byte("<!doctype html><html>an item's own page</html>")
	fixture, d := newArchiveTestServer(t, map[string]string{
		"item1": fmt.Sprintf(`{"metadata":{"title":"T"},"files":[
			{"name":"Docs/book.pdf","size":"%d","md5":"%s","source":"original"},
			{"name":"site/index.html","size":"%d","source":"original"},
			{"name":"bad.bin","size":"3","md5":"%s","source":"original"}]}`, len(book), md5Hex(book), len(page), strings.Repeat("0", 32)),
	}, map[string][]byte{
		"item1/Docs/book.pdf":    book,
		"item1/site/index.html":  page,
		"item1/bad.bin":          []byte("abc"),
	})
	staging := t.TempDir()

	result, err := d.AcquireArchiveFile(context.Background(), "item1", "Docs/book.pdf", int64(len(book)), md5Hex(book), staging, nil)
	if err != nil {
		t.Fatalf("acquire: %v", err)
	}
	if result.Name != "book.pdf" || result.Size != int64(len(book)) {
		t.Fatalf("result = %+v", result)
	}
	if data, _ := os.ReadFile(result.Path); string(data) != string(book) {
		t.Fatal("staged bytes differ")
	}

	// An item's own HTML file is a file, not a landing page.
	if _, err := d.AcquireArchiveFile(context.Background(), "item1", "site/index.html", int64(len(page)), "", staging, nil); err != nil {
		t.Fatalf("html entry: %v", err)
	}

	_, err = d.AcquireArchiveFile(context.Background(), "item1", "bad.bin", 3, "", staging, nil)
	if !errors.Is(err, ErrURLArchiveChecksum) {
		t.Fatalf("checksum mismatch error = %v", err)
	}
	if _, err := d.AcquireArchiveFile(context.Background(), "item1", "Docs/book.pdf", int64(len(book))+1, "", staging, nil); !errors.Is(err, ErrURLArchiveChanged) {
		t.Fatalf("reviewed size mismatch error = %v, want changed", err)
	}
	if _, err := d.AcquireArchiveFile(context.Background(), "item1", "../x", 1, "", staging, nil); !errors.Is(err, ErrURLDownloadInvalid) {
		t.Fatalf("traversal acquire error = %v, want invalid", err)
	}

	// The item changes after review: the entry disappears.
	fixture.metadata.Store(map[string]string{"item1": `{"metadata":{"title":"T"},"files":[{"name":"other.pdf","size":"1"}]}`})
	resetArchiveManifestCache()
	if _, err := d.AcquireArchiveFile(context.Background(), "item1", "Docs/book.pdf", int64(len(book)), "", staging, nil); !errors.Is(err, ErrURLArchiveChanged) {
		t.Fatalf("missing entry error = %v, want changed", err)
	}

	// Only the two successful acquisitions remain staged.
	stages, _ := filepath.Glob(filepath.Join(staging, "tdrive-url-import-*"))
	if len(stages) != 2 {
		t.Fatalf("staging dirs = %v, want 2 (failed checksum must be removed)", stages)
	}
}

func TestArchiveDownloadURLEscapesSegments(t *testing.T) {
	got := archiveDownloadURL("https://archive.org/", "item1", "Docs Old/a#b?.pdf")
	if got != "https://archive.org/download/item1/Docs%20Old/a%23b%3F.pdf" {
		t.Fatalf("download URL = %q", got)
	}
}

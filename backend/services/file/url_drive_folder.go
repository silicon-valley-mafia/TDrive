package file

// Google Drive folder import.
//
// A public folder link ("Anyone with the link") resolves into the same
// reviewable listing the Internet Archive picker uses, so the user ticks the
// files they want and TDrive recreates the folder tree. Drive's public
// embedded folder view is read for each folder (no Google account or API
// key); subfolders are walked breadth first within fixed limits. Each chosen
// file is later downloaded through the ordinary Google Drive file path, with
// the same network policy and virus-scan confirmation as a pasted file link.
//
// Listings are tagged with the identifier prefix "gdrive:" so the shared
// archive import calls can tell them from Internet Archive identifiers,
// which never contain a colon.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"sync"
	"time"

	"golang.org/x/text/unicode/norm"
)

const (
	// URLImportDriveFolderPrefix marks a Google Drive folder listing.
	URLImportDriveFolderPrefix = "gdrive:"

	driveFolderDefaultBaseURL = "https://drive.google.com"
	// driveFolderMaxEntries matches the largest import batch (1000 files).
	driveFolderMaxEntries = 1000
	// driveFolderMaxFolders bounds the folder pages read for one link.
	driveFolderMaxFolders  = 60
	driveFolderMaxDepth    = 10
	driveFolderPageBytes   = 8 << 20
	driveFolderTimeout     = 30 * time.Second
	driveFolderCacheTTL    = 2 * time.Minute
	driveFolderCacheMax    = 8
	driveFolderUserAgent   = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	driveFolderUnavailable = "This Google Drive folder does not exist or is not shared with \"Anyone with the link\"."
)

var (
	driveFolderEntryPattern = regexp.MustCompile(`(?is)<div[^>]*\bclass\s*=\s*"flip-entry"[^>]*\bid\s*=\s*"entry-([A-Za-z0-9_-]{10,200})"(.*?)<div[^>]*\bclass\s*=\s*"flip-entry-title"[^>]*>(.*?)</div>`)
	driveFolderHrefPattern  = regexp.MustCompile(`(?is)<a\b[^>]*\bhref\s*=\s*"([^"]+)"`)
	driveFolderTitlePattern = regexp.MustCompile(`(?is)<title>(.*?)</title>`)
	driveFolderTagPattern   = regexp.MustCompile(`(?s)<[^>]*>`)
	driveFolderExports      = map[string]string{"document": ".docx", "spreadsheets": ".xlsx", "presentation": ".pptx", "drawings": ".pdf"}
)

// driveFolderIdentifier returns the folder ID of a "gdrive:<id>" identifier.
func driveFolderIdentifier(identifier string) (string, bool) {
	if !strings.HasPrefix(identifier, URLImportDriveFolderPrefix) {
		return "", false
	}
	id := strings.TrimPrefix(identifier, URLImportDriveFolderPrefix)
	if !cloudShareDriveID.MatchString(id) {
		return "", false
	}
	return id, true
}

// URLImportArchiveSourceURL is the page a reviewed archive or Drive folder
// file came from, for Activity and history labels.
func URLImportArchiveSourceURL(identifier, entryPath string) string {
	if _, ok := driveFolderIdentifier(identifier); ok {
		return "https://drive.google.com/file/d/" + url.PathEscape(entryPath) + "/view"
	}
	return "https://archive.org/download/" + identifier + "/" + entryPath
}

func (d *URLDownloader) driveFolderBase() string {
	if d.driveFolderBaseURL != "" {
		return strings.TrimSuffix(d.driveFolderBaseURL, "/")
	}
	return driveFolderDefaultBaseURL
}

// driveFolderItem is one parsed row of a folder page.
type driveFolderItem struct {
	id     string
	name   string
	folder bool
	// href is Drive's own link for the item; files are downloaded from it.
	href string
	// export is the extension a Google Docs file is exported as.
	export string
}

type driveFolderPage struct {
	title string
	items []driveFolderItem
	// skipped counts rows TDrive cannot download (forms, sites, maps).
	skipped int
}

func driveFolderText(raw string) string {
	return boundedArchiveText(html.UnescapeString(driveFolderTagPattern.ReplaceAllString(raw, "")))
}

// parseDriveFolderPage reads Drive's embedded folder view. ok is false when
// the page is not a folder listing (a sign-in or error page).
func parseDriveFolderPage(body []byte) (page driveFolderPage, ok bool) {
	text := string(body)
	if !strings.Contains(text, "flip-entries") {
		return page, false
	}
	if match := driveFolderTitlePattern.FindStringSubmatch(text); match != nil {
		page.title = strings.TrimSuffix(driveFolderText(match[1]), " - Google Drive")
	}
	seen := map[string]bool{}
	for _, match := range driveFolderEntryPattern.FindAllStringSubmatch(text, -1) {
		id, inner, name := match[1], match[2], driveFolderText(match[3])
		if seen[id] || name == "" {
			continue
		}
		seen[id] = true
		href := driveFolderHrefPattern.FindStringSubmatch(inner)
		if href == nil {
			page.skipped++
			continue
		}
		target, err := url.Parse(strings.TrimSpace(html.UnescapeString(href[1])))
		if err != nil || target.Scheme != "https" || target.User != nil {
			page.skipped++
			continue
		}
		item := driveFolderItem{id: id, name: name, href: target.String()}
		if folderID := googleDriveFolderID(target); folderID != "" {
			item.folder = true
			item.id = folderID
			page.items = append(page.items, item)
			continue
		}
		_, provider, recognised := cloudShareDirectURL(target)
		switch {
		case recognised && provider == CloudShareGoogleDrive:
		case recognised && provider == CloudShareGoogleDocs:
			item.export = driveFolderExports[cloudShareSegments(target)[0]]
		default:
			page.skipped++
			continue
		}
		page.items = append(page.items, item)
	}
	return page, true
}

// fetchDriveFolderPage reads one folder's embedded view through the policy
// client.
func (d *URLDownloader) fetchDriveFolderPage(ctx context.Context, folderID string) (driveFolderPage, error) {
	requestCtx, cancel := context.WithTimeout(ctx, driveFolderTimeout)
	defer cancel()
	client, closeClient := d.newHTTPClient(durationOr(d.ConnectTimeout, urlDownloadConnectTimeout), durationOr(d.HeaderTimeout, urlDownloadHeaderTimeout))
	defer closeClient()
	query := url.Values{}
	query.Set("id", folderID)
	request, err := http.NewRequestWithContext(requestCtx, http.MethodGet, d.driveFolderBase()+"/embeddedfolderview?"+query.Encode(), nil)
	if err != nil {
		return driveFolderPage{}, err
	}
	request.Header.Set("Accept", "text/html")
	request.Header.Set("User-Agent", driveFolderUserAgent)
	response, err := client.Do(request)
	if err != nil {
		return driveFolderPage{}, err
	}
	defer response.Body.Close()
	switch {
	case response.StatusCode == http.StatusNotFound || response.StatusCode == http.StatusForbidden || response.StatusCode == http.StatusUnauthorized:
		return driveFolderPage{}, &urlMediaUnavailableError{reason: driveFolderUnavailable}
	case response.StatusCode != http.StatusOK:
		return driveFolderPage{}, fmt.Errorf("the Google Drive folder page returned HTTP %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, driveFolderPageBytes+1))
	if err != nil {
		return driveFolderPage{}, err
	}
	if len(body) > driveFolderPageBytes {
		return driveFolderPage{}, errors.New("the Google Drive folder page is too large to review")
	}
	page, ok := parseDriveFolderPage(body)
	if !ok {
		return driveFolderPage{}, &urlMediaUnavailableError{reason: driveFolderUnavailable}
	}
	return page, nil
}

// driveFolderFile is one file found while walking a folder tree.
type driveFolderFile struct {
	item    driveFolderItem
	folders []string
}

// driveFolderListing is a walked folder: the review listing plus the Drive
// link of every listed file, keyed by entry path (the file ID).
type driveFolderListing struct {
	listing URLImportArchive
	hrefs   map[string]string
}

// walkDriveFolder lists a folder and its subfolders breadth first.
func (d *URLDownloader) walkDriveFolder(ctx context.Context, folderID string) (driveFolderListing, error) {
	type pending struct {
		id      string
		folders []string
	}
	root, err := d.fetchDriveFolderPage(ctx, folderID)
	if err != nil {
		return driveFolderListing{}, err
	}
	title := root.title
	if title == "" {
		title = "Google Drive folder"
	}
	var files []driveFolderFile
	var queue []pending
	skipped, truncated, fetched := 0, false, 1
	visited := map[string]bool{folderID: true}
	add := func(page driveFolderPage, folders []string) {
		skipped += page.skipped
		for _, item := range page.items {
			if item.folder {
				if visited[item.id] {
					continue
				}
				visited[item.id] = true
				if len(folders) >= driveFolderMaxDepth {
					truncated = true
					continue
				}
				queue = append(queue, pending{id: item.id, folders: append(append([]string(nil), folders...), item.name)})
				continue
			}
			if len(files) >= driveFolderMaxEntries {
				truncated = true
				continue
			}
			files = append(files, driveFolderFile{item: item, folders: folders})
		}
	}
	add(root, nil)
	for len(queue) > 0 && len(files) < driveFolderMaxEntries && fetched < driveFolderMaxFolders {
		if err := ctx.Err(); err != nil {
			return driveFolderListing{}, err
		}
		next := queue[0]
		queue = queue[1:]
		page, err := d.fetchDriveFolderPage(ctx, next.id)
		fetched++
		if err != nil {
			if ctx.Err() != nil {
				return driveFolderListing{}, ctx.Err()
			}
			// A subfolder that is not shared stays out of the listing.
			skipped++
			continue
		}
		add(page, next.folders)
	}
	if len(queue) > 0 {
		truncated = true
	}
	return buildDriveFolderListing(folderID, title, files, skipped, truncated), nil
}

// buildDriveFolderListing turns walked files into collision-free entries.
// Drive allows two files with the same name in one folder; the later one
// becomes "name (2).ext".
func buildDriveFolderListing(folderID, title string, files []driveFolderFile, skipped int, truncated bool) driveFolderListing {
	result := driveFolderListing{
		listing: URLImportArchive{
			Identifier: URLImportDriveFolderPrefix + folderID,
			Kind:       URLImportArchiveKindItem,
			Title:      title,
		},
		hrefs: map[string]string{},
	}
	listing := &result.listing
	// Pass 1: settle every folder's display spelling first, so a file never
	// takes the name of a folder and "Docs"/"docs" share one folder.
	folderSpelling := map[string]string{}
	displayFolders := make([][]string, len(files))
	for index, file := range files {
		key := ""
		display := make([]string, 0, len(file.folders))
		for _, folder := range file.folders {
			safe := sanitizeURLDownloadFilename(norm.NFC.String(folder))
			if safe == "" {
				safe = "Folder"
			}
			key += "/" + archiveFoldKey(safe)
			if existing, found := folderSpelling[key]; found {
				safe = existing
			} else {
				folderSpelling[key] = safe
			}
			display = append(display, safe)
		}
		displayFolders[index] = display
	}
	taken := map[string]bool{}
	renamed := 0
	for index, file := range files {
		if _, duplicate := result.hrefs[file.item.id]; duplicate {
			continue
		}
		name := file.item.name
		if file.item.export != "" && !strings.EqualFold(path.Ext(name), file.item.export) {
			name += file.item.export
		}
		name = sanitizeURLDownloadFilename(norm.NFC.String(name))
		if name == "" {
			name = file.item.id
		}
		dir := strings.Join(displayFolders[index], "/")
		candidate := name
		for attempt := 2; ; attempt++ {
			key := archiveFoldKey(path.Join(dir, candidate))
			if !taken[key] && folderSpelling[archiveFolderKeyFor(dir, candidate)] == "" {
				taken[key] = true
				break
			}
			ext := path.Ext(name)
			candidate = fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(name, ext), attempt, ext)
		}
		entry := URLImportArchiveEntry{
			Path:        file.item.id,
			DisplayPath: path.Join(dir, candidate),
			Size:        -1,
			Group:       URLImportArchiveGroupOriginal,
		}
		if file.item.export != "" {
			format := strings.ToUpper(strings.TrimPrefix(file.item.export, "."))
			entry.Format = "Google Docs as " + format
			entry.Warnings = append(entry.Warnings, "A Google Docs file; it is saved as "+format+".")
		}
		if candidate != name {
			renamed++
			entry.Warnings = append(entry.Warnings, "Renamed to avoid a name collision.")
		}
		result.hrefs[entry.Path] = file.item.href
		listing.Entries = append(listing.Entries, entry)
	}
	listing.Warnings = append(listing.Warnings, "Google Drive does not list file sizes here; each file's size is checked when it downloads.")
	if skipped > 0 {
		listing.Rejected = skipped
		listing.Warnings = append(listing.Warnings, fmt.Sprintf("%d items are not listed: Google Forms, Sites and other items that are not files, and subfolders that are not shared.", skipped))
	}
	if renamed > 0 {
		listing.Warnings = append(listing.Warnings, fmt.Sprintf("%d files were renamed to avoid name collisions.", renamed))
	}
	if truncated {
		listing.Truncated = true
		listing.Warnings = append(listing.Warnings, fmt.Sprintf("This folder is too large to list completely; at most %d files in %d folders are shown.", driveFolderMaxEntries, driveFolderMaxFolders))
	}
	hash := sha256.New()
	for _, entry := range listing.Entries {
		fmt.Fprintf(hash, "%s\x00%s\n", entry.Path, entry.DisplayPath)
	}
	listing.ManifestVersion = hex.EncodeToString(hash.Sum(nil))[:16]
	return result
}

// ResolveDriveFolder lists a public Google Drive folder for review.
func (d *URLDownloader) ResolveDriveFolder(ctx context.Context, folderID string) (URLImportArchive, error) {
	if !cloudShareDriveID.MatchString(folderID) {
		return URLImportArchive{}, fmt.Errorf("%w: invalid Google Drive folder ID", ErrURLDownloadInvalid)
	}
	walked, err := d.walkDriveFolder(ctx, folderID)
	if err != nil {
		return URLImportArchive{}, err
	}
	if len(walked.listing.Entries) == 0 {
		return walked.listing, &urlMediaUnavailableError{reason: "This Google Drive folder has no files TDrive can import."}
	}
	return walked.listing, nil
}

// resolveDriveFolderPreflight turns a Drive folder link into the review row.
func (d *URLDownloader) resolveDriveFolderPreflight(ctx context.Context, result URLImportPreflightResult, folderID string) URLImportPreflightResult {
	result.Platform = "gdrive"
	result.Provider = CloudShareGoogleDrive
	result.Size = -1
	listing, err := d.ResolveDriveFolder(ctx, folderID)
	switch {
	case err == nil:
		result.State = URLImportPreflightArchive
		result.Name = listing.Title
		result.Archive = &listing
	case errors.Is(err, ErrURLMediaUnavailable):
		result.State = URLImportPreflightUnavailable
		result.Message = urlMediaUnavailableMessage(err)
	case errors.Is(err, ErrURLDownloadBlocked):
		result.State = URLImportPreflightUnsafe
	case errors.Is(err, ErrURLDownloadInvalid):
		result.State = URLImportPreflightInvalid
	default:
		result.State = URLImportPreflightInaccessible
		result.Message = truncateUTF8(redactURLQueries(err.Error()), 200)
	}
	return result
}

// driveFolderCache lets a queued import of many files from one folder walk
// the folder once every couple of minutes instead of once per file.
var driveFolderCache = struct {
	sync.Mutex
	entries map[string]driveFolderCached
}{entries: map[string]driveFolderCached{}}

type driveFolderCached struct {
	at     time.Time
	base   string
	walked driveFolderListing
}

func (d *URLDownloader) cachedDriveFolder(ctx context.Context, folderID string) (driveFolderListing, error) {
	now := time.Now()
	base := d.driveFolderBase()
	driveFolderCache.Lock()
	cached, found := driveFolderCache.entries[folderID]
	driveFolderCache.Unlock()
	if found && cached.base == base && now.Sub(cached.at) < driveFolderCacheTTL {
		return cached.walked, nil
	}
	walked, err := d.walkDriveFolder(ctx, folderID)
	if err != nil {
		return driveFolderListing{}, err
	}
	driveFolderCache.Lock()
	defer driveFolderCache.Unlock()
	for key, entry := range driveFolderCache.entries {
		if now.Sub(entry.at) >= driveFolderCacheTTL || len(driveFolderCache.entries) >= driveFolderCacheMax {
			delete(driveFolderCache.entries, key)
		}
	}
	driveFolderCache.entries[folderID] = driveFolderCached{at: now, base: base, walked: walked}
	return walked, nil
}

// driveFolderChangedError reports a reviewed file that is no longer in its
// folder; it unwraps to ErrURLArchiveChanged like a changed archive item.
type driveFolderChangedError struct{}

func (driveFolderChangedError) Error() string {
	return "the file is no longer in the Google Drive folder; review the link again"
}

func (driveFolderChangedError) Unwrap() error { return ErrURLArchiveChanged }

// AcquireDriveFolderFile downloads one reviewed file of a Drive folder. The
// folder is listed again first, so a file that was removed from the folder
// (or never was in it) is refused instead of downloaded.
func (d *URLDownloader) AcquireDriveFolderFile(ctx context.Context, folderID, fileID, stagingDir string, progress func(int64, int64)) (URLDownloadResult, error) {
	if !cloudShareDriveID.MatchString(folderID) || !cloudShareDriveID.MatchString(fileID) {
		return URLDownloadResult{}, fmt.Errorf("%w: invalid Google Drive file", ErrURLDownloadInvalid)
	}
	walked, err := d.cachedDriveFolder(ctx, folderID)
	if err != nil {
		return URLDownloadResult{}, err
	}
	href, found := walked.hrefs[fileID]
	var entry *URLImportArchiveEntry
	for index := range walked.listing.Entries {
		if walked.listing.Entries[index].Path == fileID {
			entry = &walked.listing.Entries[index]
			break
		}
	}
	if !found || entry == nil {
		return URLDownloadResult{}, driveFolderChangedError{}
	}
	result, err := d.Download(ctx, href, stagingDir, progress)
	if err != nil {
		return result, err
	}
	result.Name = path.Base(entry.DisplayPath)
	return result, nil
}

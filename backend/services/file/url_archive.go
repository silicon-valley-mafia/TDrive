package file

// Internet Archive item, directory and collection import.
//
// An item page (archive.org/details/{id}), its download view
// (archive.org/download/{id}/...) or a file inside it resolves into the
// item's manifest from the metadata API, normalized into a bounded, reviewable
// file tree. Collections resolve into a bounded member list; the user then
// lists the member items they want. Acquisition re-reads the manifest,
// confirms each selected entry is unchanged, and downloads it through the same
// policy client (public IPs only, every redirect re-checked) as any direct
// URL import, so this is a discovery and selection layer, not a second
// uploader.

import (
	"context"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

const (
	URLImportArchiveKindItem       = "item"
	URLImportArchiveKindCollection = "collection"

	URLImportArchiveGroupOriginal     = "original"
	URLImportArchiveGroupDerivative   = "derivative"
	URLImportArchiveGroupMetadata     = "metadata"
	URLImportArchiveGroupUnclassified = "unclassified"

	archiveDefaultBaseURL = "https://archive.org"
	// archiveMetadataMaxBytes bounds one metadata response; very large
	// items stay listable while a hostile reply cannot exhaust memory.
	archiveMetadataMaxBytes = 32 << 20
	// URLImportArchiveMaxEntries caps the entries listed for one item.
	URLImportArchiveMaxEntries = 5000
	// URLImportArchiveMaxMembers caps the collection members listed.
	URLImportArchiveMaxMembers   = 200
	archiveCollectionPageSize    = 100
	archiveRequestTimeout        = 45 * time.Second
	archiveManifestCacheTTL      = 2 * time.Minute
	archiveManifestCacheEntries  = 16
	archiveMaxPathBytes          = 1024
	archiveMaxPathDepth          = 32
	archiveMaxTextRunes          = 300
	archiveSearchMaxBytes        = 4 << 20
	archiveIdentifierMaxBytes    = 100
	archiveCollectionSearchQuery = "collection:%q"
)

var (
	// ErrURLArchiveChanged reports that a reviewed entry disappeared or no
	// longer matches the size or checksum the user saw.
	ErrURLArchiveChanged = errors.New("the Internet Archive item changed after it was reviewed")
	// ErrURLArchiveChecksum reports a download whose MD5 differs from the
	// manifest. The manifest is an integrity hint, not proof of origin.
	ErrURLArchiveChecksum = errors.New("the downloaded file does not match the Internet Archive checksum")

	archiveIdentifierPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	archiveMD5Pattern        = regexp.MustCompile(`^[0-9a-fA-F]{32}$`)
)

// URLImportArchive is the reviewable listing of an Internet Archive item or
// collection. Entries are set for items, Members for collections.
type URLImportArchive struct {
	Identifier string `json:"identifier"`
	Kind       string `json:"kind"`
	Title      string `json:"title"`
	// ManifestVersion fingerprints the listed entries (path, size, MD5).
	ManifestVersion string                   `json:"manifest_version"`
	Entries         []URLImportArchiveEntry  `json:"entries,omitempty"`
	Members         []URLImportArchiveMember `json:"members,omitempty"`
	// TotalMembers is the collection size the search reported, which may be
	// larger than len(Members) when Truncated is set.
	TotalMembers int  `json:"total_members,omitempty"`
	Truncated    bool `json:"truncated,omitempty"`
	// Preselect is the validated item-relative path from a /download/ or
	// /details/ URL; it names a file or folder the dialog selects first.
	Preselect string `json:"preselect,omitempty"`
	// Rejected counts manifest records that were unsafe or restricted.
	Rejected int      `json:"rejected,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
}

// URLImportArchiveEntry is one file of an item. Path is the manifest name
// (the canonical source identity); DisplayPath is the sanitized,
// collision-free relative path used for destination folders and names.
type URLImportArchiveEntry struct {
	Path        string   `json:"path"`
	DisplayPath string   `json:"display_path"`
	Size        int64    `json:"size"`
	Format      string   `json:"format,omitempty"`
	MD5         string   `json:"md5,omitempty"`
	Group       string   `json:"group"`
	Warnings    []string `json:"warnings,omitempty"`
}

// URLImportArchiveMember is one item of a collection.
type URLImportArchiveMember struct {
	Identifier string `json:"identifier"`
	Title      string `json:"title"`
	Size       int64  `json:"size"`
	MediaType  string `json:"media_type,omitempty"`
}

type archiveURLClass int

const (
	archiveURLNone archiveURLClass = iota
	archiveURLItem
	archiveURLInvalid
)

// archiveURLKind recognizes archive.org item pages, download views and file
// paths inside an item. Direct file hosts (ia*.us.archive.org) are not
// matched, so they keep the ordinary single-file flow.
func archiveURLKind(u *url.URL) (identifier, subpath string, class archiveURLClass) {
	if u == nil {
		return "", "", archiveURLNone
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if host != "archive.org" && host != "www.archive.org" {
		return "", "", archiveURLNone
	}
	segments := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(segments) < 2 || (segments[0] != "details" && segments[0] != "download") {
		return "", "", archiveURLNone
	}
	identifier = segments[1]
	if !validArchiveIdentifier(identifier) {
		// Accounts (@name), search pages and the like are web pages.
		return "", "", archiveURLNone
	}
	// Encoded separators or dots could smuggle traversal past path
	// splitting; refuse them instead of guessing.
	escaped := strings.ToLower(u.EscapedPath())
	if strings.Contains(escaped, "%2f") || strings.Contains(escaped, "%5c") || strings.Contains(escaped, "%2e") || strings.Contains(escaped, "%00") {
		return identifier, "", archiveURLInvalid
	}
	if len(segments) > 2 {
		raw := strings.Join(segments[2:], "/")
		clean, err := normalizeArchivePath(raw)
		if err != nil {
			return identifier, "", archiveURLInvalid
		}
		subpath = clean
	}
	return identifier, subpath, archiveURLItem
}

func validArchiveIdentifier(identifier string) bool {
	return len(identifier) <= archiveIdentifierMaxBytes && archiveIdentifierPattern.MatchString(identifier)
}

// normalizeArchivePath validates an untrusted item-relative path: no
// absolute paths, no "." or ".." segments, no empty segments, no backslashes
// or control characters, bounded length and depth.
func normalizeArchivePath(raw string) (string, error) {
	if raw == "" || len(raw) > archiveMaxPathBytes || !utf8.ValidString(raw) {
		return "", errors.New("invalid archive path")
	}
	if strings.HasPrefix(raw, "/") || strings.ContainsRune(raw, '\\') {
		return "", errors.New("archive path must be relative")
	}
	for _, r := range raw {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			return "", errors.New("archive path contains control characters")
		}
	}
	raw = strings.TrimSuffix(raw, "/")
	segments := strings.Split(raw, "/")
	if len(segments) > archiveMaxPathDepth {
		return "", errors.New("archive path is too deep")
	}
	for _, segment := range segments {
		if segment == "" || segment == "." || segment == ".." {
			return "", errors.New("archive path escapes the item")
		}
	}
	return raw, nil
}

// archiveDownloadURL is the single helper that derives a file URL from an
// identifier and a manifest path. The result is still fetched through the
// policy client, which validates every redirect hop.
func archiveDownloadURL(baseURL, identifier, relativePath string) string {
	segments := strings.Split(relativePath, "/")
	for index, segment := range segments {
		segments[index] = url.PathEscape(segment)
	}
	return strings.TrimSuffix(baseURL, "/") + "/download/" + url.PathEscape(identifier) + "/" + strings.Join(segments, "/")
}

func (d *URLDownloader) archiveBase() string {
	if d.archiveBaseURL != "" {
		return d.archiveBaseURL
	}
	return archiveDefaultBaseURL
}

// archiveManifest is the parsed, still unnormalized metadata response.
type archiveManifest struct {
	identifier string
	title      string
	mediaType  string
	dark       bool
	files      []archiveManifestFile
}

type archiveManifestFile struct {
	name       string
	size       int64
	md5        string
	format     string
	source     string
	restricted bool
}

// archiveJSONText reads a field that may be a string, a number or an array
// of strings (the metadata API uses all three), returning "" otherwise.
func archiveJSONText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	var number json.Number
	if json.Unmarshal(raw, &number) == nil {
		return number.String()
	}
	var list []json.RawMessage
	if json.Unmarshal(raw, &list) == nil {
		for _, item := range list {
			if value := archiveJSONText(item); value != "" {
				return value
			}
		}
	}
	return ""
}

func archiveJSONBool(raw json.RawMessage) bool {
	var value bool
	if json.Unmarshal(raw, &value) == nil {
		return value
	}
	text := strings.ToLower(strings.TrimSpace(archiveJSONText(raw)))
	return text == "true" || text == "1"
}

func archiveSize(raw json.RawMessage) int64 {
	text := strings.TrimSpace(archiveJSONText(raw))
	if text == "" {
		return -1
	}
	size, err := strconv.ParseInt(text, 10, 64)
	if err != nil || size < 0 {
		return -1
	}
	return size
}

func boundedArchiveText(text string) string {
	text = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			return ' '
		}
		return r
	}, text))
	return truncateRunes(text, archiveMaxTextRunes)
}

// parseArchiveMetadata tolerates absent and unexpectedly typed fields; it
// never fabricates sizes or checksums.
func parseArchiveMetadata(identifier string, body []byte) (*archiveManifest, error) {
	var response struct {
		Metadata map[string]json.RawMessage   `json:"metadata"`
		Files    []map[string]json.RawMessage `json:"files"`
		IsDark   json.RawMessage              `json:"is_dark"`
		Error    json.RawMessage              `json:"error"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("the Internet Archive returned unreadable metadata: %w", err)
	}
	manifest := &archiveManifest{identifier: identifier, dark: archiveJSONBool(response.IsDark)}
	if manifest.dark {
		return nil, &urlMediaUnavailableError{reason: "This Internet Archive item is not publicly available."}
	}
	if len(response.Metadata) == 0 && len(response.Files) == 0 {
		if message := archiveJSONText(response.Error); message != "" {
			return nil, &urlMediaUnavailableError{reason: "The Internet Archive could not list this item.", detail: boundedArchiveText(message)}
		}
		return nil, &urlMediaUnavailableError{reason: "This Internet Archive item does not exist or is not public."}
	}
	manifest.title = boundedArchiveText(archiveJSONText(response.Metadata["title"]))
	manifest.mediaType = strings.ToLower(strings.TrimSpace(archiveJSONText(response.Metadata["mediatype"])))
	for _, record := range response.Files {
		name := archiveJSONText(record["name"])
		if name == "" {
			continue
		}
		manifest.files = append(manifest.files, archiveManifestFile{
			name:       name,
			size:       archiveSize(record["size"]),
			md5:        strings.ToLower(strings.TrimSpace(archiveJSONText(record["md5"]))),
			format:     boundedArchiveText(archiveJSONText(record["format"])),
			source:     strings.ToLower(strings.TrimSpace(archiveJSONText(record["source"]))),
			restricted: archiveJSONBool(record["private"]),
		})
	}
	return manifest, nil
}

// archiveAuxiliaryFormats are formats the Archive generates about an item
// rather than for it. Classification uses the record's source and format, not
// the extension alone, so a user's own .xml or .jpg stays visible.
var archiveAuxiliaryFormats = map[string]bool{
	"metadata":           true,
	"archive bittorrent": true,
	"item tile":          true,
	"thumbnail":          true,
	"columbia peaks":     true,
	"spectrogram":        true,
	"item cardinality":   true,
	"activity json":      true,
	"web archive cdx":    true,
}

func archiveEntryGroup(identifier string, file archiveManifestFile) string {
	base := strings.ToLower(path.Base(file.name))
	prefix := strings.ToLower(identifier) + "_"
	if file.source == "metadata" || archiveAuxiliaryFormats[strings.ToLower(file.format)] || base == "__ia_thumb.jpg" {
		return URLImportArchiveGroupMetadata
	}
	if strings.HasPrefix(base, prefix) {
		for _, suffix := range []string{"_meta.xml", "_files.xml", "_meta.sqlite", "_reviews.xml", "_archive.torrent"} {
			if base == prefix+strings.TrimPrefix(suffix, "_") {
				return URLImportArchiveGroupMetadata
			}
		}
	}
	switch file.source {
	case "original":
		return URLImportArchiveGroupOriginal
	case "derivative":
		return URLImportArchiveGroupDerivative
	}
	return URLImportArchiveGroupUnclassified
}

// buildArchiveListing normalizes manifest records into safe, collision-free
// entries. Unsafe paths and access-restricted records are counted, never
// silently imported.
func buildArchiveListing(manifest *archiveManifest) URLImportArchive {
	listing := URLImportArchive{
		Identifier: manifest.identifier,
		Kind:       URLImportArchiveKindItem,
		Title:      manifest.title,
	}
	if listing.Title == "" {
		listing.Title = manifest.identifier
	}
	files := append([]archiveManifestFile(nil), manifest.files...)
	sort.SliceStable(files, func(i, j int) bool { return files[i].name < files[j].name })

	// Canonical folder spelling per case/Unicode-folded key, so "Docs" and
	// "docs" merge into the first spelling instead of becoming two folders
	// on case-insensitive systems.
	folderSpelling := map[string]string{}
	takenFiles := map[string]bool{}
	seenSources := map[string]bool{}
	restricted, unsafe, renamed := 0, 0, 0

	// Pass 1: validate paths and fix every folder's spelling, so pass 2 can
	// keep files from taking a folder's name regardless of sort order.
	type preparedFile struct {
		file    archiveManifestFile
		display []string
	}
	prepared := make([]preparedFile, 0, min(len(files), URLImportArchiveMaxEntries))
	for _, file := range files {
		if len(prepared) >= URLImportArchiveMaxEntries {
			listing.Truncated = true
			break
		}
		if seenSources[file.name] {
			continue
		}
		seenSources[file.name] = true
		if file.restricted {
			restricted++
			continue
		}
		clean, err := normalizeArchivePath(file.name)
		if err != nil || clean != file.name {
			unsafe++
			continue
		}
		segments := strings.Split(clean, "/")
		display := make([]string, 0, len(segments))
		folderKey := ""
		ok := true
		for index, segment := range segments {
			safe := sanitizeURLDownloadFilename(norm.NFC.String(segment))
			if safe == "" {
				ok = false
				break
			}
			if index == len(segments)-1 {
				display = append(display, safe)
				break
			}
			folderKey += "/" + archiveFoldKey(safe)
			if existing, found := folderSpelling[folderKey]; found {
				safe = existing
			} else {
				folderSpelling[folderKey] = safe
			}
			display = append(display, safe)
		}
		if !ok {
			unsafe++
			continue
		}
		prepared = append(prepared, preparedFile{file: file, display: display})
	}

	// Pass 2: deterministic, collision-free file names.
	for _, item := range prepared {
		file, display := item.file, item.display
		entry := URLImportArchiveEntry{
			Path:   file.name,
			Size:   file.size,
			Format: file.format,
			Group:  archiveEntryGroup(manifest.identifier, file),
		}
		if archiveMD5Pattern.MatchString(file.md5) {
			entry.MD5 = file.md5
		}
		name := display[len(display)-1]
		dir := strings.Join(display[:len(display)-1], "/")
		candidate := name
		for attempt := 2; ; attempt++ {
			key := archiveFoldKey(path.Join(dir, candidate))
			// A file may not take the name of a folder either.
			if !takenFiles[key] && folderSpelling[archiveFolderKeyFor(dir, candidate)] == "" {
				takenFiles[key] = true
				break
			}
			ext := path.Ext(name)
			candidate = fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(name, ext), attempt, ext)
		}
		if candidate != name || strings.Join(display, "/") != file.name {
			if candidate != name {
				renamed++
				entry.Warnings = append(entry.Warnings, "Renamed to avoid a name collision.")
			} else {
				entry.Warnings = append(entry.Warnings, "Characters that are not allowed in file names were replaced.")
			}
		}
		entry.DisplayPath = path.Join(dir, candidate)
		if entry.Size < 0 {
			entry.Warnings = append(entry.Warnings, "Size is not listed.")
		}
		if entry.Group == URLImportArchiveGroupUnclassified {
			entry.Warnings = append(entry.Warnings, "The Archive does not say whether this is an original file.")
		}
		listing.Entries = append(listing.Entries, entry)
	}
	if restricted > 0 {
		listing.Rejected += restricted
		listing.Warnings = append(listing.Warnings, fmt.Sprintf("%d access-restricted files are not listed; TDrive only imports public files.", restricted))
	}
	if unsafe > 0 {
		listing.Rejected += unsafe
		listing.Warnings = append(listing.Warnings, fmt.Sprintf("%d files with unsafe paths were skipped.", unsafe))
	}
	if renamed > 0 {
		listing.Warnings = append(listing.Warnings, fmt.Sprintf("%d files were renamed to avoid name collisions.", renamed))
	}
	if listing.Truncated {
		listing.Warnings = append(listing.Warnings, fmt.Sprintf("Only the first %d files of this item are listed.", URLImportArchiveMaxEntries))
	}
	listing.ManifestVersion = archiveManifestVersion(listing.Entries)
	return listing
}

func archiveFoldKey(value string) string {
	return strings.ToLower(norm.NFC.String(value))
}

func archiveFolderKeyFor(dir, name string) string {
	key := ""
	if dir != "" {
		for _, segment := range strings.Split(dir, "/") {
			key += "/" + archiveFoldKey(segment)
		}
	}
	return key + "/" + archiveFoldKey(name)
}

func archiveManifestVersion(entries []URLImportArchiveEntry) string {
	hash := sha256.New()
	for _, entry := range entries {
		fmt.Fprintf(hash, "%s\x00%d\x00%s\n", entry.Path, entry.Size, entry.MD5)
	}
	return hex.EncodeToString(hash.Sum(nil))[:16]
}

// fetchArchiveJSON performs one bounded GET through the policy client.
func (d *URLDownloader) fetchArchiveJSON(ctx context.Context, requestURL string, limit int64) ([]byte, error) {
	requestCtx, cancel := context.WithTimeout(ctx, archiveRequestTimeout)
	defer cancel()
	client, closeClient := d.newHTTPClient(durationOr(d.ConnectTimeout, urlDownloadConnectTimeout), durationOr(d.HeaderTimeout, urlDownloadHeaderTimeout))
	defer closeClient()
	request, err := http.NewRequestWithContext(requestCtx, http.MethodGet, requestURL, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/json")
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	switch {
	case response.StatusCode == http.StatusNotFound:
		return nil, &urlMediaUnavailableError{reason: "This Internet Archive item does not exist or is not public."}
	case response.StatusCode == http.StatusForbidden || response.StatusCode == http.StatusUnauthorized:
		return nil, &urlMediaUnavailableError{reason: "This Internet Archive item is access-restricted; TDrive only imports public items."}
	case response.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("the Internet Archive returned HTTP %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > limit {
		return nil, errors.New("the Internet Archive listing is too large to review")
	}
	return body, nil
}

func (d *URLDownloader) fetchArchiveManifest(ctx context.Context, identifier string) (*archiveManifest, error) {
	if !validArchiveIdentifier(identifier) {
		return nil, fmt.Errorf("%w: invalid Internet Archive identifier", ErrURLDownloadInvalid)
	}
	body, err := d.fetchArchiveJSON(ctx, d.archiveBase()+"/metadata/"+url.PathEscape(identifier), archiveMetadataMaxBytes)
	if err != nil {
		return nil, err
	}
	return parseArchiveMetadata(identifier, body)
}

// archiveManifestCache lets one queued import of many files from the same
// item read the manifest once every couple of minutes instead of per file.
// Preflight never fills it, so the first acquisition always revalidates
// against a fresh manifest.
var archiveManifestCache = struct {
	sync.Mutex
	entries map[string]archiveCachedManifest
}{entries: map[string]archiveCachedManifest{}}

type archiveCachedManifest struct {
	at       time.Time
	base     string
	manifest *archiveManifest
}

func (d *URLDownloader) cachedArchiveManifest(ctx context.Context, identifier string) (*archiveManifest, error) {
	now := time.Now()
	base := d.archiveBase()
	archiveManifestCache.Lock()
	cached, found := archiveManifestCache.entries[identifier]
	archiveManifestCache.Unlock()
	if found && cached.base == base && now.Sub(cached.at) < archiveManifestCacheTTL {
		return cached.manifest, nil
	}
	manifest, err := d.fetchArchiveManifest(ctx, identifier)
	if err != nil {
		return nil, err
	}
	archiveManifestCache.Lock()
	defer archiveManifestCache.Unlock()
	for key, entry := range archiveManifestCache.entries {
		if now.Sub(entry.at) >= archiveManifestCacheTTL {
			delete(archiveManifestCache.entries, key)
		}
	}
	if len(archiveManifestCache.entries) >= archiveManifestCacheEntries {
		oldestKey, oldest := "", now
		for key, entry := range archiveManifestCache.entries {
			if entry.at.Before(oldest) {
				oldestKey, oldest = key, entry.at
			}
		}
		delete(archiveManifestCache.entries, oldestKey)
	}
	archiveManifestCache.entries[identifier] = archiveCachedManifest{at: now, base: base, manifest: manifest}
	return manifest, nil
}

// ResolveArchive lists an item (or, for a collection identifier, its
// members). subpath is an optional item-relative preselection.
func (d *URLDownloader) ResolveArchive(ctx context.Context, identifier, subpath string) (URLImportArchive, error) {
	manifest, err := d.fetchArchiveManifest(ctx, identifier)
	if err != nil {
		return URLImportArchive{}, err
	}
	if manifest.mediaType == "collection" {
		return d.resolveArchiveCollection(ctx, manifest)
	}
	listing := buildArchiveListing(manifest)
	if subpath != "" {
		if archiveListingHasPath(listing, subpath) {
			listing.Preselect = subpath
		} else {
			listing.Warnings = append(listing.Warnings, "The linked file or folder is not in this item's public file list.")
		}
	}
	if len(listing.Entries) == 0 {
		return listing, &urlMediaUnavailableError{reason: "This Internet Archive item has no public files to import."}
	}
	return listing, nil
}

// ResolveArchiveItem lists one item for the collection review. It refuses
// nested collections so a collection never expands recursively.
func (d *URLDownloader) ResolveArchiveItem(ctx context.Context, identifier string) (URLImportArchive, error) {
	manifest, err := d.fetchArchiveManifest(ctx, identifier)
	if err != nil {
		return URLImportArchive{}, err
	}
	if manifest.mediaType == "collection" {
		return URLImportArchive{}, &urlMediaUnavailableError{reason: "This is a collection; open it on its own to choose its items."}
	}
	listing := buildArchiveListing(manifest)
	if len(listing.Entries) == 0 {
		return listing, &urlMediaUnavailableError{reason: "This Internet Archive item has no public files to import."}
	}
	return listing, nil
}

func archiveListingHasPath(listing URLImportArchive, subpath string) bool {
	prefix := subpath + "/"
	for _, entry := range listing.Entries {
		if entry.Path == subpath || strings.HasPrefix(entry.Path, prefix) {
			return true
		}
	}
	return false
}

// resolveArchiveCollection lists at most URLImportArchiveMaxMembers members
// with the advanced-search API, paginating deliberately and reporting the
// total so truncation is explicit.
func (d *URLDownloader) resolveArchiveCollection(ctx context.Context, manifest *archiveManifest) (URLImportArchive, error) {
	listing := URLImportArchive{
		Identifier: manifest.identifier,
		Kind:       URLImportArchiveKindCollection,
		Title:      manifest.title,
	}
	if listing.Title == "" {
		listing.Title = manifest.identifier
	}
	seen := map[string]bool{}
	for page := 1; len(listing.Members) < URLImportArchiveMaxMembers; page++ {
		query := url.Values{}
		query.Set("q", fmt.Sprintf(archiveCollectionSearchQuery, manifest.identifier))
		query.Add("fl[]", "identifier")
		query.Add("fl[]", "title")
		query.Add("fl[]", "item_size")
		query.Add("fl[]", "mediatype")
		query.Add("sort[]", "identifier asc")
		query.Set("rows", strconv.Itoa(archiveCollectionPageSize))
		query.Set("page", strconv.Itoa(page))
		query.Set("output", "json")
		body, err := d.fetchArchiveJSON(ctx, d.archiveBase()+"/advancedsearch.php?"+query.Encode(), archiveSearchMaxBytes)
		if err != nil {
			return URLImportArchive{}, err
		}
		var response struct {
			Response struct {
				NumFound json.RawMessage              `json:"numFound"`
				Docs     []map[string]json.RawMessage `json:"docs"`
			} `json:"response"`
		}
		if err := json.Unmarshal(body, &response); err != nil {
			return URLImportArchive{}, fmt.Errorf("the Internet Archive returned an unreadable collection listing: %w", err)
		}
		if total := archiveSize(response.Response.NumFound); total >= 0 && total > int64(listing.TotalMembers) {
			listing.TotalMembers = int(min(total, 1<<30))
		}
		added := 0
		for _, doc := range response.Response.Docs {
			identifier := archiveJSONText(doc["identifier"])
			if !validArchiveIdentifier(identifier) || seen[identifier] {
				continue
			}
			seen[identifier] = true
			title := boundedArchiveText(archiveJSONText(doc["title"]))
			if title == "" {
				title = identifier
			}
			listing.Members = append(listing.Members, URLImportArchiveMember{
				Identifier: identifier,
				Title:      title,
				Size:       archiveSize(doc["item_size"]),
				MediaType:  strings.ToLower(strings.TrimSpace(archiveJSONText(doc["mediatype"]))),
			})
			added++
			if len(listing.Members) >= URLImportArchiveMaxMembers {
				break
			}
		}
		if added == 0 || len(response.Response.Docs) < archiveCollectionPageSize || len(listing.Members) >= listing.TotalMembers {
			break
		}
	}
	if listing.TotalMembers < len(listing.Members) {
		listing.TotalMembers = len(listing.Members)
	}
	if listing.TotalMembers > len(listing.Members) {
		listing.Truncated = true
		listing.Warnings = append(listing.Warnings, fmt.Sprintf("This collection has %d items; only the first %d are listed.", listing.TotalMembers, len(listing.Members)))
	}
	if len(listing.Members) == 0 {
		return listing, &urlMediaUnavailableError{reason: "This Internet Archive collection has no public items."}
	}
	return listing, nil
}

// resolveArchivePreflight turns an archive URL into the review result.
func (d *URLDownloader) resolveArchivePreflight(ctx context.Context, result URLImportPreflightResult, identifier, subpath string) URLImportPreflightResult {
	result.Platform = "archive"
	result.Size = -1
	listing, err := d.ResolveArchive(ctx, identifier, subpath)
	switch {
	case err == nil:
		result.State = URLImportPreflightArchive
		result.Name = listing.Title
		result.Archive = &listing
		if listing.Kind == URLImportArchiveKindItem {
			result.Size = archiveKnownTotal(listing.Entries)
		}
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

// archiveKnownTotal returns the exact total only when every size is known;
// otherwise -1, so the dialog never shows a misleading exact number.
func archiveKnownTotal(entries []URLImportArchiveEntry) int64 {
	var total int64
	for _, entry := range entries {
		if entry.Size < 0 {
			return -1
		}
		total += entry.Size
	}
	return total
}

// AcquireArchiveFile downloads one reviewed entry. The manifest is read again
// first: a missing entry or a changed size/MD5 fails with
// ErrURLArchiveChanged instead of silently importing a different file. After
// the download the size and MD5 (when listed) are verified.
func (d *URLDownloader) AcquireArchiveFile(ctx context.Context, identifier, entryPath string, expectedSize int64, expectedMD5, stagingDir string, progress func(int64, int64)) (URLDownloadResult, error) {
	// Google Drive folder listings share the archive picker and import calls.
	if strings.HasPrefix(identifier, URLImportDriveFolderPrefix) {
		folderID, ok := driveFolderIdentifier(identifier)
		if !ok {
			return URLDownloadResult{}, fmt.Errorf("%w: invalid Google Drive folder", ErrURLDownloadInvalid)
		}
		return d.AcquireDriveFolderFile(ctx, folderID, entryPath, stagingDir, progress)
	}
	if !validArchiveIdentifier(identifier) {
		return URLDownloadResult{}, fmt.Errorf("%w: invalid Internet Archive identifier", ErrURLDownloadInvalid)
	}
	if clean, err := normalizeArchivePath(entryPath); err != nil || clean != entryPath {
		return URLDownloadResult{}, fmt.Errorf("%w: invalid Internet Archive file path", ErrURLDownloadInvalid)
	}
	manifest, err := d.cachedArchiveManifest(ctx, identifier)
	if err != nil {
		return URLDownloadResult{}, err
	}
	listing := buildArchiveListing(manifest)
	var entry *URLImportArchiveEntry
	for index := range listing.Entries {
		if listing.Entries[index].Path == entryPath {
			entry = &listing.Entries[index]
			break
		}
	}
	base := path.Base(entryPath)
	if entry == nil {
		return URLDownloadResult{}, fmt.Errorf("%w: %s is no longer in the item; review the link again", ErrURLArchiveChanged, base)
	}
	expectedMD5 = strings.ToLower(strings.TrimSpace(expectedMD5))
	if (expectedSize >= 0 && entry.Size >= 0 && entry.Size != expectedSize) ||
		(expectedMD5 != "" && entry.MD5 != "" && entry.MD5 != expectedMD5) {
		return URLDownloadResult{}, fmt.Errorf("%w: %s was replaced; review the link again", ErrURLArchiveChanged, base)
	}

	previousAllowHTML := d.allowHTML
	d.allowHTML = true
	result, err := d.Download(ctx, archiveDownloadURL(d.archiveBase(), identifier, entryPath), stagingDir, progress)
	d.allowHTML = previousAllowHTML
	if err != nil {
		return result, err
	}
	discard := func(cause error) (URLDownloadResult, error) {
		removeAllQuiet(filepath.Dir(result.Path))
		return URLDownloadResult{}, cause
	}
	if entry.Size >= 0 && result.Size != entry.Size {
		return discard(fmt.Errorf("%w: %s has %d bytes, the item lists %d", ErrURLArchiveChanged, base, result.Size, entry.Size))
	}
	if entry.MD5 != "" {
		sum, hashErr := fileMD5(result.Path)
		if hashErr != nil {
			return discard(hashErr)
		}
		if sum != entry.MD5 {
			return discard(fmt.Errorf("%w (%s)", ErrURLArchiveChecksum, base))
		}
	}
	result.Name = path.Base(entry.DisplayPath)
	return result, nil
}

func fileMD5(name string) (string, error) {
	file, err := os.Open(name)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := md5.New() // #nosec G401 -- the Archive publishes MD5; this is an integrity hint, not security.
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

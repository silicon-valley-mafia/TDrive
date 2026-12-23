package file

import (
	"context"
	"encoding/base64"
	"errors"
	"html"
	"io"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// Cloud share links open a viewer page, not the file. cloudShareDirectURL
// rewrites the public share forms of Google Drive, Google Docs, Dropbox and
// OneDrive/SharePoint to their documented direct-download endpoints, so they
// go through the ordinary direct-file path (and its network policy).
const (
	CloudShareGoogleDrive = "Google Drive"
	CloudShareGoogleDocs  = "Google Docs"
	CloudShareDropbox     = "Dropbox"
	CloudShareOneDrive    = "OneDrive"

	googleDriveDownloadHost = "drive.usercontent.google.com"
	// googleDriveConfirmMaxBytes bounds how much of a Drive HTML page is read
	// when looking for its download form; the pages are a few kilobytes.
	googleDriveConfirmMaxBytes = 512 << 10

	googleDriveFolderMessage = "This is a Google Drive folder link. TDrive imports single files: open the folder and paste the link of each file you want (Share > Copy link on the file)."
	googleDriveQuotaMessage  = "Google Drive is not allowing downloads of this file right now because too many people downloaded it recently. Try again later; Google says this can take up to 24 hours."
)

var (
	cloudShareDriveID = regexp.MustCompile(`^[A-Za-z0-9_-]{10,200}$`)
	// cloudShareDriveParam bounds the extra Drive query values that are
	// echoed back (uuid, at, confirm).
	cloudShareDriveParam = regexp.MustCompile(`^[A-Za-z0-9_:.=-]{1,300}$`)
)

// cloudShareError carries a user-facing reason for a share link that cannot
// be downloaded; it unwraps to ErrURLDownloadNotDirectFile.
type cloudShareError struct{ message string }

func (e *cloudShareError) Error() string {
	return e.message + " (" + ErrURLDownloadNotDirectFile.Error() + ")"
}

func (e *cloudShareError) Unwrap() error { return ErrURLDownloadNotDirectFile }

func isDigits(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// googleDriveSegments drops the account and workspace prefixes Drive adds
// to its paths (/u/1/..., /a/<domain>/..., /file/u/0/d/<id>).
func googleDriveSegments(segments []string) []string {
	for len(segments) >= 2 && (segments[0] == "a" || (segments[0] == "u" && isDigits(segments[1]))) {
		segments = segments[2:]
	}
	if len(segments) >= 5 && segments[1] == "u" && isDigits(segments[2]) && segments[3] == "d" {
		segments = append([]string{segments[0], "d"}, segments[4:]...)
	}
	return segments
}

func cloudShareSegments(source *url.URL) []string {
	return strings.Split(strings.Trim(source.EscapedPath(), "/"), "/")
}

// googleDriveFolderID returns the folder ID of a Google Drive folder link.
func googleDriveFolderID(source *url.URL) string {
	if source == nil || strings.TrimSuffix(strings.ToLower(source.Hostname()), ".") != "drive.google.com" {
		return ""
	}
	segments := googleDriveSegments(cloudShareSegments(source))
	if len(segments) >= 1 && segments[0] == "drive" {
		segments = googleDriveSegments(segments[1:])
	}
	if len(segments) >= 1 && segments[0] == "mobile" {
		segments = segments[1:]
	}
	switch {
	case len(segments) >= 2 && segments[0] == "folders" && cloudShareDriveID.MatchString(segments[1]):
		return segments[1]
	case len(segments) == 1 && segments[0] == "embeddedfolderview" && cloudShareDriveID.MatchString(source.Query().Get("id")):
		return source.Query().Get("id")
	}
	return ""
}

// googleDriveDirectURL builds the download endpoint for a Drive file ID and
// keeps the resource key and, for an already confirmed download URL, the
// confirmation values Drive asked for.
func googleDriveDirectURL(id string, original url.Values) *url.URL {
	query := url.Values{}
	query.Set("id", id)
	query.Set("export", "download")
	// confirm=t skips the "can't scan this file for viruses" interstitial
	// for most files; googleDriveConfirmedURL handles the rest.
	query.Set("confirm", "t")
	for _, key := range []string{"resourcekey", "confirm", "uuid", "at"} {
		if value := original.Get(key); value != "" && cloudShareDriveParam.MatchString(value) {
			query.Set(key, value)
		}
	}
	return &url.URL{Scheme: "https", Host: googleDriveDownloadHost, Path: "/download", RawQuery: query.Encode()}
}

// cloudShareDirectURL returns the direct-download URL and provider name for a
// recognised public share link. ok is false for every other URL, which is
// then left untouched.
func cloudShareDirectURL(source *url.URL) (direct *url.URL, provider string, ok bool) {
	if source == nil || (source.Scheme != "http" && source.Scheme != "https") {
		return nil, "", false
	}
	host := strings.TrimSuffix(strings.ToLower(source.Hostname()), ".")
	segments := cloudShareSegments(source)
	switch host {
	case "drive.google.com", googleDriveDownloadHost:
		drive := googleDriveSegments(segments)
		id := ""
		switch {
		case host == "drive.google.com" && len(drive) >= 3 && drive[0] == "file" && drive[1] == "d":
			id = drive[2]
		case len(drive) == 1 && (drive[0] == "open" || drive[0] == "uc" || drive[0] == "download"):
			id = source.Query().Get("id")
		}
		if !cloudShareDriveID.MatchString(id) {
			return nil, "", false
		}
		return googleDriveDirectURL(id, source.Query()), CloudShareGoogleDrive, true
	case "docs.google.com":
		if len(segments) == 1 && (segments[0] == "uc" || segments[0] == "open") {
			if id := source.Query().Get("id"); cloudShareDriveID.MatchString(id) {
				return googleDriveDirectURL(id, source.Query()), CloudShareGoogleDrive, true
			}
			return nil, "", false
		}
		if len(segments) >= 2 {
			segments = append([]string{segments[0]}, googleDriveSegments(segments[1:])...)
		}
		if len(segments) < 3 || segments[1] != "d" || !cloudShareDriveID.MatchString(segments[2]) {
			return nil, "", false
		}
		format := map[string]string{"document": "docx", "spreadsheets": "xlsx", "presentation": "pptx", "drawings": "pdf"}[segments[0]]
		if format == "" {
			return nil, "", false
		}
		path := "/" + segments[0] + "/d/" + segments[2] + "/export"
		query := url.Values{}
		query.Set("format", format)
		if segments[0] == "presentation" {
			path = "/presentation/d/" + segments[2] + "/export/" + format
			query = url.Values{}
		}
		return &url.URL{Scheme: "https", Host: "docs.google.com", Path: path, RawQuery: query.Encode()}, CloudShareGoogleDocs, true
	case "dropbox.com", "www.dropbox.com":
		if len(segments) < 2 || (segments[0] != "s" && segments[0] != "scl" && segments[0] != "sh") {
			return nil, "", false
		}
		direct := *source
		direct.Scheme = "https"
		direct.Host = "www.dropbox.com"
		query := direct.Query()
		query.Del("raw")
		query.Set("dl", "1")
		direct.RawQuery = query.Encode()
		direct.Fragment = ""
		return &direct, CloudShareDropbox, true
	case "1drv.ms", "onedrive.live.com":
		if host == "onedrive.live.com" && source.Query().Get("resid") == "" && source.Query().Get("cid") == "" && !strings.HasPrefix(source.Path, "/redir") && !strings.HasPrefix(source.Path, "/embed") {
			return nil, "", false
		}
		share := *source
		share.Fragment = ""
		// The OneDrive shares API takes "u!" + unpadded base64url of the
		// sharing URL and redirects /root/content to the file bytes.
		encoded := "u!" + strings.TrimRight(base64.URLEncoding.EncodeToString([]byte(share.String())), "=")
		sharePath := "/v1.0/shares/" + encoded + "/root/content"
		// RawPath keeps the documented "u!" prefix literal instead of %21.
		return &url.URL{Scheme: "https", Host: "api.onedrive.com", Path: sharePath, RawPath: sharePath}, CloudShareOneDrive, true
	}
	if strings.HasSuffix(host, ".sharepoint.com") && len(segments) >= 2 && strings.HasPrefix(segments[0], ":") && strings.HasSuffix(segments[0], ":") {
		// SharePoint / OneDrive for Business share links (/:x:/g/...) download
		// directly with download=1 when anonymous access is allowed.
		direct := *source
		direct.Scheme = "https"
		query := direct.Query()
		query.Set("download", "1")
		direct.RawQuery = query.Encode()
		direct.Fragment = ""
		return &direct, CloudShareOneDrive, true
	}
	return nil, "", false
}

// cloudShareHTMLMessage explains a share link that answered with a web page
// instead of the file (private, deleted, or over its download quota).
func cloudShareHTMLMessage(provider string) string {
	return "This " + provider + " link did not return a file. Make sure it is shared with \"Anyone with the link\" and has not exceeded its download quota."
}

var (
	googleDriveFormPattern   = regexp.MustCompile(`(?is)<form\b[^>]*\bid\s*=\s*["']download-form["'][^>]*>(.*?)</form>`)
	googleDriveActionPattern = regexp.MustCompile(`(?is)\baction\s*=\s*["']([^"']+)["']`)
	googleDriveInputPattern  = regexp.MustCompile(`(?is)<input\b[^>]*>`)
	googleDriveNamePattern   = regexp.MustCompile(`(?is)\bname\s*=\s*["']([^"']*)["']`)
	googleDriveValuePattern  = regexp.MustCompile(`(?is)\bvalue\s*=\s*["']([^"']*)["']`)
	googleDriveLinkPattern   = regexp.MustCompile(`(?is)<a\b[^>]*\bid\s*=\s*["']uc-download-link["'][^>]*\bhref\s*=\s*["']([^"']+)["']`)
)

// parseGoogleDriveConfirmPage reads Drive's "can't scan this file for
// viruses" page. It returns the confirmed download URL from the page's own
// form (or its older "Download anyway" link), quota=true for the "too many
// users have downloaded this file" page, or neither.
func parseGoogleDriveConfirmPage(body []byte, page *url.URL) (confirmed *url.URL, quota bool) {
	text := string(body)
	lower := strings.ToLower(text)
	if strings.Contains(lower, "quota exceeded") || strings.Contains(lower, "too many users have viewed or downloaded this file") {
		return nil, true
	}
	if form := googleDriveFormPattern.FindStringSubmatch(text); form != nil {
		action := googleDriveActionPattern.FindStringSubmatch(form[0])
		if action == nil {
			return nil, false
		}
		target, err := resolveGoogleDriveTarget(page, html.UnescapeString(action[1]))
		if err != nil {
			return nil, false
		}
		query := target.Query()
		for _, input := range googleDriveInputPattern.FindAllString(form[1], -1) {
			name := googleDriveNamePattern.FindStringSubmatch(input)
			if name == nil || name[1] == "" {
				continue
			}
			value := ""
			if match := googleDriveValuePattern.FindStringSubmatch(input); match != nil {
				value = html.UnescapeString(match[1])
			}
			query.Set(html.UnescapeString(name[1]), value)
		}
		target.RawQuery = query.Encode()
		if !cloudShareDriveID.MatchString(query.Get("id")) {
			return nil, false
		}
		return target, false
	}
	if link := googleDriveLinkPattern.FindStringSubmatch(text); link != nil {
		target, err := resolveGoogleDriveTarget(page, html.UnescapeString(link[1]))
		if err != nil || !cloudShareDriveID.MatchString(target.Query().Get("id")) {
			return nil, false
		}
		return target, false
	}
	return nil, false
}

// resolveGoogleDriveTarget resolves a form action or link from a Drive page
// and only accepts https targets on Google Drive's own download hosts.
func resolveGoogleDriveTarget(page *url.URL, raw string) (*url.URL, error) {
	reference, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, err
	}
	target := reference
	if page != nil {
		target = page.ResolveReference(reference)
	}
	host := strings.ToLower(target.Hostname())
	if target.Scheme != "https" || target.User != nil || (host != googleDriveDownloadHost && host != "drive.google.com") {
		return nil, errors.New("unexpected Google Drive download target")
	}
	target.Fragment = ""
	return target, nil
}

// googleDriveConfirmedURL makes one small request to a rewritten Drive
// download URL. When Drive answers with its virus-scan page, the page's own
// download form (uuid and the other hidden values) gives the URL that
// returns the file; confirm=t alone no longer skips that page for every
// file. A quota page becomes a clear error. Any other answer, including a
// network error, leaves source unchanged for the normal download path.
func (d *URLDownloader) googleDriveConfirmedURL(ctx context.Context, client *http.Client, source *url.URL) (*url.URL, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, source.String(), nil)
	if err != nil {
		return source, nil
	}
	request.Header.Set("Accept", "*/*")
	request.Header.Set("Range", "bytes=0-0")
	response, err := client.Do(request)
	if err != nil {
		return source, nil
	}
	defer response.Body.Close()
	mediaType, _, _ := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if mediaType != "text/html" && mediaType != "application/xhtml+xml" {
		return source, nil
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, googleDriveConfirmMaxBytes))
	if err != nil {
		return source, nil
	}
	page := source
	if response.Request != nil && response.Request.URL != nil {
		page = response.Request.URL
	}
	confirmed, quota := parseGoogleDriveConfirmPage(body, page)
	if quota {
		return nil, &cloudShareError{message: googleDriveQuotaMessage}
	}
	if confirmed != nil {
		return confirmed, nil
	}
	return source, nil
}

// cloudShareFolderError reports share links that name a folder, which the
// single-file import cannot take.
func cloudShareFolderError(source *url.URL) error {
	if googleDriveFolderID(source) != "" {
		return &cloudShareError{message: googleDriveFolderMessage}
	}
	return nil
}

func cloudShareMessage(err error) (string, bool) {
	var shareErr *cloudShareError
	if errors.As(err, &shareErr) {
		return shareErr.message, true
	}
	return "", false
}

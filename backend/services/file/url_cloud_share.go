package file

import (
	"encoding/base64"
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
)

var cloudShareDriveID = regexp.MustCompile(`^[A-Za-z0-9_-]{10,200}$`)

// cloudShareDirectURL returns the direct-download URL and provider name for a
// recognised public share link. ok is false for every other URL, which is
// then left untouched.
func cloudShareDirectURL(source *url.URL) (direct *url.URL, provider string, ok bool) {
	if source == nil || (source.Scheme != "http" && source.Scheme != "https") {
		return nil, "", false
	}
	host := strings.TrimSuffix(strings.ToLower(source.Hostname()), ".")
	segments := strings.Split(strings.Trim(source.EscapedPath(), "/"), "/")
	switch host {
	case "drive.google.com":
		id := ""
		switch {
		case len(segments) >= 3 && segments[0] == "file" && segments[1] == "d":
			id = segments[2]
		case len(segments) >= 5 && segments[0] == "a" && segments[2] == "file" && segments[3] == "d":
			// Workspace form: /a/<domain>/file/d/<id>/view
			id = segments[4]
		case len(segments) == 1 && (segments[0] == "open" || segments[0] == "uc"):
			id = source.Query().Get("id")
		}
		if !cloudShareDriveID.MatchString(id) {
			return nil, "", false
		}
		query := url.Values{}
		query.Set("id", id)
		query.Set("export", "download")
		// confirm=t skips the "can't scan this file for viruses" interstitial
		// that Drive shows for files over about 100 MB.
		query.Set("confirm", "t")
		if key := source.Query().Get("resourcekey"); key != "" && cloudShareDriveID.MatchString(key) {
			query.Set("resourcekey", key)
		}
		return &url.URL{Scheme: "https", Host: "drive.usercontent.google.com", Path: "/download", RawQuery: query.Encode()}, CloudShareGoogleDrive, true
	case "docs.google.com":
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

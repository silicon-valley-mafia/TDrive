package file

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestCloudShareDirectURLAcceptsMoreGoogleDriveForms(t *testing.T) {
	want := "https://drive.usercontent.google.com/download?confirm=t&export=download&id=1AbCdEfGhIjKlMnOp"
	for _, raw := range []string{
		"https://drive.google.com/file/u/0/d/1AbCdEfGhIjKlMnOp/view?usp=sharing",
		"https://drive.google.com/u/1/file/d/1AbCdEfGhIjKlMnOp/view",
		"https://drive.google.com/u/0/uc?id=1AbCdEfGhIjKlMnOp&export=download",
		"https://drive.google.com/file/d/1AbCdEfGhIjKlMnOp",
		"https://drive.google.com/file/d/1AbCdEfGhIjKlMnOp/preview",
		"https://drive.usercontent.google.com/download?id=1AbCdEfGhIjKlMnOp&export=download",
		"https://drive.usercontent.google.com/uc?id=1AbCdEfGhIjKlMnOp",
		"https://docs.google.com/uc?export=download&id=1AbCdEfGhIjKlMnOp",
	} {
		source, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		direct, provider, ok := cloudShareDirectURL(source)
		if !ok || provider != CloudShareGoogleDrive || direct.String() != want {
			t.Errorf("cloudShareDirectURL(%q) = %v, %q, %v; want %q", raw, direct, provider, ok, want)
		}
	}

	confirmed, _ := url.Parse("https://drive.usercontent.google.com/download?id=1AbCdEfGhIjKlMnOp&export=download&confirm=t&uuid=0f1e2d3c-4b5a-6978-8796-a5b4c3d2e1f0")
	direct, _, ok := cloudShareDirectURL(confirmed)
	if !ok || direct.Query().Get("uuid") != "0f1e2d3c-4b5a-6978-8796-a5b4c3d2e1f0" {
		t.Fatalf("confirmed Drive URL = %v, want its uuid kept", direct)
	}

	docs, _ := url.Parse("https://docs.google.com/document/u/0/d/1AbCdEfGhIjKlMnOp/edit")
	if direct, provider, ok := cloudShareDirectURL(docs); !ok || provider != CloudShareGoogleDocs || direct.String() != "https://docs.google.com/document/d/1AbCdEfGhIjKlMnOp/export?format=docx" {
		t.Fatalf("Docs /u/0/ link = %v, %q, %v", direct, provider, ok)
	}
}

func TestGoogleDriveFolderLinksGetAClearMessage(t *testing.T) {
	for _, raw := range []string{
		"https://drive.google.com/drive/folders/15uNXeRBIhVvZJIhL4yTw4IsStMhUaaxl?usp=sharing",
		"https://drive.google.com/drive/u/0/folders/15uNXeRBIhVvZJIhL4yTw4IsStMhUaaxl",
		"https://drive.google.com/drive/mobile/folders/15uNXeRBIhVvZJIhL4yTw4IsStMhUaaxl",
		"https://drive.google.com/embeddedfolderview?id=15uNXeRBIhVvZJIhL4yTw4IsStMhUaaxl",
	} {
		source, _ := url.Parse(raw)
		if id := googleDriveFolderID(source); id != "15uNXeRBIhVvZJIhL4yTw4IsStMhUaaxl" {
			t.Errorf("googleDriveFolderID(%q) = %q", raw, id)
		}
	}
	file, _ := url.Parse("https://drive.google.com/file/d/1AbCdEfGhIjKlMnOp/view")
	if googleDriveFolderID(file) != "" || cloudShareFolderError(file) != nil {
		t.Fatal("a file link was treated as a folder")
	}

	d := testURLDownloader()
	result := d.Resolve(context.Background(), "https://drive.google.com/drive/folders/15uNXeRBIhVvZJIhL4yTw4IsStMhUaaxl")
	if result.State != URLImportPreflightUnavailable || result.Provider != CloudShareGoogleDrive || !strings.Contains(result.Message, "folder") {
		t.Fatalf("folder preflight = %+v, want unavailable with the folder message", result)
	}
	_, err := d.Download(context.Background(), "https://drive.google.com/drive/folders/15uNXeRBIhVvZJIhL4yTw4IsStMhUaaxl", t.TempDir(), nil)
	if !errors.Is(err, ErrURLDownloadNotDirectFile) || !strings.Contains(err.Error(), "folder") {
		t.Fatalf("folder download error = %v", err)
	}
}

const sampleDriveVirusScanPage = `<!DOCTYPE html><html><head><title>Google Drive - Virus scan warning</title></head><body><div class="uc-main"><div id="uc-text"><p class="uc-warning-caption">Google Drive can't scan this file for viruses.</p><p class="uc-warning-subcaption"><span class="uc-name-size"><a href="/open?id=1AbCdEfGhIjKlMnOp">big.zip</a> (2.1G)</span> is too large for Google to scan for viruses. Would you still like to download this file?</p><form id="download-form" action="https://drive.usercontent.google.com/download" method="get"><input type="submit" id="uc-download-link" class="goog-inline-block jfk-button jfk-button-action" value="Download anyway"/><input type="hidden" name="id" value="1AbCdEfGhIjKlMnOp"><input type="hidden" name="export" value="download"><input type="hidden" name="confirm" value="t"><input type="hidden" name="uuid" value="0f1e2d3c-4b5a-6978-8796-a5b4c3d2e1f0"></form></div></div></body></html>`

const sampleDriveQuotaPage = `<!DOCTYPE html><html><head><title>Google Drive - Quota exceeded</title></head><body><div class="uc-main"><div id="uc-text"><p class="uc-error-caption">Sorry, you can&#39;t view or download this file at this time.</p><p class="uc-error-subcaption">Too many users have viewed or downloaded this file recently. Please try accessing the file again later.</p></div></div></body></html>`

func TestParseGoogleDriveConfirmPage(t *testing.T) {
	page, _ := url.Parse("https://drive.usercontent.google.com/download?id=1AbCdEfGhIjKlMnOp&export=download&confirm=t")
	confirmed, quota := parseGoogleDriveConfirmPage([]byte(sampleDriveVirusScanPage), page)
	if quota || confirmed == nil {
		t.Fatalf("virus-scan page = %v, quota %v; want a confirmed URL", confirmed, quota)
	}
	query := confirmed.Query()
	if confirmed.Host != "drive.usercontent.google.com" || query.Get("id") != "1AbCdEfGhIjKlMnOp" || query.Get("uuid") != "0f1e2d3c-4b5a-6978-8796-a5b4c3d2e1f0" || query.Get("confirm") != "t" {
		t.Fatalf("confirmed URL = %v", confirmed)
	}

	if confirmed, quota := parseGoogleDriveConfirmPage([]byte(sampleDriveQuotaPage), page); !quota || confirmed != nil {
		t.Fatalf("quota page = %v, quota %v; want quota", confirmed, quota)
	}

	hostile := strings.Replace(sampleDriveVirusScanPage, "https://drive.usercontent.google.com/download", "https://evil.example/download", 1)
	if confirmed, _ := parseGoogleDriveConfirmPage([]byte(hostile), page); confirmed != nil {
		t.Fatalf("form posting to another host was accepted: %v", confirmed)
	}

	older := `<html><body><a id="uc-download-link" class="goog-inline-block" href="/uc?export=download&amp;confirm=AbCd&amp;id=1AbCdEfGhIjKlMnOp">Download anyway</a></body></html>`
	drivePage, _ := url.Parse("https://drive.google.com/uc?id=1AbCdEfGhIjKlMnOp&export=download")
	if confirmed, _ := parseGoogleDriveConfirmPage([]byte(older), drivePage); confirmed == nil || confirmed.Query().Get("confirm") != "AbCd" || confirmed.Host != "drive.google.com" {
		t.Fatalf("older confirm link = %v", confirmed)
	}

	if confirmed, quota := parseGoogleDriveConfirmPage([]byte(`<html><body>Sign in</body></html>`), page); confirmed != nil || quota {
		t.Fatalf("unrelated page = %v, %v", confirmed, quota)
	}
}

func TestGoogleDriveConfirmedURLFollowsTheFormOrReportsQuota(t *testing.T) {
	body := sampleDriveVirusScanPage
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, body)
	}))
	defer server.Close()

	d := testURLDownloader()
	d.dialOverride = localURLDialer(t, server.Listener)
	client, closeClient := d.newHTTPClient(urlDownloadConnectTimeout, urlDownloadHeaderTimeout)
	defer closeClient()
	source, _ := url.Parse(testServerURL(t, server, "drive.test") + "/download?id=1AbCdEfGhIjKlMnOp&export=download&confirm=t")

	confirmed, err := d.googleDriveConfirmedURL(context.Background(), client, source)
	if err != nil || confirmed == nil || confirmed.Query().Get("uuid") == "" {
		t.Fatalf("confirmed = %v, %v; want the form's URL with its uuid", confirmed, err)
	}

	body = sampleDriveQuotaPage
	if _, err := d.googleDriveConfirmedURL(context.Background(), client, source); !errors.Is(err, ErrURLDownloadNotDirectFile) {
		t.Fatalf("quota error = %v", err)
	} else if message, ok := cloudShareMessage(err); !ok || !strings.Contains(message, "too many people") {
		t.Fatalf("quota message = %q", message)
	}

	body = "%PDF-1.7 not html"
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/pdf")
		_, _ = io.WriteString(w, body)
	}))
	defer plain.Close()
	d.dialOverride = localURLDialer(t, plain.Listener)
	plainClient, closePlain := d.newHTTPClient(urlDownloadConnectTimeout, urlDownloadHeaderTimeout)
	defer closePlain()
	file, _ := url.Parse(testServerURL(t, plain, "drive.test") + "/download?id=1AbCdEfGhIjKlMnOp")
	if got, err := d.googleDriveConfirmedURL(context.Background(), plainClient, file); err != nil || got.String() != file.String() {
		t.Fatalf("file response = %v, %v; want the source unchanged", got, err)
	}
}

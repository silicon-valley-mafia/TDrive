package file

import (
	"net/url"
	"testing"
)

func TestCloudShareDirectURL(t *testing.T) {
	cases := []struct {
		raw, want, provider string
	}{
		{"https://drive.google.com/file/d/1AbCdEfGhIjKlMnOp/view?usp=sharing", "https://drive.usercontent.google.com/download?confirm=t&export=download&id=1AbCdEfGhIjKlMnOp", CloudShareGoogleDrive},
		{"https://drive.google.com/open?id=1AbCdEfGhIjKlMnOp", "https://drive.usercontent.google.com/download?confirm=t&export=download&id=1AbCdEfGhIjKlMnOp", CloudShareGoogleDrive},
		{"https://drive.google.com/uc?id=1AbCdEfGhIjKlMnOp&export=download", "https://drive.usercontent.google.com/download?confirm=t&export=download&id=1AbCdEfGhIjKlMnOp", CloudShareGoogleDrive},
		{"https://drive.google.com/a/example.org/file/d/1AbCdEfGhIjKlMnOp/view", "https://drive.usercontent.google.com/download?confirm=t&export=download&id=1AbCdEfGhIjKlMnOp", CloudShareGoogleDrive},
		{"https://drive.google.com/file/d/1AbCdEfGhIjKlMnOp/view?resourcekey=0-abcDEF123456", "https://drive.usercontent.google.com/download?confirm=t&export=download&id=1AbCdEfGhIjKlMnOp&resourcekey=0-abcDEF123456", CloudShareGoogleDrive},
		{"https://docs.google.com/document/d/1AbCdEfGhIjKlMnOp/edit", "https://docs.google.com/document/d/1AbCdEfGhIjKlMnOp/export?format=docx", CloudShareGoogleDocs},
		{"https://docs.google.com/spreadsheets/d/1AbCdEfGhIjKlMnOp/edit#gid=0", "https://docs.google.com/spreadsheets/d/1AbCdEfGhIjKlMnOp/export?format=xlsx", CloudShareGoogleDocs},
		{"https://docs.google.com/presentation/d/1AbCdEfGhIjKlMnOp/edit", "https://docs.google.com/presentation/d/1AbCdEfGhIjKlMnOp/export/pptx", CloudShareGoogleDocs},
		{"https://www.dropbox.com/s/abc123/report.pdf?dl=0", "https://www.dropbox.com/s/abc123/report.pdf?dl=1", CloudShareDropbox},
		{"https://dropbox.com/scl/fi/xyz/movie.mp4?rlkey=k1&dl=0", "https://www.dropbox.com/scl/fi/xyz/movie.mp4?dl=1&rlkey=k1", CloudShareDropbox},
		{"https://1drv.ms/u/s!AbCdEf", "https://api.onedrive.com/v1.0/shares/u!aHR0cHM6Ly8xZHJ2Lm1zL3UvcyFBYkNkRWY/root/content", CloudShareOneDrive},
		{"https://contoso.sharepoint.com/:x:/g/personal/a_b/EabC?e=xyz", "https://contoso.sharepoint.com/:x:/g/personal/a_b/EabC?download=1&e=xyz", CloudShareOneDrive},
	}
	for _, tc := range cases {
		source, err := url.Parse(tc.raw)
		if err != nil {
			t.Fatal(err)
		}
		direct, provider, ok := cloudShareDirectURL(source)
		if !ok || direct.String() != tc.want || provider != tc.provider {
			t.Errorf("cloudShareDirectURL(%q) = %v, %q, %v; want %q, %q", tc.raw, direct, provider, ok, tc.want, tc.provider)
			continue
		}
		if !validDirectURL(direct) {
			t.Errorf("rewritten URL %q fails the direct URL policy", direct)
		}
	}
	for _, raw := range []string{
		"https://drive.google.com/drive/folders/1AbCdEfGhIjKlMnOp",
		"https://drive.google.com/file/d/short/view",
		"https://drive.google.com/open?id=../../etc",
		"https://docs.google.com/forms/d/1AbCdEfGhIjKlMnOp/viewform",
		"https://www.dropbox.com/home",
		"https://onedrive.live.com/about/en-us/",
		"https://example.com/file/d/1AbCdEfGhIjKlMnOp/view",
		"https://evil.sharepoint.com.example/:x:/g/x",
	} {
		source, _ := url.Parse(raw)
		if direct, _, ok := cloudShareDirectURL(source); ok {
			t.Errorf("cloudShareDirectURL(%q) rewrote to %v, want untouched", raw, direct)
		}
	}
}

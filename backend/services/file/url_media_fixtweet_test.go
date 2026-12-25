package file

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const sampleFixTweetPhotoOnly = `{
  "code": 200,
  "message": "OK",
  "tweet": {
    "id": "440322224407314432",
    "text": "If only Bradley's arm was longer. Best photo ever. #oscars",
    "author": {"screen_name": "TheEllenShow"},
    "media": {
      "all": [{"type": "photo", "id": "440322224092745728", "url": "https://pbs.twimg.com/media/BhxWutnCEAAtEQ6.jpg?name=orig", "width": 1920, "height": 1080}],
      "photos": [{"type": "photo", "id": "440322224092745728", "url": "https://pbs.twimg.com/media/BhxWutnCEAAtEQ6.jpg?name=orig", "width": 1920, "height": 1080}]
    }
  }
}`

// sampleFixTweetMixed is the FixTweet form of sampleXSyndication.
const sampleFixTweetMixed = `{
  "code": 200,
  "message": "OK",
  "tweet": {
    "id": "1866500000000000000",
    "text": "A clip and a photo",
    "author": {"screen_name": "tdrive_test"},
    "media": {
      "all": [
        {
          "type": "video", "id": "111", "url": "https://video.twimg.com/amplify_video/111/vid/avc1/720x898/high.mp4?tag=14",
          "width": 720, "height": 898, "duration": 12.5, "format": "video/mp4",
          "variants": [
            {"content_type": "application/x-mpegURL", "url": "https://video.twimg.com/amplify_video/111/pl/list.m3u8"},
            {"bitrate": 632000, "content_type": "video/mp4", "url": "https://video.twimg.com/amplify_video/111/vid/avc1/320x398/low.mp4"},
            {"bitrate": 2176000, "content_type": "video/mp4", "url": "https://video.twimg.com/amplify_video/111/vid/avc1/720x898/high.mp4?tag=14"},
            {"bitrate": 950000, "content_type": "video/mp4", "url": "https://evil.example/vid/avc1/480x598/mid.mp4"}
          ]
        },
        {"type": "photo", "id": "222", "url": "https://pbs.twimg.com/media/ABCDEF.jpg?name=orig", "width": 1200, "height": 800}
      ]
    }
  }
}`

func TestParseXFixTweetImportsPhotoOnlyPosts(t *testing.T) {
	media, err := parseXFixTweet([]byte(sampleFixTweetPhotoOnly), "440322224407314432")
	if err != nil {
		t.Fatalf("parseXFixTweet: %v", err)
	}
	if len(media) != 1 {
		t.Fatalf("media = %d items, want 1 (photos listed in both all and photos must not repeat)", len(media))
	}
	photo := media[0]
	if photo.Kind != "image" || photo.ID != "x-440322224092745728" || photo.Name != "TheEllenShow-440322224407314432.jpg" {
		t.Fatalf("photo item = %+v", photo)
	}
	if len(photo.Variants) != 1 || photo.DefaultVariant != "orig" || photo.Variants[0].Owner != URLImportOwnerGoHTTP {
		t.Fatalf("photo variants = %+v", photo.Variants)
	}
	direct := photo.Variants[0].directURL
	if !strings.HasPrefix(direct, "https://pbs.twimg.com/media/BhxWutnCEAAtEQ6.jpg?") || strings.Count(direct, "name=") != 1 || !strings.Contains(direct, "name=orig") {
		t.Fatalf("photo URL = %q, want the original-size twimg URL", direct)
	}
	if photo.Width != 1920 || photo.Height != 1080 {
		t.Fatalf("photo size = %dx%d", photo.Width, photo.Height)
	}
}

func TestParseXFixTweetMatchesSyndicationForMixedPosts(t *testing.T) {
	want, err := parseXSyndication([]byte(sampleXSyndication), "1866500000000000000")
	if err != nil {
		t.Fatal(err)
	}
	got, err := parseXFixTweet([]byte(sampleFixTweetMixed), "1866500000000000000")
	if err != nil {
		t.Fatalf("parseXFixTweet: %v", err)
	}
	if len(got) != len(want) {
		t.Fatalf("media = %d items, want %d", len(got), len(want))
	}
	for index := range want {
		w, g := want[index], got[index]
		if g.ID != w.ID || g.Kind != w.Kind || g.Name != w.Name || g.DefaultVariant != w.DefaultVariant || g.DurationSeconds != w.DurationSeconds {
			t.Fatalf("item %d = %+v, want %+v", index, g, w)
		}
		if len(g.Variants) != len(w.Variants) {
			t.Fatalf("item %d variants = %+v, want %+v", index, g.Variants, w.Variants)
		}
		for v := range w.Variants {
			if g.Variants[v].ID != w.Variants[v].ID || g.Variants[v].directURL != w.Variants[v].directURL {
				t.Fatalf("item %d variant %d = %+v, want %+v", index, v, g.Variants[v], w.Variants[v])
			}
		}
	}
}

func TestParseXFixTweetUsesTheVideoURLWithoutVariants(t *testing.T) {
	body := `{"code":200,"tweet":{"id":"5","author":{"screen_name":"a"},"media":{"videos":[{"type":"gif","id":"9","url":"https://video.twimg.com/tweet_video/abc.mp4","width":480,"height":270}]}}}`
	media, err := parseXFixTweet([]byte(body), "5")
	if err != nil {
		t.Fatalf("parseXFixTweet: %v", err)
	}
	if len(media) != 1 || media[0].Kind != "video" || len(media[0].Variants) != 1 || !strings.HasPrefix(media[0].Variants[0].directURL, "https://video.twimg.com/") {
		t.Fatalf("media = %+v, want one MP4 from the GIF URL", media)
	}
}

func TestParseXFixTweetReportsMissingPostsAsUnavailable(t *testing.T) {
	for _, body := range []string{`{"code":404,"message":"NOT_FOUND"}`, `{"code":401,"message":"PRIVATE_TWEET"}`} {
		if _, err := parseXFixTweet([]byte(body), "1"); !errors.Is(err, ErrURLMediaUnavailable) {
			t.Fatalf("%s: error = %v, want ErrURLMediaUnavailable", body, err)
		}
	}
	if _, err := parseXFixTweet([]byte(`{"code":200,"tweet":{"id":"1","text":"words only"}}`), "1"); err == nil || errors.Is(err, ErrURLMediaUnavailable) {
		t.Fatalf("text-only post error = %v, want a no-media error", err)
	}
}

func TestResolvePlatformFallsBackToFixTweetForPhotoPosts(t *testing.T) {
	var syndicationUserAgent, fixTweetPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/tweet-result"):
			syndicationUserAgent = r.Header.Get("User-Agent")
			http.Error(w, "forbidden", http.StatusForbidden)
		case strings.HasPrefix(r.URL.Path, "/status/"):
			fixTweetPath = r.URL.Path
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, sampleFixTweetPhotoOnly)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	d := testURLDownloader()
	d.dialOverride = localURLDialer(t, server.Listener)
	d.syndicationEndpoint = testServerURL(t, server, "syndication.test") + "/tweet-result"
	d.fixTweetEndpoint = testServerURL(t, server, "fixtweet.test") + "/status/"
	pageURL := "https://x.com/TheEllenShow/status/440322224407314432/photo/1"
	page, err := d.ResolvePlatform(context.Background(), pageURL)
	if err != nil {
		t.Fatalf("ResolvePlatform: %v", err)
	}
	if page.Resolver != urlImportResolverXFixTweet || len(page.Media) != 1 || page.Media[0].Kind != "image" {
		t.Fatalf("page = %+v, want one image from FixTweet", page)
	}
	if fixTweetPath != "/status/440322224407314432" {
		t.Fatalf("FixTweet path = %q", fixTweetPath)
	}
	if !strings.HasPrefix(syndicationUserAgent, "Mozilla/5.0") {
		t.Fatalf("syndication User-Agent = %q, want a browser-style agent", syndicationUserAgent)
	}

	preflight := d.Resolve(context.Background(), pageURL)
	if preflight.State != URLImportPreflightPlatform || len(preflight.Media) != 1 || preflight.Media[0].Kind != "image" {
		t.Fatalf("preflight = %+v, want a platform row with the photo", preflight)
	}
}

func TestResolvePlatformReportsUnavailableWhenBothXEndpointsSayGone(t *testing.T) {
	resetURLToolCache()
	t.Cleanup(resetURLToolCache)
	t.Setenv("TDRIVE_YTDLP_PATH", "/definitely/missing/yt-dlp")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/tweet-result") {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"code":404,"message":"NOT_FOUND"}`)
	}))
	defer server.Close()

	d := testURLDownloader()
	d.dialOverride = localURLDialer(t, server.Listener)
	d.syndicationEndpoint = testServerURL(t, server, "syndication.test") + "/tweet-result"
	d.fixTweetEndpoint = testServerURL(t, server, "fixtweet.test") + "/status/"
	d.vxTwitterEndpoint = testServerURL(t, server, "vxtwitter.test") + "/i/status/"
	if _, err := d.ResolvePlatform(context.Background(), "https://x.com/a/status/1866500000000000001"); !errors.Is(err, ErrURLMediaUnavailable) {
		t.Fatalf("error = %v, want ErrURLMediaUnavailable when FixTweet says the post is gone and yt-dlp is missing", err)
	}
}

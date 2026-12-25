package file

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestPlatformURLKindRecognizesXAndYouTube(t *testing.T) {
	cases := []struct {
		raw      string
		platform string
		status   string
	}{
		{"https://x.com/someone/status/1866500000000000000", urlImportPlatformX, "1866500000000000000"},
		{"https://twitter.com/someone/status/1866500000000000000/video/1", urlImportPlatformX, "1866500000000000000"},
		{"https://mobile.twitter.com/i/web/status/1866500000000000000", urlImportPlatformX, "1866500000000000000"},
		{"https://x.com/someone", "", ""},
		{"https://www.youtube.com/watch?v=dQw4w9WgXcQ", urlImportPlatformYouTube, ""},
		{"https://youtube.com/shorts/abcdefghijk", urlImportPlatformYouTube, ""},
		{"https://youtu.be/dQw4w9WgXcQ", urlImportPlatformYouTube, ""},
		{"https://www.youtube.com/@channel", "", ""},
		{"https://video.twimg.com/amplify_video/1/vid/avc1/720x898/a.mp4", "", ""},
		{"https://example.com/file.mp4", "", ""},
	}
	for _, tc := range cases {
		parsed, err := url.Parse(tc.raw)
		if err != nil {
			t.Fatal(err)
		}
		platform, status := platformURLKind(parsed)
		if platform != tc.platform || status != tc.status {
			t.Errorf("platformURLKind(%q) = %q, %q; want %q, %q", tc.raw, platform, status, tc.platform, tc.status)
		}
	}
}

func TestFormatJSRadixMatchesNumberToString(t *testing.T) {
	cases := map[float64]string{
		0.5:  "0.i",
		0.25: "0.9",
		35:   "z",
		36:   "10",
		1295: "zz",
		36.5: "10.i",
	}
	for value, want := range cases {
		if got := formatJSRadix(value, 36); got != want {
			t.Errorf("formatJSRadix(%v) = %q, want %q", value, got, want)
		}
	}
}

func TestXSyndicationTokenIsCompactBase36(t *testing.T) {
	token := xSyndicationToken("1866500000000000000")
	if token == "" || token == "0" {
		t.Fatalf("token = %q, want a non-empty token", token)
	}
	for _, r := range token {
		if r == '0' || r == '.' || !(r >= '1' && r <= '9' || r >= 'a' && r <= 'z') {
			t.Fatalf("token %q contains %q; want base-36 digits without zeros or points", token, r)
		}
	}
	if again := xSyndicationToken("1866500000000000000"); again != token {
		t.Fatalf("token is not deterministic: %q then %q", token, again)
	}
}

const sampleXSyndication = `{
  "__typename": "Tweet",
  "id_str": "1866500000000000000",
  "text": "A clip and a photo",
  "user": {"screen_name": "tdrive_test"},
  "mediaDetails": [
    {
      "type": "video",
      "id_str": "111",
      "original_info": {"width": 720, "height": 898},
      "video_info": {
        "duration_millis": 12500,
        "variants": [
          {"content_type": "application/x-mpegURL", "url": "https://video.twimg.com/amplify_video/111/pl/list.m3u8"},
          {"bitrate": 632000, "content_type": "video/mp4", "url": "https://video.twimg.com/amplify_video/111/vid/avc1/320x398/low.mp4"},
          {"bitrate": 2176000, "content_type": "video/mp4", "url": "https://video.twimg.com/amplify_video/111/vid/avc1/720x898/high.mp4?tag=14"},
          {"bitrate": 950000, "content_type": "video/mp4", "url": "https://evil.example/vid/avc1/480x598/mid.mp4"}
        ]
      }
    },
    {
      "type": "photo",
      "id_str": "222",
      "media_url_https": "https://pbs.twimg.com/media/ABCDEF.jpg",
      "original_info": {"width": 1200, "height": 800}
    }
  ]
}`

func TestParseXSyndicationNormalizesVideosAndPhotos(t *testing.T) {
	media, err := parseXSyndication([]byte(sampleXSyndication), "1866500000000000000")
	if err != nil {
		t.Fatalf("parseXSyndication: %v", err)
	}
	if len(media) != 2 {
		t.Fatalf("media = %d items, want 2", len(media))
	}
	video := media[0]
	if video.Kind != "video" || video.Name != "tdrive_test-1866500000000000000-1.mp4" || video.DurationSeconds != 12.5 {
		t.Fatalf("video item = %+v", video)
	}
	if len(video.Variants) != 2 {
		t.Fatalf("video variants = %+v, want the two twimg MP4 variants only", video.Variants)
	}
	if video.Variants[0].Bitrate != 2176000 || video.Variants[0].Height != 898 || !strings.HasPrefix(video.Variants[0].Label, "720p") {
		t.Fatalf("best variant = %+v, want 720p at 2176 kbps first", video.Variants[0])
	}
	if video.DefaultVariant != video.Variants[0].ID || video.Variants[0].Owner != URLImportOwnerGoHTTP {
		t.Fatalf("default variant = %q owner %q", video.DefaultVariant, video.Variants[0].Owner)
	}
	photo := media[1]
	if photo.Kind != "image" || len(photo.Variants) != 1 || !strings.Contains(photo.Variants[0].directURL, "name=orig") || photo.Name != "tdrive_test-1866500000000000000-2.jpg" {
		t.Fatalf("photo item = %+v", photo)
	}
}

func TestParseXSyndicationReportsTombstonesAsUnavailable(t *testing.T) {
	_, err := parseXSyndication([]byte(`{"__typename":"TweetTombstone"}`), "1")
	if !errors.Is(err, ErrURLMediaUnavailable) {
		t.Fatalf("error = %v, want ErrURLMediaUnavailable", err)
	}
}

func sampleYTDLPInfo() *ytdlpInfo {
	return &ytdlpInfo{
		ID:       "dQw4w9WgXcQ",
		Title:    "A sample video",
		Duration: 212,
		Formats: []ytdlpFormat{
			{FormatID: "18", Ext: "mp4", VCodec: "avc1.42001E", ACodec: "mp4a.40.2", Width: 640, Height: 360, TBR: 500, Filesize: 10_000_000},
			{FormatID: "137", Ext: "mp4", VCodec: "avc1.640028", ACodec: "none", Width: 1920, Height: 1080, TBR: 4000, Filesize: 100_000_000},
			{FormatID: "248", Ext: "webm", VCodec: "vp9", ACodec: "none", Width: 1920, Height: 1080, TBR: 3000},
			{FormatID: "140", Ext: "m4a", VCodec: "none", ACodec: "mp4a.40.2", ABR: 129, Filesize: 3_000_000},
			{FormatID: "251", Ext: "webm", VCodec: "none", ACodec: "opus", ABR: 160},
			{FormatID: "sb0", Ext: "mhtml", VCodec: "none", ACodec: "none", Protocol: "mhtml"},
			{FormatID: "drm", Ext: "mp4", VCodec: "avc1", ACodec: "mp4a", Height: 2160, TBR: 9000, HasDRM: true},
		},
	}
}

func TestNormalizeYTDLPInfoOffersRealVariantsAndMarksMergeAvailability(t *testing.T) {
	media, err := normalizeYTDLPInfo(sampleYTDLPInfo(), false)
	if err != nil {
		t.Fatalf("normalizeYTDLPInfo: %v", err)
	}
	if len(media) != 1 {
		t.Fatalf("media = %d, want 1", len(media))
	}
	item := media[0]
	var merged, muxed, audio *URLImportVariant
	for index := range item.Variants {
		variant := &item.Variants[index]
		switch {
		case variant.RequiresProcessing:
			merged = variant
		case variant.AudioOnly && audio == nil:
			audio = variant
		case !variant.AudioOnly:
			muxed = variant
		}
		if variant.Height == 2160 {
			t.Fatalf("DRM format was offered: %+v", variant)
		}
	}
	if merged == nil || merged.formatSpec != "137+140" || merged.Container != "mp4" || merged.Available || merged.Size != 103_000_000 {
		t.Fatalf("merged variant = %+v, want unavailable 137+140 mp4 without FFmpeg", merged)
	}
	if muxed == nil || muxed.formatSpec != "18" || !muxed.Available {
		t.Fatalf("muxed variant = %+v, want available format 18", muxed)
	}
	if audio == nil || audio.formatSpec != "140" || audio.Container != "m4a" {
		t.Fatalf("audio variant = %+v, want m4a format 140 first", audio)
	}
	if item.DefaultVariant != muxed.ID {
		t.Fatalf("default = %q, want the muxed variant when FFmpeg is missing", item.DefaultVariant)
	}

	withFFmpeg, err := normalizeYTDLPInfo(sampleYTDLPInfo(), true)
	if err != nil {
		t.Fatal(err)
	}
	if withFFmpeg[0].DefaultVariant != "f-137_140" {
		t.Fatalf("default with FFmpeg = %q, want merged 1080p", withFFmpeg[0].DefaultVariant)
	}
}

func TestNormalizeYTDLPInfoExpandsMultiVideoPosts(t *testing.T) {
	first := sampleYTDLPInfo()
	second := sampleYTDLPInfo()
	second.ID = "second"
	info := &ytdlpInfo{Type: "playlist", ID: "post", Entries: []*ytdlpInfo{first, nil, second}}
	media, err := normalizeYTDLPInfo(info, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(media) != 2 || media[0].playlistIndex != 1 || media[1].playlistIndex != 3 || media[0].ID == media[1].ID {
		t.Fatalf("media = %+v, want two items with playlist indexes 1 and 3", media)
	}
}

func TestNormalizeYTDLPInfoRejectsLiveStreams(t *testing.T) {
	info := sampleYTDLPInfo()
	info.LiveStatus = "is_live"
	if _, err := normalizeYTDLPInfo(info, true); !errors.Is(err, ErrURLMediaUnavailable) {
		t.Fatalf("error = %v, want unavailable for a live stream", err)
	}
}

func TestFindVariantUsesDefaultForBest(t *testing.T) {
	media, _ := normalizeYTDLPInfo(sampleYTDLPInfo(), true)
	item, variant, err := findVariant(media, media[0].ID, URLImportVariantBest)
	if err != nil || item.ID != media[0].ID || variant.ID != media[0].DefaultVariant {
		t.Fatalf("findVariant best = %q, %v", variant.ID, err)
	}
	if _, _, err := findVariant(media, media[0].ID, "missing"); !errors.Is(err, ErrURLMediaNotFound) {
		t.Fatalf("missing variant error = %v", err)
	}
	if _, _, err := findVariant(media, "other", ""); !errors.Is(err, ErrURLMediaNotFound) {
		t.Fatalf("missing media error = %v", err)
	}
}

func TestNormalizeYTDLPInfoAcceptsFormatsWithUnreportedCodecs(t *testing.T) {
	info := &ytdlpInfo{ID: "1585341984679469056", Title: "clip", Formats: []ytdlpFormat{
		{FormatID: "hls-256", Ext: "mp4", Width: 480, Height: 270, TBR: 256, Protocol: "m3u8_native"},
		{FormatID: "http-2176", Ext: "mp4", Width: 1280, Height: 720, TBR: 2176, Protocol: "https"},
		{FormatID: "http-10368", Ext: "mp4", Width: 1920, Height: 1080, TBR: 10368, Protocol: "https"},
	}}
	media, err := normalizeYTDLPInfo(info, false)
	if err != nil {
		t.Fatalf("normalizeYTDLPInfo: %v", err)
	}
	variants := media[0].Variants
	if len(variants) != 3 || variants[0].formatSpec != "http-10368" || variants[0].RequiresProcessing || !variants[0].Available || variants[0].AudioOnly {
		t.Fatalf("variants = %+v, want three muxed MP4 heights led by 1080p", variants)
	}
}

func TestClassifyYTDLPErrorGivesSpecificReasons(t *testing.T) {
	cases := map[string]string{
		"ERROR: [youtube] abc: Sign in to confirm you’re not a bot. This helps protect our community.": "not a bot",
		"ERROR: [youtube] abc: Private video. Sign in if you've been granted access":                   "private",
		"ERROR: [youtube] abc: Join this channel to get access to members-only content":                "members only",
		"ERROR: [twitter] 1: No video could be found in this tweet":                                    "No downloadable media",
	}
	for stderr, want := range cases {
		err := classifyYTDLPError([]byte(stderr))
		if !errors.Is(err, ErrURLMediaUnavailable) {
			t.Fatalf("%q: error = %v, want unavailable", stderr, err)
		}
		if message := urlMediaUnavailableMessage(err); !strings.Contains(message, want) {
			t.Fatalf("%q: message = %q, want it to mention %q", stderr, message, want)
		}
	}
	if message := urlMediaUnavailableMessage(ErrURLMediaUnavailable); message != urlMediaUnavailableDefault {
		t.Fatalf("default message = %q", message)
	}
}

func TestClassifyYTDLPErrorRecognizesUnavailablePosts(t *testing.T) {
	if err := classifyYTDLPError([]byte("ERROR: [youtube] abc: Private video. Sign in if you've been granted access")); !errors.Is(err, ErrURLMediaUnavailable) {
		t.Fatalf("private video error = %v", err)
	}
	if err := classifyYTDLPError([]byte("ERROR: Unsupported URL: https://example.com/page?token=secret")); !errors.Is(err, ErrURLDownloadNotDirectFile) {
		t.Fatalf("unsupported URL error = %v", err)
	}
	err := classifyYTDLPError([]byte("ERROR: something odd at https://cdn.example/v.mp4?sig=SECRET"))
	if err == nil || strings.Contains(err.Error(), "SECRET") {
		t.Fatalf("error %v leaked a signed query", err)
	}
}

func TestResolvePlatformUsesSyndicationForXPosts(t *testing.T) {
	var gotQuery url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, sampleXSyndication)
	}))
	defer server.Close()

	d := testURLDownloader()
	d.dialOverride = localURLDialer(t, server.Listener)
	d.syndicationEndpoint = testServerURL(t, server, "syndication.test") + "/tweet-result"
	page, err := d.ResolvePlatform(context.Background(), "https://x.com/tdrive_test/status/1866500000000000000")
	if err != nil {
		t.Fatalf("ResolvePlatform: %v", err)
	}
	if page.Resolver != urlImportResolverXSyndic || page.Platform != urlImportPlatformX || len(page.Media) != 2 {
		t.Fatalf("page = %+v", page)
	}
	if gotQuery.Get("id") != "1866500000000000000" || gotQuery.Get("token") == "" {
		t.Fatalf("syndication query = %v", gotQuery)
	}

	preflight := d.Resolve(context.Background(), "https://x.com/tdrive_test/status/1866500000000000000")
	if preflight.State != URLImportPreflightPlatform || len(preflight.Media) != 2 || preflight.Platform != urlImportPlatformX {
		t.Fatalf("preflight = %+v, want platform state with two media items", preflight)
	}
}

func TestResolvePlatformReportsMissingYTDLP(t *testing.T) {
	resetURLToolCache()
	t.Cleanup(resetURLToolCache)
	t.Setenv("TDRIVE_YTDLP_PATH", "/definitely/missing/yt-dlp")
	d := testURLDownloader()
	d.DisableSyndication = true
	result := d.Resolve(context.Background(), "https://www.youtube.com/watch?v=dQw4w9WgXcQ")
	if result.State != URLImportPreflightToolMissing || result.Platform != urlImportPlatformYouTube || result.Message == "" {
		t.Fatalf("preflight = %+v, want tool-missing with a message", result)
	}
}

func startTestEgressProxy(t *testing.T, d *URLDownloader) *urlEgressProxy {
	t.Helper()
	proxy, err := d.startEgressProxy(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = proxy.Close() })
	return proxy
}

func TestEgressProxyRequiresItsCredential(t *testing.T) {
	d := testURLDownloader()
	proxy := startTestEgressProxy(t, d)
	conn, err := net.Dial("tcp", proxy.Address())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_, _ = io.WriteString(conn, "CONNECT example.com:443 HTTP/1.1\r\nHost: example.com:443\r\n\r\n")
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	buffer := make([]byte, 64)
	n, _ := conn.Read(buffer)
	if !strings.Contains(string(buffer[:n]), "407") {
		t.Fatalf("unauthenticated CONNECT response = %q, want 407", buffer[:n])
	}
}

func proxyConnect(t *testing.T, proxy *urlEgressProxy, target string) string {
	t.Helper()
	conn, err := net.Dial("tcp", proxy.Address())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	auth := base64.StdEncoding.EncodeToString([]byte(proxy.user + ":" + proxy.password))
	_, _ = io.WriteString(conn, "CONNECT "+target+" HTTP/1.1\r\nHost: "+target+"\r\nProxy-Authorization: Basic "+auth+"\r\n\r\n")
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	buffer := make([]byte, 128)
	n, _ := conn.Read(buffer)
	return string(buffer[:n])
}

func TestEgressProxyBlocksPrivateDestinationsForTools(t *testing.T) {
	d := testURLDownloader()
	d.Resolver = urlTestResolver{byHost: map[string][]netip.Addr{
		"internal.test": {netip.MustParseAddr("10.0.0.5")},
	}, ips: []netip.Addr{netip.MustParseAddr("8.8.8.8")}}
	dialed := false
	d.dialOverride = func(context.Context, string, string) (net.Conn, error) {
		dialed = true
		return nil, errors.New("should not dial")
	}
	proxy := startTestEgressProxy(t, d)
	for _, target := range []string{"internal.test:443", "127.0.0.1:22", "169.254.169.254:80", "[::1]:443"} {
		if response := proxyConnect(t, proxy, target); !strings.Contains(response, "403") {
			t.Fatalf("CONNECT %s response = %q, want 403", target, response)
		}
	}
	if dialed {
		t.Fatal("proxy dialled a blocked destination")
	}
	if !proxy.policyBlocked() {
		t.Fatal("proxy did not record its policy refusals")
	}
}

func TestClassifyYTDLPErrorDoesNotMislabelSiteErrors(t *testing.T) {
	// A site's own 403 is not a TDrive policy block (the proxy reports those).
	if err := classifyYTDLPError([]byte("ERROR: [generic] Unable to download webpage: HTTP Error 403: Forbidden")); errors.Is(err, ErrURLDownloadBlocked) || errors.Is(err, ErrURLMediaUnavailable) {
		t.Fatalf("site 403 error = %v, want a plain read failure", err)
	}
	if err := classifyYTDLPError([]byte("ERROR: [generic] the catalog in 2024 moved")); errors.Is(err, ErrURLMediaUnavailable) {
		t.Fatalf("'catalog in' was classified as sign-in: %v", err)
	}
	err := classifyYTDLPError([]byte("ERROR: [youtube] abc: Requested format is not available. Use --list-formats"))
	if err == nil || errors.Is(err, ErrURLMediaUnavailable) || !strings.Contains(err.Error(), "format") {
		t.Fatalf("format error = %v, want a format-specific failure", err)
	}
	if err := classifyYTDLPError([]byte("ERROR: [youtube] abc: This video is not available")); !errors.Is(err, ErrURLMediaUnavailable) {
		t.Fatalf("unavailable video error = %v", err)
	}
}

func TestToolDiagnosticsStayValidUTF8AndHideCredentials(t *testing.T) {
	line := strings.Repeat("é", 300)
	if got := lastToolErrorLine([]byte(line)); !utf8.ValidString(got) || len(got) > 240 {
		t.Fatalf("diagnostic is %d bytes, valid=%v", len(got), utf8.ValidString(got))
	}
	got := redactURLQueries("Unable to connect to http://tdrive:s3cret@127.0.0.1:4000/x?sig=abc")
	if strings.Contains(got, "s3cret") || strings.Contains(got, "sig=abc") || !strings.Contains(got, "127.0.0.1:4000") {
		t.Fatalf("redacted = %q", got)
	}
}

func TestEgressProxyTunnelsAndForwardsToPublicDestinations(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "hello from "+r.Host)
	}))
	defer server.Close()
	d := testURLDownloader()
	d.dialOverride = localURLDialer(t, server.Listener)
	proxy := startTestEgressProxy(t, d)
	proxyURL, err := url.Parse(proxy.URL())
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL)}, Timeout: 10 * time.Second}
	response, err := client.Get(testServerURL(t, server, "public.test"))
	if err != nil {
		t.Fatalf("forwarded GET: %v", err)
	}
	body, _ := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if response.StatusCode != http.StatusOK || !strings.HasPrefix(string(body), "hello from public.test") {
		t.Fatalf("forwarded response = %d %q", response.StatusCode, body)
	}
	_, port, _ := net.SplitHostPort(server.Listener.Addr().String())
	if reply := proxyConnect(t, proxy, "public.test:"+port); !strings.Contains(reply, "200") {
		t.Fatalf("CONNECT to a public destination = %q, want 200", reply)
	}
}

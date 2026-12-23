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

// Shapes captured from api.vxtwitter.com on 2026-12-23.
const sampleVxTwitterPhoto = `{"hasMedia":true,"media_extended":[{"altText":null,"id_str":"440322224092745728","size":{"height":1080,"width":1920},"thumbnail_url":"https://pbs.twimg.com/media/BhxWutnCEAAtEQ6.jpg","type":"image","url":"https://pbs.twimg.com/media/BhxWutnCEAAtEQ6.jpg"}],"text":"If only Bradley's arm was longer. Best photo ever. #oscars","tweetID":"440322224407314432","user_screen_name":"TheEllenShow"}`

const sampleVxTwitterVideo = `{"hasMedia":true,"media_extended":[{"duration_millis":9301,"id_str":"1585341912877146112","size":{"height":1080,"width":1920},"type":"video","url":"https://video.twimg.com/ext_tw_video/1585341912877146112/pu/vid/1920x1080/aeoVUvTgj4wHShhN.mp4"}],"text":"Entering Twitter HQ","tweetID":"1585341984679469056","user_screen_name":"elonmusk"}`

func TestParseXVxTwitterImportsPhotosLikeTheOtherResolvers(t *testing.T) {
	media, err := parseXVxTwitter([]byte(sampleVxTwitterPhoto), "440322224407314432")
	if err != nil {
		t.Fatalf("parseXVxTwitter: %v", err)
	}
	fix, err := parseXFixTweet([]byte(sampleFixTweetPhotoOnly), "440322224407314432")
	if err != nil {
		t.Fatal(err)
	}
	if len(media) != 1 || media[0].Kind != "image" || media[0].ID != fix[0].ID || media[0].Name != fix[0].Name {
		t.Fatalf("vxTwitter photo = %+v, want the same item as FixTweet %+v", media, fix)
	}
	if direct := media[0].Variants[0].directURL; !strings.Contains(direct, "name=orig") || !strings.HasPrefix(direct, "https://pbs.twimg.com/") {
		t.Fatalf("photo URL = %q, want the original-size twimg URL", direct)
	}
}

func TestParseXVxTwitterImportsVideos(t *testing.T) {
	media, err := parseXVxTwitter([]byte(sampleVxTwitterVideo), "1585341984679469056")
	if err != nil {
		t.Fatalf("parseXVxTwitter: %v", err)
	}
	if len(media) != 1 || media[0].Kind != "video" || media[0].DurationSeconds != 9.301 || len(media[0].Variants) != 1 {
		t.Fatalf("video = %+v", media)
	}
	if variant := media[0].Variants[0]; variant.Height != 1080 || variant.Container != "mp4" || variant.Owner != URLImportOwnerGoHTTP {
		t.Fatalf("video variant = %+v, want a 1080p MP4", variant)
	}
}

func TestClosestXVariantMatchesAcrossResolvers(t *testing.T) {
	vx, err := parseXVxTwitter([]byte(sampleVxTwitterVideo), "1585341984679469056")
	if err != nil {
		t.Fatal(err)
	}
	// A review built from syndication offered "mp4-10368000-1080".
	item, variant, err := closestXVariant(vx, vx[0].ID, "mp4-10368000-1080")
	if err != nil || item.ID != vx[0].ID || variant.Height != 1080 {
		t.Fatalf("closest = %+v %+v %v", item, variant, err)
	}
	if _, variant, err := closestXVariant(vx, vx[0].ID, "mp4-632000-320"); err != nil || variant.ID != vx[0].DefaultVariant {
		t.Fatalf("unmatched height = %+v %v, want the default variant", variant, err)
	}
	if _, _, err := closestXVariant(vx, "x-other", "orig"); !errors.Is(err, ErrURLMediaNotFound) {
		t.Fatalf("other item error = %v", err)
	}
}

func TestResolvePlatformFallsBackToVxTwitter(t *testing.T) {
	var vxPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/tweet-result"):
			http.Error(w, "forbidden", http.StatusForbidden)
		case strings.HasPrefix(r.URL.Path, "/status/"):
			http.Error(w, "busy", http.StatusServiceUnavailable)
		case strings.HasPrefix(r.URL.Path, "/i/status/"):
			vxPath = r.URL.Path
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, sampleVxTwitterPhoto)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	d := testURLDownloader()
	d.dialOverride = localURLDialer(t, server.Listener)
	d.syndicationEndpoint = testServerURL(t, server, "syndication.test") + "/tweet-result"
	d.fixTweetEndpoint = testServerURL(t, server, "fixtweet.test") + "/status/"
	d.vxTwitterEndpoint = testServerURL(t, server, "vxtwitter.test") + "/i/status/"
	page, err := d.ResolvePlatform(context.Background(), "https://x.com/TheEllenShow/status/440322224407314432")
	if err != nil {
		t.Fatalf("ResolvePlatform: %v", err)
	}
	if page.Resolver != urlImportResolverXVxTwitter || len(page.Media) != 1 || page.Media[0].Kind != "image" {
		t.Fatalf("page = %+v, want one image from vxTwitter", page)
	}
	if vxPath != "/i/status/440322224407314432" {
		t.Fatalf("vxTwitter path = %q", vxPath)
	}
}

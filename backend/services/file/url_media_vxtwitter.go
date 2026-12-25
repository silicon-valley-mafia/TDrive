package file

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
)

// vxTwitter (https://github.com/dylanpdx/BetterTwitFix) is a second public,
// open-source mirror of X post data and the third X resolver, used when both
// the syndication endpoint and FixTweet fail. Only the post ID is sent.

const (
	urlImportResolverXVxTwitter = "x-vxtwitter"
	urlVxTwitterEndpointURL     = "https://api.vxtwitter.com/i/status/"
)

type vxTwitterResponse struct {
	TweetID        string           `json:"tweetID"`
	Text           string           `json:"text"`
	UserScreenName string           `json:"user_screen_name"`
	MediaExtended  []vxTwitterMedia `json:"media_extended"`
}

type vxTwitterMedia struct {
	Type           string `json:"type"`
	IDStr          string `json:"id_str"`
	URL            string `json:"url"`
	DurationMillis int64  `json:"duration_millis"`
	Size           struct {
		Width  int `json:"width"`
		Height int `json:"height"`
	} `json:"size"`
}

func (d *URLDownloader) resolveXVxTwitter(ctx context.Context, statusID string) ([]URLImportMedia, error) {
	endpoint := d.vxTwitterEndpoint
	if endpoint == "" {
		endpoint = urlVxTwitterEndpointURL
	}
	requestURL := strings.TrimSuffix(endpoint, "/") + "/" + url.PathEscape(statusID)

	vxCtx, cancel := context.WithTimeout(ctx, urlSyndicationTimeout)
	defer cancel()
	client, closeClient := d.newHTTPClient(durationOr(d.ConnectTimeout, urlDownloadConnectTimeout), durationOr(d.HeaderTimeout, urlDownloadHeaderTimeout))
	defer closeClient()
	request, err := http.NewRequestWithContext(vxCtx, http.MethodGet, requestURL, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "TDrive (+https://github.com/jeetrex17/TDrive)")
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, urlSyndicationMaxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > urlSyndicationMaxBytes {
		return nil, errors.New("vxTwitter response is too large")
	}
	if response.StatusCode == http.StatusNotFound {
		return nil, ErrURLMediaUnavailable
	}
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("vxTwitter returned HTTP %d", response.StatusCode)
	}
	return parseXVxTwitter(body, statusID)
}

// parseXVxTwitter converts a vxTwitter reply into the syndication shape and
// normalizes it with the shared code. vxTwitter lists one MP4 per video, so
// a video has a single variant (the best one vxTwitter picked).
func parseXVxTwitter(body []byte, statusID string) ([]URLImportMedia, error) {
	var reply vxTwitterResponse
	if err := json.Unmarshal(body, &reply); err != nil {
		return nil, fmt.Errorf("vxTwitter response is not valid JSON: %w", err)
	}
	if reply.TweetID == "" && len(reply.MediaExtended) == 0 {
		return nil, ErrURLMediaUnavailable
	}
	tweet := xSyndicationResponse{IDStr: firstNonEmpty(reply.TweetID, statusID), Text: reply.Text}
	tweet.User.ScreenName = reply.UserScreenName
	for _, item := range reply.MediaExtended {
		detail := xSyndicationMedia{IDStr: item.IDStr, MediaKey: item.IDStr}
		detail.OriginalInfo.Width = item.Size.Width
		detail.OriginalInfo.Height = item.Size.Height
		switch item.Type {
		case "image", "photo":
			detail.Type = "photo"
			detail.MediaURLHTTPS = item.URL
		case "video", "gif":
			detail.Type = "video"
			if item.Type == "gif" {
				detail.Type = "animated_gif"
			}
			contentType := ""
			if strings.EqualFold(path.Ext(strings.SplitN(item.URL, "?", 2)[0]), ".mp4") {
				contentType = "video/mp4"
			}
			detail.VideoInfo = &struct {
				DurationMillis int64                      `json:"duration_millis"`
				Variants       []xSyndicationVideoVariant `json:"variants"`
			}{DurationMillis: item.DurationMillis, Variants: []xSyndicationVideoVariant{{ContentType: contentType, URL: item.URL}}}
		default:
			continue
		}
		tweet.MediaDetails = append(tweet.MediaDetails, detail)
	}
	if len(tweet.MediaDetails) == 0 {
		return nil, errors.New("X post has no downloadable media")
	}
	return normalizeXTweet(tweet, statusID)
}

// closestXVariant matches a variant chosen from one X resolver's review
// against another resolver's listing: same media item, then the same height
// (variant IDs are "mp4-<bitrate>-<height>"), then the item's default.
func closestXVariant(media []URLImportMedia, mediaID, variantID string) (URLImportMedia, URLImportVariant, error) {
	for _, item := range media {
		if item.ID != mediaID && !(mediaID == "" && len(media) == 1) {
			continue
		}
		if len(item.Variants) == 0 {
			break
		}
		wantHeight := -1
		if parts := strings.Split(variantID, "-"); len(parts) >= 3 && parts[0] == "mp4" {
			if height, err := strconv.Atoi(parts[2]); err == nil {
				wantHeight = height
			}
		}
		for _, variant := range item.Variants {
			if wantHeight > 0 && variant.Height == wantHeight {
				return item, variant, nil
			}
		}
		for _, variant := range item.Variants {
			if variant.ID == item.DefaultVariant {
				return item, variant, nil
			}
		}
		return item, item.Variants[0], nil
	}
	return URLImportMedia{}, URLImportVariant{}, ErrURLMediaNotFound
}

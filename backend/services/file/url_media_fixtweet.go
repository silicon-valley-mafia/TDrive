package file

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"path"
	"strings"
)

// FixTweet (https://github.com/FxEmbed/FxEmbed) is a public, open-source
// mirror of X's own post data. It is the second X resolver: the syndication
// endpoint is refused on some networks (HTTP 403), and yt-dlp's X extractor
// only returns videos, so without this fallback photo-only posts fail and
// photos in mixed posts are dropped. Only the post ID is sent.

const (
	urlImportResolverXFixTweet = "x-fixtweet"
	urlFixTweetEndpointURL     = "https://api.fxtwitter.com/status/"
)

// xSyndicationVideoVariant names the anonymous variant struct inside
// xSyndicationMedia.VideoInfo so FixTweet replies can be converted into it.
type xSyndicationVideoVariant = struct {
	Bitrate     int64  `json:"bitrate"`
	ContentType string `json:"content_type"`
	URL         string `json:"url"`
}

type fixTweetResponse struct {
	Code    int            `json:"code"`
	Message string         `json:"message"`
	Tweet   *fixTweetTweet `json:"tweet"`
}

type fixTweetTweet struct {
	ID     string `json:"id"`
	Text   string `json:"text"`
	Author struct {
		ScreenName string `json:"screen_name"`
	} `json:"author"`
	Media *struct {
		All    []fixTweetMedia `json:"all"`
		Photos []fixTweetMedia `json:"photos"`
		Videos []fixTweetMedia `json:"videos"`
	} `json:"media"`
}

type fixTweetMedia struct {
	Type     string                     `json:"type"`
	ID       string                     `json:"id"`
	URL      string                     `json:"url"`
	Width    int                        `json:"width"`
	Height   int                        `json:"height"`
	Duration float64                    `json:"duration"`
	Format   string                     `json:"format"`
	Variants []xSyndicationVideoVariant `json:"variants"`
}

func (d *URLDownloader) resolveXFixTweet(ctx context.Context, statusID string) ([]URLImportMedia, error) {
	endpoint := d.fixTweetEndpoint
	if endpoint == "" {
		endpoint = urlFixTweetEndpointURL
	}
	requestURL := strings.TrimSuffix(endpoint, "/") + "/" + url.PathEscape(statusID)

	fixCtx, cancel := context.WithTimeout(ctx, urlSyndicationTimeout)
	defer cancel()
	client, closeClient := d.newHTTPClient(durationOr(d.ConnectTimeout, urlDownloadConnectTimeout), durationOr(d.HeaderTimeout, urlDownloadHeaderTimeout))
	defer closeClient()
	request, err := http.NewRequestWithContext(fixCtx, http.MethodGet, requestURL, nil)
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
		return nil, errors.New("FixTweet response is too large")
	}
	if response.StatusCode == http.StatusNotFound {
		return nil, ErrURLMediaUnavailable
	}
	if response.StatusCode != http.StatusOK {
		// FixTweet reports private and suspended posts with a JSON code.
		var reply fixTweetResponse
		if json.Unmarshal(body, &reply) == nil && (reply.Code == http.StatusNotFound || reply.Code == http.StatusUnauthorized) {
			return nil, ErrURLMediaUnavailable
		}
		return nil, fmt.Errorf("FixTweet returned HTTP %d", response.StatusCode)
	}
	return parseXFixTweet(body, statusID)
}

// parseXFixTweet converts a FixTweet reply into the syndication shape and
// normalizes it with the same code, so media IDs, variant IDs and file names
// match whichever X resolver answers when the import is acquired later.
func parseXFixTweet(body []byte, statusID string) ([]URLImportMedia, error) {
	var reply fixTweetResponse
	if err := json.Unmarshal(body, &reply); err != nil {
		return nil, fmt.Errorf("FixTweet response is not valid JSON: %w", err)
	}
	if reply.Code == http.StatusNotFound || reply.Code == http.StatusUnauthorized || reply.Tweet == nil {
		return nil, ErrURLMediaUnavailable
	}
	tweet := xSyndicationResponse{IDStr: firstNonEmpty(reply.Tweet.ID, statusID), Text: reply.Tweet.Text}
	tweet.User.ScreenName = reply.Tweet.Author.ScreenName
	items := []fixTweetMedia{}
	if reply.Tweet.Media != nil {
		items = reply.Tweet.Media.All
		if len(items) == 0 {
			items = append(append(items, reply.Tweet.Media.Photos...), reply.Tweet.Media.Videos...)
		}
	}
	for _, item := range items {
		detail := xSyndicationMedia{IDStr: item.ID, MediaKey: item.ID}
		detail.OriginalInfo.Width = item.Width
		detail.OriginalInfo.Height = item.Height
		switch item.Type {
		case "photo":
			detail.Type = "photo"
			detail.MediaURLHTTPS = item.URL
		case "video", "gif":
			detail.Type = "video"
			if item.Type == "gif" {
				detail.Type = "animated_gif"
			}
			variants := append([]xSyndicationVideoVariant(nil), item.Variants...)
			if len(variants) == 0 && item.URL != "" {
				contentType := item.Format
				if contentType == "" && strings.EqualFold(path.Ext(strings.SplitN(item.URL, "?", 2)[0]), ".mp4") {
					contentType = "video/mp4"
				}
				variants = append(variants, xSyndicationVideoVariant{ContentType: contentType, URL: item.URL})
			}
			detail.VideoInfo = &struct {
				DurationMillis int64                      `json:"duration_millis"`
				Variants       []xSyndicationVideoVariant `json:"variants"`
			}{DurationMillis: int64(math.Round(item.Duration * 1000)), Variants: variants}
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

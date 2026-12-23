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
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Platform URL resolution (phase 3) turns a media page such as an X post or a
// YouTube video into normalized media items and real format variants without
// downloading or uploading anything. Acquisition later resolves the page
// again and selects the chosen variant, so short-lived signed CDN URLs are
// never stored in the review, Activity or history.

const (
	URLImportOwnerGoHTTP = "go-http"
	URLImportOwnerAria2c = "aria2c"
	URLImportOwnerYTDLP  = "yt-dlp"

	URLImportVariantBest = "best"

	urlMediaResolveTimeout    = 45 * time.Second
	urlMediaMaxItems          = 10
	urlMediaMaxVariants       = 10
	urlSyndicationMaxBytes    = 4 << 20
	urlSyndicationTimeout     = 12 * time.Second
	urlMediaMaxTitleRunes     = 120
	urlImportPlatformX        = "x"
	urlImportPlatformYouTube  = "youtube"
	urlImportPlatformGeneric  = "web"
	urlImportResolverXSyndic  = "x-syndication"
	urlImportResolverYTDLP    = "yt-dlp"
	urlSyndicationEndpointURL = "https://cdn.syndication.twimg.com/tweet-result"
)

// URLImportVariant is one real, selectable format of a media item.
type URLImportVariant struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Container string `json:"container"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	// Size is -1 when the resolver did not report a size.
	Size int64 `json:"size"`
	// Bitrate is in bits per second; 0 when unknown.
	Bitrate   int64 `json:"bitrate"`
	AudioOnly bool  `json:"audio_only"`
	// RequiresProcessing is true when separate video and audio streams must
	// be merged with FFmpeg after acquisition.
	RequiresProcessing bool `json:"requires_processing"`
	// Available is false when a required helper (FFmpeg) is missing.
	Available bool   `json:"available"`
	Owner     string `json:"owner"`

	formatSpec string
	directURL  string
}

// URLImportMedia is one normalized media object on a page or post.
type URLImportMedia struct {
	ID              string             `json:"id"`
	Kind            string             `json:"kind"`
	Title           string             `json:"title"`
	Name            string             `json:"name"`
	DurationSeconds float64            `json:"duration_seconds"`
	Width           int                `json:"width"`
	Height          int                `json:"height"`
	Variants        []URLImportVariant `json:"variants"`
	DefaultVariant  string             `json:"default_variant"`

	playlistIndex int
}

// URLImportResolvedPage is the result of resolving one platform URL.
type URLImportResolvedPage struct {
	Platform string
	Resolver string
	PageURL  string
	Media    []URLImportMedia
	Warnings []string
}

// platformURLKind classifies URLs handled by platform resolvers.
func platformURLKind(u *url.URL) (platform string, statusID string) {
	if u == nil {
		return "", ""
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	host = strings.TrimPrefix(host, "www.")
	host = strings.TrimPrefix(host, "mobile.")
	switch host {
	case "x.com", "twitter.com", "fxtwitter.com", "vxtwitter.com", "fixupx.com":
		if id := xStatusID(u.Path); id != "" {
			return urlImportPlatformX, id
		}
	case "youtube.com", "m.youtube.com", "music.youtube.com", "youtube-nocookie.com":
		path := strings.TrimSuffix(u.Path, "/")
		if path == "/watch" && u.Query().Get("v") != "" {
			return urlImportPlatformYouTube, ""
		}
		if strings.HasPrefix(path, "/shorts/") || strings.HasPrefix(path, "/live/") || strings.HasPrefix(path, "/embed/") {
			return urlImportPlatformYouTube, ""
		}
	case "youtu.be":
		if len(strings.Trim(u.Path, "/")) > 0 {
			return urlImportPlatformYouTube, ""
		}
	}
	return "", ""
}

var xStatusPattern = regexp.MustCompile(`^/(?:[A-Za-z0-9_]{1,30}|i(?:/web)?)/status(?:es)?/([0-9]{5,25})(?:/.*)?$`)

func xStatusID(path string) string {
	match := xStatusPattern.FindStringSubmatch(path)
	if match == nil {
		return ""
	}
	return match[1]
}

// ResolvePlatform resolves a page URL into media items. The X resolver tries
// the public syndication endpoint first (unofficial, best effort, bounded
// by its own timeout), then the public FixTweet mirror (needed for photos
// when syndication is refused, since yt-dlp only returns X videos), then the
// public vxTwitter mirror, and falls back to yt-dlp. Other platforms use yt-dlp.
// FixTweet and vxTwitter are third-party backups that Settings can turn off
// (SetURLImportXBackups).
func (d *URLDownloader) ResolvePlatform(ctx context.Context, rawURL string) (URLImportResolvedPage, error) {
	page := URLImportResolvedPage{PageURL: strings.TrimSpace(rawURL)}
	source, err := url.Parse(page.PageURL)
	if err != nil || !validDirectURL(source) {
		return page, ErrURLDownloadInvalid
	}
	platform, statusID := platformURLKind(source)
	if platform == "" {
		platform = urlImportPlatformGeneric
	}
	page.Platform = platform
	if ctx == nil {
		ctx = context.Background()
	}
	resolveCtx, cancel := context.WithTimeout(ctx, urlMediaResolveTimeout)
	defer cancel()

	var syndicationErr error
	if platform == urlImportPlatformX && statusID != "" && !d.DisableSyndication {
		xResolvers := []struct {
			name    string
			resolve func(context.Context, string) ([]URLImportMedia, error)
			// backup marks the third-party mirrors Settings can turn off.
			backup bool
		}{
			{urlImportResolverXSyndic, d.resolveXSyndication, false},
			{urlImportResolverXFixTweet, d.resolveXFixTweet, true},
			{urlImportResolverXVxTwitter, d.resolveXVxTwitter, true},
		}
		for index, resolver := range xResolvers {
			if resolver.backup && !URLImportXBackupsEnabled() {
				continue
			}
			media, err := resolver.resolve(resolveCtx, statusID)
			if err == nil && len(media) > 0 {
				page.Resolver = resolver.name
				page.Media = media
				return page, nil
			}
			if index == 0 || (errors.Is(err, ErrURLMediaUnavailable) && !errors.Is(syndicationErr, ErrURLMediaUnavailable)) {
				syndicationErr = err
			}
		}
		if errors.Is(syndicationErr, ErrURLMediaUnavailable) {
			// A definitive "not found" from X is still double-checked by
			// yt-dlp when it is installed, since syndication lags edits.
			page.Warnings = append(page.Warnings, "X reported this post as unavailable")
		}
	}

	media, err := d.resolveWithYTDLP(resolveCtx, source, platform)
	if err != nil {
		if errors.Is(err, ErrURLToolMissing) && syndicationErr != nil && errors.Is(syndicationErr, ErrURLMediaUnavailable) {
			return page, ErrURLMediaUnavailable
		}
		return page, err
	}
	page.Resolver = urlImportResolverYTDLP
	page.Media = media
	return page, nil
}

// resolvePlatformPreflight converts ResolvePlatform into a preflight row.
// Nothing is downloaded; the state tells the review what the user can do.
func (d *URLDownloader) resolvePlatformPreflight(ctx context.Context, result URLImportPreflightResult) URLImportPreflightResult {
	page, err := d.ResolvePlatform(ctx, result.URL)
	result.Platform = page.Platform
	result.Size = -1
	switch {
	case err == nil:
		result.State = URLImportPreflightPlatform
		result.Media = page.Media
		result.Name = page.Media[0].Name
		if len(page.Media) == 1 {
			for _, variant := range page.Media[0].Variants {
				if variant.ID == page.Media[0].DefaultVariant {
					result.Size = variant.Size
					result.ContentType = variant.Container
				}
			}
		}
		if len(page.Warnings) > 0 {
			result.Message = page.Warnings[0]
		}
	case errors.Is(err, ErrURLToolMissing):
		result.State = URLImportPreflightToolMissing
		result.Message = "Install yt-dlp to import videos from this site."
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

// ---------------------------------------------------------------------------
// X syndication resolver (unofficial; best effort)

type xSyndicationResponse struct {
	Typename string `json:"__typename"`
	IDStr    string `json:"id_str"`
	Text     string `json:"text"`
	User     struct {
		ScreenName string `json:"screen_name"`
	} `json:"user"`
	MediaDetails []xSyndicationMedia `json:"mediaDetails"`
	Video        *struct {
		Variants []struct {
			Type string `json:"type"`
			Src  string `json:"src"`
		} `json:"variants"`
	} `json:"video"`
}

type xSyndicationMedia struct {
	Type          string `json:"type"`
	MediaURLHTTPS string `json:"media_url_https"`
	IDStr         string `json:"id_str"`
	MediaKey      string `json:"media_key"`
	OriginalInfo  struct {
		Width  int `json:"width"`
		Height int `json:"height"`
	} `json:"original_info"`
	VideoInfo *struct {
		DurationMillis int64 `json:"duration_millis"`
		Variants       []struct {
			Bitrate     int64  `json:"bitrate"`
			ContentType string `json:"content_type"`
			URL         string `json:"url"`
		} `json:"variants"`
	} `json:"video_info"`
}

// xSyndicationToken reproduces the token the public embed widget sends:
// ((id / 1e15) * π) rendered in base 36 with zeros and the point removed.
func xSyndicationToken(id string) string {
	value, err := strconv.ParseFloat(id, 64)
	if err != nil || value <= 0 {
		return "0"
	}
	text := formatJSRadix((value/1e15)*math.Pi, 36)
	text = strings.NewReplacer("0", "", ".", "").Replace(text)
	if text == "" {
		return "0"
	}
	return text
}

// formatJSRadix ports V8's DoubleToRadixCString for positive finite values,
// which is what Number.prototype.toString(radix) returns.
func formatJSRadix(value float64, radix int) string {
	const chars = "0123456789abcdefghijklmnopqrstuvwxyz"
	if value <= 0 || math.IsInf(value, 0) || math.IsNaN(value) {
		return "0"
	}
	integer := math.Floor(value)
	fraction := value - integer
	delta := 0.5 * (math.Nextafter(value, math.Inf(1)) - value)
	if smallest := math.Nextafter(0, 1); delta < smallest {
		delta = smallest
	}
	fractionDigits := []byte{}
	if fraction >= delta {
		for {
			fraction *= float64(radix)
			delta *= float64(radix)
			digit := int(fraction)
			fractionDigits = append(fractionDigits, chars[digit])
			fraction -= float64(digit)
			if fraction > 0.5 || (fraction == 0.5 && digit&1 == 1) {
				if fraction+delta > 1 {
					// Round up, propagating carries into the integer part.
					for {
						last := len(fractionDigits) - 1
						if last < 0 {
							integer++
							break
						}
						c := fractionDigits[last]
						d := strings.IndexByte(chars, c)
						if d+1 < radix {
							fractionDigits[last] = chars[d+1]
							break
						}
						fractionDigits = fractionDigits[:last]
					}
					break
				}
			}
			if fraction < delta {
				break
			}
		}
	}
	integerDigits := []byte{}
	for {
		remainder := math.Mod(integer, float64(radix))
		integerDigits = append([]byte{chars[int(remainder)]}, integerDigits...)
		integer = (integer - remainder) / float64(radix)
		if integer <= 0 {
			break
		}
	}
	if len(fractionDigits) == 0 {
		return string(integerDigits)
	}
	return string(integerDigits) + "." + string(fractionDigits)
}

func (d *URLDownloader) resolveXSyndication(ctx context.Context, statusID string) ([]URLImportMedia, error) {
	endpoint := d.syndicationEndpoint
	if endpoint == "" {
		endpoint = urlSyndicationEndpointURL
	}
	query := url.Values{}
	query.Set("id", statusID)
	query.Set("lang", "en")
	query.Set("token", xSyndicationToken(statusID))
	requestURL := endpoint + "?" + query.Encode()

	syndicationCtx, cancel := context.WithTimeout(ctx, urlSyndicationTimeout)
	defer cancel()
	client, closeClient := d.newHTTPClient(durationOr(d.ConnectTimeout, urlDownloadConnectTimeout), durationOr(d.HeaderTimeout, urlDownloadHeaderTimeout))
	defer closeClient()
	request, err := http.NewRequestWithContext(syndicationCtx, http.MethodGet, requestURL, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/json")
	// The embed widget sends a browser User-Agent and its own Referer; bare
	// Go requests are refused with HTTP 403 on some networks.
	request.Header.Set("User-Agent", "Mozilla/5.0 (compatible; TDrive)")
	request.Header.Set("Referer", "https://platform.twitter.com/")
	request.Header.Set("Origin", "https://platform.twitter.com")
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotFound {
		return nil, ErrURLMediaUnavailable
	}
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("X syndication returned HTTP %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, urlSyndicationMaxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > urlSyndicationMaxBytes {
		return nil, errors.New("X syndication response is too large")
	}
	return parseXSyndication(body, statusID)
}

var xVideoDimensionsPattern = regexp.MustCompile(`/(\d{2,5})x(\d{2,5})/`)

// parseXSyndication normalizes a syndication tweet into media items. Only
// https URLs on twimg.com are accepted as acquisition targets.
func parseXSyndication(body []byte, statusID string) ([]URLImportMedia, error) {
	var tweet xSyndicationResponse
	if err := json.Unmarshal(body, &tweet); err != nil {
		return nil, fmt.Errorf("X syndication response is not valid JSON: %w", err)
	}
	return normalizeXTweet(tweet, statusID)
}

func normalizeXTweet(tweet xSyndicationResponse, statusID string) ([]URLImportMedia, error) {
	if tweet.Typename == "TweetTombstone" || (tweet.IDStr == "" && len(tweet.MediaDetails) == 0) {
		return nil, ErrURLMediaUnavailable
	}
	baseName := "x-" + statusID
	if tweet.User.ScreenName != "" {
		baseName = sanitizeURLDownloadFilename(tweet.User.ScreenName) + "-" + statusID
	}
	title := truncateRunes(strings.TrimSpace(tweet.Text), urlMediaMaxTitleRunes)

	media := []URLImportMedia{}
	for index, detail := range tweet.MediaDetails {
		if len(media) >= urlMediaMaxItems {
			break
		}
		itemID := detail.IDStr
		if itemID == "" {
			itemID = strconv.Itoa(index + 1)
		}
		item := URLImportMedia{
			ID:     "x-" + sanitizeMediaID(itemID),
			Title:  title,
			Width:  detail.OriginalInfo.Width,
			Height: detail.OriginalInfo.Height,
		}
		suffix := ""
		if len(tweet.MediaDetails) > 1 {
			suffix = "-" + strconv.Itoa(index+1)
		}
		switch detail.Type {
		case "photo":
			photoURL, ok := twimgURL(detail.MediaURLHTTPS)
			if !ok {
				continue
			}
			extension := strings.ToLower(pathExtension(photoURL.Path))
			if extension == "" {
				extension = ".jpg"
			}
			original := *photoURL
			q := original.Query()
			q.Set("name", "orig")
			original.RawQuery = q.Encode()
			item.Kind = "image"
			item.Name = baseName + suffix + extension
			item.Variants = []URLImportVariant{{
				ID: "orig", Label: "Original image", Container: strings.TrimPrefix(extension, "."),
				Width: item.Width, Height: item.Height, Size: -1, Available: true,
				Owner: URLImportOwnerGoHTTP, directURL: original.String(),
			}}
		case "video", "animated_gif":
			if detail.VideoInfo == nil {
				continue
			}
			item.Kind = "video"
			item.DurationSeconds = float64(detail.VideoInfo.DurationMillis) / 1000
			item.Name = baseName + suffix + ".mp4"
			variants := []URLImportVariant{}
			for _, variant := range detail.VideoInfo.Variants {
				if !strings.EqualFold(variant.ContentType, "video/mp4") {
					continue
				}
				videoURL, ok := twimgURL(variant.URL)
				if !ok {
					continue
				}
				width, height := 0, 0
				if match := xVideoDimensionsPattern.FindStringSubmatch(videoURL.Path); match != nil {
					width, _ = strconv.Atoi(match[1])
					height, _ = strconv.Atoi(match[2])
				}
				label := "MP4"
				if height > 0 {
					label = fmt.Sprintf("%dp MP4", minPositive(width, height))
				}
				if variant.Bitrate > 0 {
					label += fmt.Sprintf(" · %d kbps", variant.Bitrate/1000)
				}
				variants = append(variants, URLImportVariant{
					ID:    "mp4-" + strconv.FormatInt(variant.Bitrate, 10) + "-" + strconv.Itoa(height),
					Label: label, Container: "mp4", Width: width, Height: height, Size: -1,
					Bitrate: variant.Bitrate, Available: true, Owner: URLImportOwnerGoHTTP,
					directURL: videoURL.String(),
				})
			}
			sort.SliceStable(variants, func(i, j int) bool { return variants[i].Bitrate > variants[j].Bitrate })
			if len(variants) == 0 {
				continue
			}
			if len(variants) > urlMediaMaxVariants {
				variants = variants[:urlMediaMaxVariants]
			}
			item.Variants = dedupeVariantIDs(variants)
		default:
			continue
		}
		item.DefaultVariant = item.Variants[0].ID
		media = append(media, item)
	}
	if len(media) == 0 {
		return nil, errors.New("X post has no downloadable media")
	}
	return media, nil
}

func minPositive(a, b int) int {
	if a <= 0 {
		return b
	}
	if b <= 0 || a < b {
		return a
	}
	return b
}

func twimgURL(raw string) (*url.URL, bool) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Scheme != "https" || parsed.User != nil {
		return nil, false
	}
	host := strings.ToLower(parsed.Hostname())
	if host != "twimg.com" && !strings.HasSuffix(host, ".twimg.com") {
		return nil, false
	}
	return parsed, true
}

func pathExtension(path string) string {
	slash := strings.LastIndexByte(path, '/')
	dot := strings.LastIndexByte(path, '.')
	if dot <= slash || dot < 0 {
		return ""
	}
	extension := path[dot:]
	if len(extension) > 6 {
		return ""
	}
	return extension
}

var mediaIDUnsafe = regexp.MustCompile(`[^A-Za-z0-9_.-]`)

func sanitizeMediaID(id string) string {
	id = mediaIDUnsafe.ReplaceAllString(id, "_")
	if len(id) > 64 {
		id = id[:64]
	}
	if id == "" {
		return "item"
	}
	return id
}

func truncateRunes(text string, limit int) string {
	text = strings.Join(strings.Fields(text), " ")
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit]) + "…"
}

func dedupeVariantIDs(variants []URLImportVariant) []URLImportVariant {
	seen := map[string]int{}
	for index := range variants {
		base := variants[index].ID
		if count := seen[base]; count > 0 {
			variants[index].ID = base + "-" + strconv.Itoa(count+1)
		}
		seen[base]++
	}
	return variants
}

// ---------------------------------------------------------------------------
// yt-dlp resolver

type ytdlpInfo struct {
	Type           string        `json:"_type"`
	ID             string        `json:"id"`
	Title          string        `json:"title"`
	Extractor      string        `json:"extractor_key"`
	WebpageURL     string        `json:"webpage_url"`
	Duration       float64       `json:"duration"`
	Width          int           `json:"width"`
	Height         int           `json:"height"`
	Ext            string        `json:"ext"`
	URL            string        `json:"url"`
	Protocol       string        `json:"protocol"`
	VCodec         string        `json:"vcodec"`
	ACodec         string        `json:"acodec"`
	Filesize       int64         `json:"filesize"`
	FilesizeApprox int64         `json:"filesize_approx"`
	TBR            float64       `json:"tbr"`
	Formats        []ytdlpFormat `json:"formats"`
	Entries        []*ytdlpInfo  `json:"entries"`
	LiveStatus     string        `json:"live_status"`
	Availability   string        `json:"availability"`
}

type ytdlpFormat struct {
	FormatID       string  `json:"format_id"`
	Ext            string  `json:"ext"`
	VCodec         string  `json:"vcodec"`
	ACodec         string  `json:"acodec"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	TBR            float64 `json:"tbr"`
	ABR            float64 `json:"abr"`
	Filesize       int64   `json:"filesize"`
	FilesizeApprox int64   `json:"filesize_approx"`
	Protocol       string  `json:"protocol"`
	FormatNote     string  `json:"format_note"`
	HasDRM         any     `json:"has_drm"`
}

// Some extractors (X progressive MP4s, many generic pages) leave vcodec and
// acodec unset. "none" is the only explicit absence marker; an unset codec on
// a format that looks like video is treated as a muxed stream.
func (f ytdlpFormat) codecsUnknown() bool { return f.VCodec == "" && f.ACodec == "" }
func (f ytdlpFormat) looksLikeVideo() bool {
	if f.Width > 0 || f.Height > 0 {
		return true
	}
	switch f.Ext {
	case "mp4", "m4v", "webm", "mov", "mkv", "flv", "ts":
		return true
	}
	return false
}
func (f ytdlpFormat) hasVideo() bool {
	if f.codecsUnknown() {
		return f.looksLikeVideo()
	}
	return f.VCodec != "" && f.VCodec != "none"
}
func (f ytdlpFormat) hasAudio() bool {
	if f.codecsUnknown() {
		return f.looksLikeVideo() || f.Ext == "m4a" || f.Ext == "mp3" || f.Ext == "opus" || f.Ext == "ogg"
	}
	return f.ACodec != "" && f.ACodec != "none"
}
func (f ytdlpFormat) drm() bool {
	switch value := f.HasDRM.(type) {
	case bool:
		return value
	case string:
		return value != "" && value != "false"
	}
	return false
}
func (f ytdlpFormat) size() int64 {
	if f.Filesize > 0 {
		return f.Filesize
	}
	if f.FilesizeApprox > 0 {
		return f.FilesizeApprox
	}
	return -1
}

func (d *URLDownloader) ytdlpArgs(configPath string, platform string, extra ...string) []string {
	args := []string{
		"--ignore-config",
		"--config-locations", configPath,
		"--no-warnings",
		"--no-colors",
		"--no-cache-dir",
		"--socket-timeout", "20",
		"--retries", "3",
		"--fragment-retries", "3",
	}
	if platform == urlImportPlatformYouTube {
		args = append(args, "--no-playlist")
	} else {
		args = append(args, "--playlist-end", strconv.Itoa(urlMediaMaxItems))
	}
	return append(args, extra...)
}

// withYTDLPSession creates a private working directory, starts the policy
// proxy, writes the yt-dlp configuration (proxy credential included) and
// calls fn. Everything is removed afterwards.
func (d *URLDownloader) withYTDLPSession(ctx context.Context, workParent string, fn func(tool *URLTool, workDir, configPath string) error) error {
	tool, err := FindURLTool(ctx, URLToolYTDLP)
	if err != nil {
		return err
	}
	proxy, err := d.startEgressProxy(ctx)
	if err != nil {
		return fmt.Errorf("start URL import network policy: %w", err)
	}
	defer proxy.Close()
	if workParent == "" {
		workParent = d.toolWorkDir
	}
	workDir, err := makePrivateTempDir(workParent, "tdrive-url-tool-")
	if err != nil {
		return err
	}
	defer removeAllQuiet(workDir)
	configPath, err := writePrivateConfig(workDir, "yt-dlp.conf", "--proxy "+proxy.URL()+"\n")
	if err != nil {
		return err
	}
	err = fn(tool, workDir, configPath)
	// A site's own HTTP 403 and a policy refusal look the same in yt-dlp's
	// stderr; only the proxy knows which one happened.
	if err != nil && proxy.policyBlocked() && ctx.Err() == nil &&
		!errors.Is(err, ErrURLMediaUnavailable) && !errors.Is(err, ErrURLDownloadBlocked) &&
		!errors.Is(err, ErrURLDownloadTooLarge) {
		return fmt.Errorf("%w: the network policy blocked a request", ErrURLDownloadBlocked)
	}
	return err
}

func (d *URLDownloader) resolveWithYTDLP(ctx context.Context, source *url.URL, platform string) ([]URLImportMedia, error) {
	var media []URLImportMedia
	err := d.withYTDLPSession(ctx, "", func(tool *URLTool, workDir, configPath string) error {
		args := d.ytdlpArgs(configPath, platform, "--dump-single-json", "--skip-download", "--", source.String())
		result, runErr := runURLTool(ctx, tool.Path, args, workDir, nil)
		if runErr != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return classifyYTDLPError(result.stderr)
		}
		var info ytdlpInfo
		if err := json.Unmarshal(result.stdout, &info); err != nil {
			return fmt.Errorf("yt-dlp returned unreadable metadata: %w", err)
		}
		_, ffmpegErr := FindURLTool(ctx, URLToolFFmpeg)
		parsed, err := normalizeYTDLPInfo(&info, ffmpegErr == nil)
		if err != nil {
			return err
		}
		media = parsed
		return nil
	})
	return media, err
}

// urlMediaUnavailableError wraps ErrURLMediaUnavailable with the user-facing
// reason, so the review can say why instead of a generic "unavailable".
type urlMediaUnavailableError struct {
	reason string
	detail string
}

func (e *urlMediaUnavailableError) Error() string {
	if e.detail == "" {
		return ErrURLMediaUnavailable.Error()
	}
	return ErrURLMediaUnavailable.Error() + ": " + e.detail
}

func (e *urlMediaUnavailableError) Unwrap() error { return ErrURLMediaUnavailable }

const urlMediaUnavailableDefault = "This post or video is private, deleted or otherwise unavailable."

func urlMediaUnavailableMessage(err error) string {
	var reasoned *urlMediaUnavailableError
	if errors.As(err, &reasoned) && reasoned.reason != "" {
		return reasoned.reason
	}
	return urlMediaUnavailableDefault
}

// ytdlpUnavailableReasons maps yt-dlp error text to a user-facing reason. The
// first matching group wins, so specific causes come before generic ones.
var ytdlpUnavailableReasons = []struct {
	markers []string
	reason  string
}{
	{[]string{"confirm you're not a bot", "confirm you’re not a bot", "confirm you are not a bot"},
		"The site asked to confirm this is not a bot, which happens on some networks. Try again later or from another network."},
	{[]string{"private video", "this video is private"}, "This video is private."},
	{[]string{"members-only", "join this channel"}, "This video is for channel members only."},
	{[]string{"age-restricted", "confirm your age"}, "This video is age-restricted and needs a signed-in account."},
	{[]string{"login required", "requires authentication", "sign in", "log in to", "log in or sign up", "logged-in"}, "This media requires signing in, which TDrive does not do."},
	{[]string{"no video could be found", "no media found"}, "No downloadable media was found in this post."},
	{[]string{"account suspended"}, "The account that posted this is suspended."},
}

var ytdlpUnavailableMarkers = []string{
	"private video", "video unavailable", "this video is unavailable", "has been removed",
	"no video could be found", "video is not available", "content isn't available", "content is not available",
	"not available in your country", "account suspended", "does not exist",
	"http error 404", "sign in to confirm", "members-only", "this tweet is unavailable",
	"login required", "requires authentication", "age-restricted",
}

func classifyYTDLPError(stderr []byte) error {
	message := strings.ToLower(lastToolErrorLine(stderr))
	for _, group := range ytdlpUnavailableReasons {
		for _, marker := range group.markers {
			if strings.Contains(message, marker) {
				return &urlMediaUnavailableError{reason: group.reason, detail: lastToolErrorLine(stderr)}
			}
		}
	}
	for _, marker := range ytdlpUnavailableMarkers {
		if strings.Contains(message, marker) {
			return &urlMediaUnavailableError{detail: lastToolErrorLine(stderr)}
		}
	}
	if strings.Contains(message, "unsupported url") {
		return fmt.Errorf("%w: no media was found on this page", ErrURLDownloadNotDirectFile)
	}
	if strings.Contains(message, "requested format is not available") {
		return errors.New("the selected format is no longer offered; review the link again")
	}
	if line := lastToolErrorLine(stderr); line != "" {
		return fmt.Errorf("yt-dlp could not read this page: %s", line)
	}
	return errors.New("yt-dlp could not read this page")
}

// normalizeYTDLPInfo converts yt-dlp metadata into media items with real
// variants: muxed formats, merged video+audio pairs (only marked available
// when FFmpeg is installed) and audio-only formats. DRM formats are dropped.
func normalizeYTDLPInfo(info *ytdlpInfo, ffmpegAvailable bool) ([]URLImportMedia, error) {
	if info == nil {
		return nil, errors.New("yt-dlp returned no metadata")
	}
	// positions keeps each entry's 1-based position in yt-dlp's playlist,
	// including unavailable (null) entries, because --playlist-items selects
	// by that original position.
	entries := []*ytdlpInfo{info}
	positions := []int{0}
	isPlaylist := info.Type == "playlist" || info.Type == "multi_video" || len(info.Entries) > 0
	if isPlaylist {
		entries, positions = entries[:0], positions[:0]
		for index, entry := range info.Entries {
			if entry != nil {
				entries = append(entries, entry)
				positions = append(positions, index+1)
			}
		}
	}
	media := []URLImportMedia{}
	for index, entry := range entries {
		if len(media) >= urlMediaMaxItems {
			break
		}
		if entry.LiveStatus == "is_live" || entry.LiveStatus == "is_upcoming" {
			continue
		}
		variants := ytdlpVariants(entry, ffmpegAvailable)
		if len(variants) == 0 {
			continue
		}
		title := truncateRunes(entry.Title, urlMediaMaxTitleRunes)
		item := URLImportMedia{
			ID:              "yt-" + sanitizeMediaID(firstNonEmpty(entry.ID, strconv.Itoa(index+1))),
			Kind:            "video",
			Title:           title,
			DurationSeconds: entry.Duration,
			Width:           entry.Width,
			Height:          entry.Height,
			Variants:        variants,
			playlistIndex:   0,
		}
		if isPlaylist {
			item.playlistIndex = positions[index]
		}
		allAudio := true
		for _, variant := range variants {
			if !variant.AudioOnly {
				allAudio = false
				break
			}
		}
		if allAudio {
			item.Kind = "audio"
		}
		base := sanitizeURLDownloadFilename(firstNonEmpty(title, entry.ID, "video"))
		if base == "" {
			base = "video"
		}
		item.Name = base
		for _, variant := range variants {
			if variant.Available {
				item.DefaultVariant = variant.ID
				break
			}
		}
		if item.DefaultVariant == "" {
			item.DefaultVariant = variants[0].ID
		}
		media = append(media, item)
	}
	if len(media) == 0 {
		if len(entries) > 0 && (entries[0].LiveStatus == "is_live" || entries[0].LiveStatus == "is_upcoming") {
			return nil, fmt.Errorf("%w: live streams cannot be imported", ErrURLMediaUnavailable)
		}
		return nil, fmt.Errorf("%w: no downloadable formats were found", ErrURLDownloadNotDirectFile)
	}
	return media, nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

// ytdlpProxySafeProtocol keeps formats that yt-dlp's native downloaders fetch
// over HTTP(S) through the policy proxy. RTMP, RTSP, MMS, F4M, websocket and
// live fragment protocols would need FFmpeg or rtmpdump to open their own
// connections, bypassing the public-address policy, so they are dropped.
func ytdlpProxySafeProtocol(protocol string) bool {
	if protocol == "" {
		return true
	}
	for _, part := range strings.Split(protocol, "+") {
		switch part {
		case "http", "https", "m3u8", "m3u8_native", "http_dash_segments", "http_dash_segments_generator":
		default:
			return false
		}
	}
	return true
}

func ytdlpVariants(info *ytdlpInfo, ffmpegAvailable bool) []URLImportVariant {
	formats := []ytdlpFormat{}
	for _, format := range info.Formats {
		if format.FormatID == "" || format.drm() || format.Ext == "mhtml" || !ytdlpProxySafeProtocol(format.Protocol) {
			continue
		}
		formats = append(formats, format)
	}
	if len(formats) == 0 && info.URL != "" && ytdlpProxySafeProtocol(info.Protocol) {
		formats = append(formats, ytdlpFormat{
			FormatID: firstNonEmpty(info.ID, "0"), Ext: info.Ext, VCodec: firstNonEmpty(info.VCodec, "unknown"),
			ACodec: firstNonEmpty(info.ACodec, "unknown"), Width: info.Width, Height: info.Height,
			Filesize: info.Filesize, FilesizeApprox: info.FilesizeApprox, TBR: info.TBR, Protocol: info.Protocol,
		})
	}

	// Best muxed format per height, best video-only per height, best audio.
	muxed := map[int]ytdlpFormat{}
	videoOnly := map[int]ytdlpFormat{}
	var bestAudio, bestM4A *ytdlpFormat
	for index := range formats {
		format := formats[index]
		switch {
		case format.hasVideo() && format.hasAudio():
			if current, ok := muxed[format.Height]; !ok || format.TBR > current.TBR {
				muxed[format.Height] = format
			}
		case format.hasVideo():
			if current, ok := videoOnly[format.Height]; !ok || betterVideo(format, current) {
				videoOnly[format.Height] = format
			}
		case format.hasAudio():
			if bestAudio == nil || audioRate(format) > audioRate(*bestAudio) {
				candidate := format
				bestAudio = &candidate
			}
			if format.Ext == "m4a" && (bestM4A == nil || audioRate(format) > audioRate(*bestM4A)) {
				candidate := format
				bestM4A = &candidate
			}
		}
	}

	variants := []URLImportVariant{}
	heights := map[int]bool{}
	for height := range muxed {
		heights[height] = true
	}
	for height := range videoOnly {
		heights[height] = true
	}
	ordered := make([]int, 0, len(heights))
	for height := range heights {
		ordered = append(ordered, height)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(ordered)))
	for _, height := range ordered {
		mux, hasMux := muxed[height]
		video, hasVideo := videoOnly[height]
		// Prefer a merged pair only when it is meaningfully better than the
		// muxed stream at the same height (yt-dlp often lists both).
		if hasVideo && bestAudio != nil && (!hasMux || video.TBR > mux.TBR*1.2) {
			audio := *bestAudio
			container := "mkv"
			if (video.Ext == "mp4" || video.Ext == "m4v") && bestM4A != nil {
				audio = *bestM4A
				container = "mp4"
			} else if video.Ext == "webm" && audio.Ext == "webm" {
				container = "webm"
			}
			size := int64(-1)
			if video.size() > 0 && audio.size() > 0 {
				size = video.size() + audio.size()
			}
			variants = append(variants, URLImportVariant{
				ID:                 "f-" + sanitizeMediaID(video.FormatID+"+"+audio.FormatID),
				Label:              heightLabel(height, video.Width) + " " + strings.ToUpper(container),
				Container:          container,
				Width:              video.Width,
				Height:             height,
				Size:               size,
				Bitrate:            int64((video.TBR + audioRate(audio)) * 1000),
				RequiresProcessing: true,
				Available:          ffmpegAvailable,
				Owner:              URLImportOwnerYTDLP,
				formatSpec:         video.FormatID + "+" + audio.FormatID,
			})
		}
		if hasMux {
			container := firstNonEmpty(mux.Ext, "mp4")
			variants = append(variants, URLImportVariant{
				ID:         "f-" + sanitizeMediaID(mux.FormatID),
				Label:      heightLabel(height, mux.Width) + " " + strings.ToUpper(container),
				Container:  container,
				Width:      mux.Width,
				Height:     height,
				Size:       mux.size(),
				Bitrate:    int64(mux.TBR * 1000),
				Available:  true,
				Owner:      URLImportOwnerYTDLP,
				formatSpec: mux.FormatID,
			})
		}
	}
	for _, audio := range []*ytdlpFormat{bestM4A, bestAudio} {
		if audio == nil {
			continue
		}
		duplicate := false
		for _, existing := range variants {
			if existing.formatSpec == audio.FormatID {
				duplicate = true
			}
		}
		if duplicate {
			continue
		}
		label := "Audio only · " + strings.ToUpper(firstNonEmpty(audio.Ext, "audio"))
		if rate := audioRate(*audio); rate > 0 {
			label += fmt.Sprintf(" %d kbps", int(rate))
		}
		variants = append(variants, URLImportVariant{
			ID:         "f-" + sanitizeMediaID(audio.FormatID),
			Label:      label,
			Container:  firstNonEmpty(audio.Ext, "m4a"),
			Size:       audio.size(),
			Bitrate:    int64(audioRate(*audio) * 1000),
			AudioOnly:  true,
			Available:  true,
			Owner:      URLImportOwnerYTDLP,
			formatSpec: audio.FormatID,
		})
	}
	if len(variants) > urlMediaMaxVariants {
		// Keep the highest-quality video choices and always keep audio-only.
		kept := []URLImportVariant{}
		audio := []URLImportVariant{}
		for _, variant := range variants {
			if variant.AudioOnly {
				audio = append(audio, variant)
			} else if len(kept) < urlMediaMaxVariants-2 {
				kept = append(kept, variant)
			}
		}
		variants = append(kept, audio...)
	}
	return dedupeVariantIDs(variants)
}

func betterVideo(candidate, current ytdlpFormat) bool {
	// Prefer H.264/MP4 at equal height for broad playback compatibility,
	// otherwise the higher bitrate.
	candidateMP4 := candidate.Ext == "mp4"
	currentMP4 := current.Ext == "mp4"
	if candidateMP4 != currentMP4 {
		return candidateMP4
	}
	return candidate.TBR > current.TBR
}

func audioRate(format ytdlpFormat) float64 {
	if format.ABR > 0 {
		return format.ABR
	}
	return format.TBR
}

func heightLabel(height, width int) string {
	if height <= 0 {
		return "Video"
	}
	return fmt.Sprintf("%dp", minPositive(width, height))
}

// findVariant returns the selected media item and variant; "best" (or an
// empty variant) selects the item's default.
func findVariant(media []URLImportMedia, mediaID, variantID string) (URLImportMedia, URLImportVariant, error) {
	for _, item := range media {
		if item.ID != mediaID && !(mediaID == "" && len(media) == 1) {
			continue
		}
		wanted := variantID
		if wanted == "" || wanted == URLImportVariantBest {
			wanted = item.DefaultVariant
		}
		for _, variant := range item.Variants {
			if variant.ID == wanted {
				return item, variant, nil
			}
		}
		return item, URLImportVariant{}, ErrURLMediaNotFound
	}
	return URLImportMedia{}, URLImportVariant{}, ErrURLMediaNotFound
}

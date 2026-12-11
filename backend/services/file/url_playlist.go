package file

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// YouTube playlists and channels are listed (never downloaded) during review:
// yt-dlp reads a flat list of up to urlPlaylistMaxEntries videos, and the
// user ticks which ones to add. Each ticked video then becomes an ordinary
// YouTube row with its own format choice.

// URLImportPreflightPlaylist marks a playlist or channel listing.
const URLImportPreflightPlaylist URLImportPreflightState = "playlist"

const (
	urlPlaylistMaxEntries = 50
	urlPlaylistMaxTitle   = 300
)

// URLImportPlaylist lists the videos of a YouTube playlist or channel.
type URLImportPlaylist struct {
	Title   string                   `json:"title"`
	Entries []URLImportPlaylistEntry `json:"entries"`
	// Total is the playlist's own video count when YouTube reports it;
	// Truncated is true when the listing stopped at urlPlaylistMaxEntries.
	Total     int  `json:"total"`
	Truncated bool `json:"truncated"`
}

// URLImportPlaylistEntry is one video of a listing; URL is its watch page.
type URLImportPlaylistEntry struct {
	URL             string  `json:"url"`
	Title           string  `json:"title"`
	DurationSeconds float64 `json:"duration_seconds"`
}

var (
	youtubeListIDPattern   = regexp.MustCompile(`^[A-Za-z0-9_-]{2,64}$`)
	youtubeVideoIDPattern  = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)
	youtubeChannelPattern  = regexp.MustCompile(`^/(@[A-Za-z0-9._-]{1,100}|channel/[A-Za-z0-9_-]{2,64}|c/[A-Za-z0-9._-]{1,100}|user/[A-Za-z0-9._-]{1,100})(?:/(videos|shorts|streams|featured))?$`)
	youtubeUnlistedEntries = map[string]bool{"[private video]": true, "[deleted video]": true, "[unavailable video]": true}
)

// youtubeListURL returns the canonical listing URL of a YouTube playlist or
// channel page. A watch URL with a list parameter stays a single video.
func youtubeListURL(u *url.URL) (string, bool) {
	if u == nil {
		return "", false
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	host = strings.TrimPrefix(strings.TrimPrefix(host, "www."), "m.")
	if host != "youtube.com" && host != "music.youtube.com" {
		return "", false
	}
	path := strings.TrimSuffix(u.Path, "/")
	if path == "/playlist" {
		list := u.Query().Get("list")
		if !youtubeListIDPattern.MatchString(list) {
			return "", false
		}
		return "https://www.youtube.com/playlist?list=" + list, true
	}
	match := youtubeChannelPattern.FindStringSubmatch(path)
	if match == nil {
		return "", false
	}
	tab := match[2]
	if tab == "" || tab == "featured" {
		tab = "videos"
	}
	return "https://www.youtube.com/" + match[1] + "/" + tab, true
}

type ytdlpFlatPlaylist struct {
	Title         string `json:"title"`
	PlaylistCount int    `json:"playlist_count"`
	Entries       []struct {
		ID       string  `json:"id"`
		Title    string  `json:"title"`
		Duration float64 `json:"duration"`
		Type     string  `json:"_type"`
	} `json:"entries"`
}

// parseYouTubeFlatPlaylist turns yt-dlp's flat listing into review entries.
func parseYouTubeFlatPlaylist(raw []byte) (URLImportPlaylist, error) {
	var info ytdlpFlatPlaylist
	if err := json.Unmarshal(raw, &info); err != nil {
		return URLImportPlaylist{}, fmt.Errorf("yt-dlp returned an unreadable playlist: %w", err)
	}
	playlist := URLImportPlaylist{
		Title:   truncateUTF8(strings.TrimSpace(info.Title), urlPlaylistMaxTitle),
		Entries: []URLImportPlaylistEntry{},
		Total:   max(info.PlaylistCount, 0),
	}
	seen := map[string]bool{}
	for _, entry := range info.Entries {
		if len(playlist.Entries) >= urlPlaylistMaxEntries {
			break
		}
		if entry.Type != "" && entry.Type != "url" && entry.Type != "video" {
			continue
		}
		title := strings.TrimSpace(entry.Title)
		if !youtubeVideoIDPattern.MatchString(entry.ID) || seen[entry.ID] || youtubeUnlistedEntries[strings.ToLower(title)] {
			continue
		}
		seen[entry.ID] = true
		if title == "" {
			title = entry.ID
		}
		playlist.Entries = append(playlist.Entries, URLImportPlaylistEntry{
			URL:             "https://www.youtube.com/watch?v=" + entry.ID,
			Title:           truncateUTF8(title, urlPlaylistMaxTitle),
			DurationSeconds: max(entry.Duration, 0),
		})
	}
	playlist.Truncated = len(info.Entries) >= urlPlaylistMaxEntries && (playlist.Total == 0 || playlist.Total > urlPlaylistMaxEntries)
	if len(playlist.Entries) == 0 {
		return playlist, &urlMediaUnavailableError{reason: "This playlist or channel has no public videos."}
	}
	return playlist, nil
}

// ResolvePlaylist lists a YouTube playlist or channel without downloading.
func (d *URLDownloader) ResolvePlaylist(ctx context.Context, listURL string) (URLImportPlaylist, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	resolveCtx, cancel := context.WithTimeout(ctx, urlMediaResolveTimeout)
	defer cancel()
	var playlist URLImportPlaylist
	err := d.withYTDLPSession(resolveCtx, "", func(tool *URLTool, workDir, configPath string) error {
		args := []string{
			"--ignore-config",
			"--config-locations", configPath,
			"--no-warnings",
			"--no-colors",
			"--no-cache-dir",
			"--socket-timeout", "20",
			"--retries", "3",
			"--flat-playlist",
			"--playlist-end", strconv.Itoa(urlPlaylistMaxEntries),
			"--dump-single-json",
			"--skip-download",
			"--", listURL,
		}
		result, runErr := runURLTool(resolveCtx, tool.Path, args, workDir, nil)
		if runErr != nil {
			if resolveCtx.Err() != nil {
				return resolveCtx.Err()
			}
			return classifyYTDLPError(result.stderr)
		}
		parsed, err := parseYouTubeFlatPlaylist(result.stdout)
		if err != nil {
			return err
		}
		playlist = parsed
		return nil
	})
	return playlist, err
}

// resolvePlaylistPreflight converts ResolvePlaylist into a preflight row.
func (d *URLDownloader) resolvePlaylistPreflight(ctx context.Context, result URLImportPreflightResult, listURL string) URLImportPreflightResult {
	result.Platform = urlImportPlatformYouTube
	result.Size = -1
	playlist, err := d.ResolvePlaylist(ctx, listURL)
	switch {
	case err == nil:
		result.State = URLImportPreflightPlaylist
		result.Name = playlist.Title
		result.Playlist = &playlist
	case errors.Is(err, ErrURLToolMissing):
		result.State = URLImportPreflightToolMissing
		result.Message = "Install yt-dlp to list the videos of YouTube playlists and channels."
	case errors.Is(err, ErrURLMediaUnavailable):
		result.State = URLImportPreflightUnavailable
		result.Message = urlMediaUnavailableMessage(err)
	case errors.Is(err, ErrURLDownloadBlocked):
		result.State = URLImportPreflightUnsafe
	default:
		result.State = URLImportPreflightInaccessible
		result.Message = truncateUTF8(redactURLQueries(err.Error()), 200)
	}
	return result
}

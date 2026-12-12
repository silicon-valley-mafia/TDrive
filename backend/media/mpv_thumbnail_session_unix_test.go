//go:build !windows

package media

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"TDrive/backend/datadir"
)

func TestMPVThumbnailSessionWorkspaceUsesSelectedCacheDirectory(t *testing.T) {
	cacheBase := t.TempDir()
	datadir.SetCache(cacheBase)
	t.Cleanup(func() { datadir.SetCache("") })

	cacheDir, err := datadir.CacheDir()
	if err != nil {
		t.Fatalf("resolve selected cache directory: %v", err)
	}
	dir, info, err := createMPVThumbnailSessionWorkspace()
	if err != nil {
		t.Fatalf("create mpv thumbnail workspace: %v", err)
	}
	if got := filepath.Dir(dir); got != cacheDir {
		t.Fatalf("mpv thumbnail workspace parent = %q, want selected cache directory %q", got, cacheDir)
	}
	if info == nil || !info.IsDir() {
		t.Fatalf("mpv thumbnail workspace info = %v, want directory", info)
	}
	if err := removeMPVThumbnailSessionWorkspace(dir, info); err != nil {
		t.Fatalf("remove mpv thumbnail workspace: %v", err)
	}
	if _, err := os.Lstat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("mpv thumbnail workspace remains after removal: %v", err)
	}
}

func TestMPVThumbnailSessionWorkspaceFailsClosedWhenSelectedVolumeIsUnavailable(t *testing.T) {
	cacheBase := t.TempDir()
	markerPath := filepath.Join(cacheBase, datadir.CacheVolumeMarkerName)
	if err := os.WriteFile(markerPath, []byte("selected-volume-token"), 0o600); err != nil {
		t.Fatal(err)
	}
	datadir.SetCustomCache(cacheBase, "selected-volume-token")
	t.Cleanup(func() { datadir.SetCache("") })
	if err := os.WriteFile(markerPath, []byte("replacement-volume-token"), 0o600); err != nil {
		t.Fatal(err)
	}

	if dir, info, err := createMPVThumbnailSessionWorkspace(); err == nil {
		_ = removeMPVThumbnailSessionWorkspace(dir, info)
		t.Fatalf("created mpv thumbnail workspace %q after selected volume identity changed", dir)
	}
}

func TestMPVThumbnailSessionCommandRedactsLoadfileURL(t *testing.T) {
	sourceURL := "http://127.0.0.1:49152/media/thumb-source/session-token-secret"
	serverConn, clientConn := net.Pipe()
	defer serverConn.Close()
	defer clientConn.Close()

	session := &mpvThumbnailSession{
		conn:   clientConn,
		reader: bufio.NewReader(clientConn),
	}

	replyDone := make(chan error, 1)
	go func() {
		defer close(replyDone)
		var payload struct {
			RequestID int64 `json:"request_id"`
		}
		if err := json.NewDecoder(serverConn).Decode(&payload); err != nil {
			replyDone <- err
			return
		}
		replyDone <- json.NewEncoder(serverConn).Encode(map[string]any{
			"request_id": payload.RequestID,
			"error":      "load failed for " + sourceURL,
		})
	}()

	err := session.command(context.Background(), []any{"loadfile", sourceURL, "replace"})
	if err == nil {
		t.Fatal("command unexpectedly succeeded")
	}
	if strings.Contains(err.Error(), sourceURL) || strings.Contains(err.Error(), "session-token-secret") {
		t.Fatalf("persistent thumbnail command leaked source URL/token: %v", err)
	}
	if replyErr := <-replyDone; replyErr != nil {
		t.Fatalf("reply goroutine: %v", replyErr)
	}
}

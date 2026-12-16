package file

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestYTDLPProxySafeProtocolDropsDirectConnectProtocols(t *testing.T) {
	for _, protocol := range []string{"", "http", "https", "m3u8_native", "m3u8", "http_dash_segments", "https+https"} {
		if !ytdlpProxySafeProtocol(protocol) {
			t.Errorf("protocol %q rejected, want accepted", protocol)
		}
	}
	for _, protocol := range []string{"rtmp", "rtmpe", "rtsp", "mms", "f4m", "ism", "websocket_frag", "https+rtmp", "mhtml"} {
		if ytdlpProxySafeProtocol(protocol) {
			t.Errorf("protocol %q accepted, want rejected: it would bypass the egress proxy", protocol)
		}
	}
	info := &ytdlpInfo{ID: "live", Title: "rtmp only", Formats: []ytdlpFormat{
		{FormatID: "rtmp-1", Ext: "flv", VCodec: "h264", ACodec: "aac", Height: 720, Protocol: "rtmp"},
	}}
	if media, err := normalizeYTDLPInfo(info, true); err == nil {
		t.Fatalf("normalizeYTDLPInfo offered RTMP-only media: %+v", media)
	}
}

func TestRemoveHopByHopHeadersHonorsConnectionTokens(t *testing.T) {
	header := http.Header{}
	header.Set("Connection", "close, X-Secret-Hop")
	header.Set("X-Secret-Hop", "1")
	header.Set("Proxy-Authorization", "Basic abc")
	header.Set("Keep-Alive", "timeout=5")
	header.Set("Accept", "*/*")
	removeHopByHopHeaders(header)
	for _, name := range []string{"Connection", "X-Secret-Hop", "Proxy-Authorization", "Keep-Alive"} {
		if header.Get(name) != "" {
			t.Errorf("header %s survived hop-by-hop removal", name)
		}
	}
	if header.Get("Accept") != "*/*" {
		t.Fatal("end-to-end header was removed")
	}
}

func writeFakeTool(t *testing.T, body string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell-script helper fakes are Unix-only")
	}
	path := filepath.Join(t.TempDir(), "fake-tool")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRunURLToolReturnsWhenOrphanKeepsStdoutOpen(t *testing.T) {
	tool := writeFakeTool(t, "echo first\n(sleep 30) &\necho last\nexit 0\n")
	var lines atomic.Int32
	start := time.Now()
	_, err := runURLTool(context.Background(), tool, nil, t.TempDir(), func(string) { lines.Add(1) })
	if err != nil {
		t.Fatalf("runURLTool: %v", err)
	}
	if elapsed := time.Since(start); elapsed > urlToolProcessWaitStop+5*time.Second {
		t.Fatalf("runURLTool waited %s for an orphan holding stdout", elapsed)
	}
	if lines.Load() != 2 {
		t.Fatalf("lines = %d, want 2", lines.Load())
	}
}

func TestRunURLToolCancellationKillsProcessGroup(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "survived")
	tool := writeFakeTool(t, "(sleep 2; touch '"+marker+"') &\nsleep 30\n")
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	if _, err := runURLTool(ctx, tool, nil, t.TempDir(), func(string) {}); err == nil {
		t.Fatal("cancelled tool reported success")
	}
	time.Sleep(2500 * time.Millisecond)
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("child of a cancelled tool kept running")
	}
}

func TestRunURLToolSuccessIsNotTurnedIntoCancellation(t *testing.T) {
	tool := writeFakeTool(t, "echo done\n")
	ctx, cancel := context.WithCancel(context.Background())
	result, err := runURLTool(ctx, tool, nil, "", nil)
	cancel()
	if err != nil || !strings.Contains(string(result.stdout), "done") {
		t.Fatalf("result = %q, %v", result.stdout, err)
	}
}

func TestFindURLToolDoesNotCacheCancelledProbeAsMissing(t *testing.T) {
	resetURLToolCache()
	t.Cleanup(resetURLToolCache)
	tool := writeFakeTool(t, "echo 'fake 1.0'\n")
	t.Setenv("TDRIVE_YTDLP_PATH", tool)
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := FindURLTool(cancelled, URLToolYTDLP); err == nil {
		t.Fatal("cancelled probe succeeded")
	}
	found, err := FindURLTool(context.Background(), URLToolYTDLP)
	if err != nil || found.Version != "fake 1.0" {
		t.Fatalf("tool after a cancelled probe = %+v, %v; want it found", found, err)
	}
}

func TestURLToolVersionProbeDoesNotWaitForBusySlots(t *testing.T) {
	resetURLToolCache()
	t.Cleanup(resetURLToolCache)
	for i := 0; i < cap(urlToolSlots); i++ {
		urlToolSlots <- struct{}{}
	}
	t.Cleanup(func() {
		for i := 0; i < cap(urlToolSlots); i++ {
			<-urlToolSlots
		}
	})
	tool := writeFakeTool(t, "echo 'fake 2.0'\n")
	t.Setenv("TDRIVE_ARIA2C_PATH", tool)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if found, err := FindURLTool(ctx, URLToolAria2c); err != nil || found.Version != "fake 2.0" {
		t.Fatalf("probe with all slots busy = %+v, %v", found, err)
	}
}

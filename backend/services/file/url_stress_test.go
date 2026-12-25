package file

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func openFileDescriptors() int {
	if runtime.GOOS != "linux" {
		return -1
	}
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		return -1
	}
	return len(entries)
}

func stressPayload(index int) []byte {
	size := 1 + (index*7919)%(192<<10)
	seed := sha256.Sum256([]byte(strconv.Itoa(index)))
	payload := bytes.Repeat(seed[:], size/len(seed)+1)[:size]
	payload[0] = 0x89 // never sniffed as text/HTML
	return payload
}

// waitForGoroutines lets transport and server goroutines finish before the
// leak assertion, since connection teardown is asynchronous.
func waitForGoroutines(limit int) int {
	deadline := time.Now().Add(10 * time.Second)
	for {
		runtime.GC()
		current := runtime.NumGoroutine()
		if current <= limit || time.Now().After(deadline) {
			return current
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// TestURLDownloaderTwoHundredFileBatchHasNoLeaks runs a 200-URL batch with
// failures, drops, cancellations and a shared byte budget, then requires
// that goroutines, file descriptors and staging files all return to baseline.
func TestURLDownloaderTwoHundredFileBatchHasNoLeaks(t *testing.T) {
	if testing.Short() {
		t.Skip("stress test")
	}
	const total = 200
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		index, err := strconv.Atoi(strings.TrimPrefix(r.URL.Path, "/f/"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		payload := stressPayload(index)
		switch {
		case index%17 == 0:
			http.Error(w, "flaky", http.StatusServiceUnavailable)
			return
		case index%23 == 0:
			// Advertise more than is sent, with no validator: unrecoverable.
			w.Header().Set("Content-Length", strconv.Itoa(len(payload)+1024))
			_, _ = w.Write(payload)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="item-%03d.bin"`, index))
		if index%2 == 0 {
			w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
		}
		_, _ = w.Write(payload)
	}))

	baselineGoroutines := runtime.NumGoroutine()
	baselineFDs := openFileDescriptors()
	dir := t.TempDir()

	var charged atomic.Int64
	d := hardenedTestDownloader(t, server.Listener)
	d.ConsumeBytes = func(n int64) error {
		charged.Add(n)
		return nil
	}

	type outcome struct {
		ok        bool
		cancelled bool
	}
	outcomes := make([]outcome, total)
	var successBytes atomic.Int64
	jobs := make(chan int)
	var wg sync.WaitGroup
	for worker := 0; worker < 8; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for index := range jobs {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				var progress func(int64, int64)
				if index%13 == 0 {
					progress = func(int64, int64) { cancel() }
				}
				result, err := d.Download(ctx, testServerURL(t, server, "stress.example")+"/f/"+strconv.Itoa(index), dir, progress)
				cancel()
				if err != nil {
					outcomes[index] = outcome{cancelled: index%13 == 0}
					if result.Path != "" {
						t.Errorf("item %d failed with leftover path %q", index, result.Path)
					}
					continue
				}
				data, readErr := os.ReadFile(result.Path)
				want := stressPayload(index)
				if readErr != nil || !bytes.Equal(data, want) {
					t.Errorf("item %d content mismatch (err %v, %d/%d bytes)", index, readErr, len(data), len(want))
				}
				if result.Name != fmt.Sprintf("item-%03d.bin", index) {
					t.Errorf("item %d name = %q", index, result.Name)
				}
				successBytes.Add(int64(len(data)))
				outcomes[index] = outcome{ok: true}
				// The owner removes the private stage directory after upload.
				if removeErr := os.RemoveAll(filepath.Dir(result.Path)); removeErr != nil {
					t.Errorf("item %d cleanup: %v", index, removeErr)
				}
			}
		}()
	}
	for index := 0; index < total; index++ {
		jobs <- index
	}
	close(jobs)
	wg.Wait()
	server.Close()

	for index, got := range outcomes {
		expectFailure := index%17 == 0 || index%23 == 0 || index%13 == 0
		if got.ok == expectFailure {
			t.Errorf("item %d ok=%v, want ok=%v", index, got.ok, !expectFailure)
		}
	}
	if charged.Load() < successBytes.Load() {
		t.Errorf("budget charged %d bytes, below the %d bytes staged", charged.Load(), successBytes.Load())
	}
	requireEmptyStaging(t, dir)
	if current := waitForGoroutines(baselineGoroutines + 2); current > baselineGoroutines+2 {
		buf := make([]byte, 1<<20)
		t.Fatalf("goroutines %d -> %d after the batch\n%s", baselineGoroutines, current, buf[:runtime.Stack(buf, true)])
	}
	if baselineFDs >= 0 {
		if current := openFileDescriptors(); current > baselineFDs+2 {
			t.Fatalf("open file descriptors %d -> %d after the batch", baselineFDs, current)
		}
	}
}

// TestURLDownloaderResolveManyRaceAndOrder preflights 200 URLs concurrently
// (run with -race) and requires input order to be preserved.
func TestURLDownloaderResolveManyRaceAndOrder(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strings.TrimPrefix(r.URL.Path, "/n/"))
		w.Header().Set("Content-Type", "application/octet-stream")
	}))
	defer server.Close()
	d := hardenedTestDownloader(t, server.Listener)
	urls := make([]string, 200)
	for index := range urls {
		urls[index] = testServerURL(t, server, "many.example") + "/n/" + strconv.Itoa(index+1)
	}
	baseline := runtime.NumGoroutine()
	results := d.ResolveMany(context.Background(), urls)
	for index, result := range results {
		if result.State != URLImportPreflightValid || result.Size != int64(index+1) || result.URL != urls[index] {
			t.Fatalf("result %d = %+v", index, result)
		}
	}
	server.Close()
	if current := waitForGoroutines(baseline + 2); current > baseline+2 {
		t.Fatalf("goroutines %d -> %d after ResolveMany", baseline, current)
	}
}

// TestURLDownloaderCancelledContextNeverStages cancels before, during and
// after the response headers and requires no staged leftovers.
func TestURLDownloaderCancelledContextNeverStages(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "1048576")
		_, _ = w.Write(bytes.Repeat([]byte{1}, 4096))
		w.(http.Flusher).Flush()
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer server.Close()
	defer close(release)
	d := hardenedTestDownloader(t, server.Listener)
	target := testServerURL(t, server, "cancel.example") + "/f.bin"
	for _, delay := range []time.Duration{0, time.Millisecond, 20 * time.Millisecond, 100 * time.Millisecond} {
		dir := t.TempDir()
		ctx, cancel := context.WithCancel(context.Background())
		if delay == 0 {
			cancel()
		} else {
			time.AfterFunc(delay, cancel)
		}
		if _, err := d.Download(ctx, target, dir, nil); err == nil {
			t.Fatalf("delay %v: cancelled download succeeded", delay)
		}
		cancel()
		requireEmptyStaging(t, dir)
	}
}

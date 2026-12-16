package thumbnail

import (
	"bytes"
	"path/filepath"
	"testing"
	"time"
)

func TestSetMaxBytesEvictsLeastRecentlyUsed(t *testing.T) {
	cache := NewCache(filepath.Join(t.TempDir(), "thumbnails"), 1<<20)
	for _, key := range []string{"a", "b", "c"} {
		if err := cache.Put(key, bytes.Repeat([]byte(key), 100)); err != nil {
			t.Fatal(err)
		}
		time.Sleep(5 * time.Millisecond)
	}
	if _, ok := cache.Get("a"); !ok {
		t.Fatal("entry a missing before shrinking")
	}
	cache.SetMaxBytes(200)
	used, maxBytes, entries := cache.Usage()
	if maxBytes != 200 || used > 200 || entries != 2 {
		t.Fatalf("after shrink used=%d max=%d entries=%d", used, maxBytes, entries)
	}
	if _, ok := cache.Get("b"); ok {
		t.Fatal("least recently used entry b should have been evicted")
	}
	if _, ok := cache.Get("a"); !ok {
		t.Fatal("recently used entry a should remain")
	}
	cache.SetMaxBytes(0)
	if _, maxBytes, _ := cache.Usage(); maxBytes != 200 {
		t.Fatalf("a non-positive budget must be ignored, max=%d", maxBytes)
	}
}

func TestRemoveUnusedSinceFreesOldEntries(t *testing.T) {
	cache := NewCache(filepath.Join(t.TempDir(), "thumbnails"), 1<<20)
	if err := cache.Put("old", []byte("old-data")); err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	cutoff := time.Now()
	time.Sleep(20 * time.Millisecond)
	if err := cache.Put("new", []byte("new-data")); err != nil {
		t.Fatal(err)
	}
	removed, freed := cache.RemoveUnusedSince(cutoff)
	if removed != 1 || freed != int64(len("old-data")) {
		t.Fatalf("removed=%d freed=%d", removed, freed)
	}
	if _, ok := cache.Get("old"); ok {
		t.Fatal("old entry should be gone")
	}
	if _, ok := cache.Get("new"); !ok {
		t.Fatal("new entry should remain")
	}
	var nilCache *Cache
	if removed, freed := nilCache.RemoveUnusedSince(time.Now()); removed != 0 || freed != 0 {
		t.Fatal("nil cache must be a no-op")
	}
	nilCache.SetMaxBytes(10)
}

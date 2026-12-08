package media

import (
	"testing"

	"TDrive/backend/memorylimit"
)

func TestBlockCacheRejectsOversizedEntry(t *testing.T) {
	cache := newBlockCache(4)
	cache.put("large", []byte("12345"))
	if _, ok := cache.get("large"); ok {
		t.Fatal("oversized block was cached")
	}
	if cache.used != 0 || cache.lru.Len() != 0 {
		t.Fatalf("used=%d entries=%d, want empty cache", cache.used, cache.lru.Len())
	}
}

func TestBlockCacheEvictsLastEntryWhenReplacementMakesItOversized(t *testing.T) {
	cache := newBlockCache(4)
	cache.put("entry", []byte("1234"))
	cache.put("entry", []byte("12345"))
	if _, ok := cache.get("entry"); !ok {
		t.Fatal("an oversized replacement should leave the existing block intact")
	}
	if cache.used != 4 {
		t.Fatalf("used=%d, want 4", cache.used)
	}
}

func TestBudgetedBlockCacheAggregatesLRUAcrossSessions(t *testing.T) {
	budget := memorylimit.NewBudget(8)
	cache := newBudgetedBlockCache(8, budget)

	cache.put("session-a:block-1", []byte("aaaa"))
	cache.put("session-b:block-1", []byte("bbbb"))
	if got := budget.Used(); got != 8 {
		t.Fatalf("budget use = %d, want 8", got)
	}
	if _, ok := cache.get("session-a:block-1"); !ok {
		t.Fatal("session A entry missing before eviction")
	}
	cache.put("session-b:block-2", []byte("cccc"))

	if _, ok := cache.get("session-a:block-1"); !ok {
		t.Fatal("least-recently-used session A entry was evicted")
	}
	if _, ok := cache.get("session-b:block-1"); ok {
		t.Fatal("least-recently-used session B entry was retained")
	}
	if _, ok := cache.get("session-b:block-2"); !ok {
		t.Fatal("new session B entry was not cached")
	}
	if got := cache.used; got != 8 {
		t.Fatalf("cache use = %d, want aggregate cap 8", got)
	}
	if got := budget.Used(); got != 8 {
		t.Fatalf("budget use = %d, want cache residency 8", got)
	}
	cache.clear()
	if got := budget.Used(); got != 0 {
		t.Fatalf("budget use after cache clear = %d, want 0", got)
	}
	cache.put("after-close", []byte("x"))
	if _, ok := cache.get("after-close"); ok {
		t.Fatal("closed cache accepted a new entry")
	}
}

func TestBudgetedBlockCacheEvictsWhenTransientWorkUsesBudget(t *testing.T) {
	budget := memorylimit.NewBudget(8)
	cache := newBudgetedBlockCache(8, budget)
	cache.put("old", []byte("aaaa"))
	transient, ok := budget.TryReserve(4)
	if !ok {
		t.Fatal("transient reservation did not fit")
	}
	cache.put("new", []byte("bbbb"))
	if _, ok := cache.get("old"); ok {
		t.Fatal("cache retained old entry instead of yielding to admitted transient work")
	}
	if _, ok := cache.get("new"); !ok {
		t.Fatal("cache did not use capacity freed by LRU eviction")
	}
	if got := budget.Used(); got != 8 {
		t.Fatalf("budget use = %d, want 8", got)
	}
	transient.Release()
	cache.clear()
	if got := budget.Used(); got != 0 {
		t.Fatalf("budget leaked %d bytes after cache clear", got)
	}
}


func TestBudgetedBlockCacheKeepsReservationUntilReaderReleasesEvictedEntry(t *testing.T) {
	budget := memorylimit.NewBudget(8)
	cache := newBudgetedBlockCache(8, budget)
	reservation, ok := budget.TryReserve(4)
	if !ok {
		t.Fatal("initial reservation did not fit")
	}
	cache.putReserved("leased", []byte("data"), reservation)
	lease, ok := cache.acquire("leased")
	if !ok {
		t.Fatal("cached block could not be leased")
	}

	cache.clear()
	if got := budget.Used(); got != 4 {
		t.Fatalf("budget use after eviction with an active reader = %d, want 4", got)
	}
	lease.Release()
	lease.Release()
	if got := budget.Used(); got != 0 {
		t.Fatalf("budget use after reader release = %d, want 0", got)
	}
}

package app

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestURLImportBatchBudgetAccountsCumulativeBytes(t *testing.T) {
	var budget urlImportBatchBudget
	id, err := budget.begin()
	if err != nil {
		t.Fatal(err)
	}
	if len(id) != 32 {
		t.Fatalf("batch token length = %d, want 32 hex characters", len(id))
	}

	remaining, consume, release, batchCtx, err := budget.acquire(id)
	if err != nil {
		t.Fatal(err)
	}
	if batchCtx == nil || batchCtx.Err() != nil {
		t.Fatal("acquired batch context must be live")
	}
	if remaining != urlImportBatchMaxBytes {
		t.Fatalf("initial remaining = %d, want %d", remaining, urlImportBatchMaxBytes)
	}
	if err := consume(7 << 30); err != nil {
		t.Fatal(err)
	}
	release()

	remaining, consume, release, batchCtx, err = budget.acquire(id)
	if err != nil {
		t.Fatal(err)
	}
	if remaining != 1<<30 {
		t.Fatalf("remaining after 7 GiB = %d, want 1 GiB", remaining)
	}
	if err := consume((1 << 30) + 1); !errors.Is(err, errURLImportBatchLimit) {
		t.Fatalf("over-budget consume error = %v, want batch-limit error", err)
	}
	release()

	budget.end(id)
	if _, _, _, _, err := budget.acquire(id); !errors.Is(err, errURLImportBatchUnavailable) {
		t.Fatalf("ended batch acquire error = %v, want unavailable", err)
	}
}

func TestURLImportBatchBudgetRejectsOverlappingStrictBegin(t *testing.T) {
	var budget urlImportBatchBudget
	first, err := budget.begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := budget.begin(); !errors.Is(err, errURLImportBatchActive) {
		t.Fatalf("overlapping begin error = %v, want active-batch error", err)
	}
	budget.end(first)
	if _, _, _, _, err := budget.acquire(first); !errors.Is(err, errURLImportBatchUnavailable) {
		t.Fatalf("ended batch acquire error = %v, want unavailable", err)
	}
}

func TestURLImportBatchBudgetEnforcesItemCountAndBrowserByteCharges(t *testing.T) {
	var budget urlImportBatchBudget
	id, err := budget.begin()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < urlImportBatchMaxItems; i++ {
		if _, err := budget.reserveItem(id); err != nil {
			t.Fatalf("reserve item %d: %v", i, err)
		}
	}
	if _, err := budget.reserveItem(id); !errors.Is(err, errURLImportBatchItemsLimit) {
		t.Fatalf("21st item error = %v, want item-limit error", err)
	}
	if err := budget.charge(id, 12<<20); err != nil {
		t.Fatalf("charge browser bytes: %v", err)
	}
	if err := budget.charge(id, urlImportBatchMaxBytes); !errors.Is(err, errURLImportBatchLimit) {
		t.Fatalf("over-budget browser charge = %v, want byte-limit error", err)
	}
	budget.end(id)
	if err := budget.charge(id, 1); !errors.Is(err, errURLImportBatchUnavailable) {
		t.Fatalf("charge after end = %v, want unavailable", err)
	}
}

func TestURLImportBatchBudgetCountsBrowserItemsAndBytes(t *testing.T) {
	var budget urlImportBatchBudget
	id, err := budget.begin()
	if err != nil {
		t.Fatal(err)
	}
	for index := 0; index < urlImportBatchMaxItems; index++ {
		if err := budget.reserveItem(id); err != nil {
			t.Fatalf("reserve browser item %d: %v", index, err)
		}
	}
	if err := budget.reserveItem(id); !errors.Is(err, errURLImportBatchItemsLimit) {
		t.Fatalf("21st browser item error = %v, want item-limit error", err)
	}
	if err := budget.charge(id, 17<<20); err != nil {
		t.Fatalf("charge browser bytes: %v", err)
	}
	if err := budget.charge(id, urlImportBatchMaxBytes); !errors.Is(err, errURLImportBatchLimit) {
		t.Fatalf("over-budget browser charge = %v, want batch-limit error", err)
	}
	budget.end(id)
	if err := budget.charge(id, 1); !errors.Is(err, errURLImportBatchUnavailable) {
		t.Fatalf("charge after end = %v, want unavailable", err)
	}
}


func TestURLImportBatchBudgetReplaceCancelsOldBatchAndRejectsStaleCallbacks(t *testing.T) {
	var budget urlImportBatchBudget
	first, previous, err := budget.replace(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if previous != "" {
		t.Fatalf("initial replace previous ID = %q, want empty", previous)
	}
	remaining, consume, release, firstCtx, err := budget.acquire(first)
	if err != nil {
		t.Fatal(err)
	}
	if remaining != urlImportBatchMaxBytes {
		t.Fatalf("first batch remaining = %d, want %d", remaining, urlImportBatchMaxBytes)
	}

	second, previous, err := budget.replace(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if previous != first {
		t.Fatalf("replaced batch ID = %q, want %q", previous, first)
	}
	if err := firstCtx.Err(); !errors.Is(err, context.Canceled) {
		t.Fatalf("old batch context error = %v, want context.Canceled", err)
	}
	if err := consume(1); !errors.Is(err, errURLImportBatchUnavailable) {
		t.Fatalf("stale consume error = %v, want unavailable", err)
	}
	if err := budget.charge(first, 1); !errors.Is(err, errURLImportBatchUnavailable) {
		t.Fatalf("stale browser-byte charge error = %v, want unavailable", err)
	}
	if _, err := budget.reserveItem(first); !errors.Is(err, errURLImportBatchUnavailable) {
		t.Fatalf("stale browser item reservation error = %v, want unavailable", err)
	}
	release()

	newRemaining, newConsume, newRelease, newCtx, err := budget.acquire(second)
	if err != nil {
		t.Fatal(err)
	}
	defer newRelease()
	if newRemaining != urlImportBatchMaxBytes {
		t.Fatalf("new batch remaining = %d, want fresh %d-byte budget", newRemaining, urlImportBatchMaxBytes)
	}
	if err := newCtx.Err(); err != nil {
		t.Fatalf("new batch context is already canceled: %v", err)
	}
	if err := newConsume(23); err != nil {
		t.Fatalf("new batch charge after replacement: %v", err)
	}
	budget.end(second)
	if err := newCtx.Err(); !errors.Is(err, context.Canceled) {
		t.Fatalf("ended batch context error = %v, want context.Canceled", err)
	}
}

func TestURLImportBatchAcquireDoesNotHoldMutexForWholeAttempt(t *testing.T) {
	var budget urlImportBatchBudget
	id, err := budget.begin()
	if err != nil {
		t.Fatal(err)
	}
	_, _, release, batchCtx, err := budget.acquire(id)
	if err != nil {
		t.Fatal(err)
	}
	var releaseOnce sync.Once
	releaseAcquire := func() { releaseOnce.Do(release) }
	defer releaseAcquire()

	beginResult := make(chan error, 1)
	go func() {
		_, beginErr := budget.begin()
		beginResult <- beginErr
	}()

	select {
	case beginErr := <-beginResult:
		if !errors.Is(beginErr, errURLImportBatchActive) {
			t.Fatalf("overlapping begin error = %v, want errURLImportBatchActive", beginErr)
		}
	case <-time.After(100 * time.Millisecond):
		releaseAcquire()
		select {
		case beginErr := <-beginResult:
			if !errors.Is(beginErr, errURLImportBatchActive) {
				t.Fatalf("begin after releasing the attempt error = %v, want errURLImportBatchActive", beginErr)
			}
		case <-time.After(time.Second):
			t.Fatal("begin did not return even after the acquired attempt was released")
		}
		t.Fatal("begin blocked behind the whole-download acquire lock for more than 100 ms")
	}
}

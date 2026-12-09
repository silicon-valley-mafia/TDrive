package memorylimit

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestBudgetTryReserveAndRelease(t *testing.T) {
	budget := NewBudget(100)
	first, ok := budget.TryReserve(70)
	if !ok {
		t.Fatal("first reservation was refused")
	}
	if _, ok := budget.TryReserve(40); ok {
		t.Fatal("reservation exceeding remaining capacity was admitted")
	}
	if got := budget.Used(); got != 70 {
		t.Fatalf("used = %d, want 70", got)
	}
	first.Release()
	first.Release()
	if got := budget.Used(); got != 0 {
		t.Fatalf("used after repeated release = %d, want 0", got)
	}
	second, ok := budget.TryReserve(100)
	if !ok {
		t.Fatal("full-budget reservation was refused after release")
	}
	second.Release()
}

func TestBudgetReserveWaitsAndHonorsCancellation(t *testing.T) {
	budget := NewBudget(100)
	held, err := budget.Reserve(context.Background(), 80)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := budget.Reserve(ctx, 30); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("waiting reservation error = %v, want deadline exceeded", err)
	}
	if got := budget.Used(); got != 80 {
		t.Fatalf("used after cancelled waiter = %d, want 80", got)
	}
	held.Release()
	if got := budget.Used(); got != 0 {
		t.Fatalf("used after release = %d, want 0", got)
	}
}

func TestBudgetRejectsImpossibleRequestAndWakesAfterLimitChange(t *testing.T) {
	budget := NewBudget(100)
	if _, err := budget.Reserve(context.Background(), 101); !errors.Is(err, ErrReservationTooLarge) {
		t.Fatalf("oversized request error = %v, want ErrReservationTooLarge", err)
	}
	held, err := budget.Reserve(context.Background(), 80)
	if err != nil {
		t.Fatal(err)
	}
	result := make(chan *Reservation, 1)
	errs := make(chan error, 1)
	go func() {
		reservation, reserveErr := budget.Reserve(context.Background(), 30)
		if reserveErr != nil {
			errs <- reserveErr
			return
		}
		result <- reservation
	}()
	budget.SetLimit(120)
	select {
	case reservation := <-result:
		reservation.Release()
	case reserveErr := <-errs:
		t.Fatalf("reservation after limit increase failed: %v", reserveErr)
	case <-time.After(time.Second):
		t.Fatal("reservation was not woken by a limit increase")
	}
	held.Release()
	if got := budget.Used(); got != 0 {
		t.Fatalf("used = %d after all releases, want 0", got)
	}
}

func TestBudgetStressReservationsNeverExceedLimit(t *testing.T) {
	const (
		limit       = uint64(256)
		reservation = uint64(16)
		workers     = 96
		firstWave   = int(limit / reservation)
	)
	budget := NewBudget(limit)
	var peak atomic.Uint64
	var wg sync.WaitGroup
	firstWaveAdmitted := make(chan struct{}, workers)
	releaseFirstWave := make(chan struct{})
	errs := make(chan error, workers)
	var releaseOnce sync.Once
	unblockFirstWave := func() { releaseOnce.Do(func() { close(releaseFirstWave) }) }
	defer unblockFirstWave()

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 4; j++ {
				held, err := budget.Reserve(context.Background(), reservation)
				if err != nil {
					errs <- err
					return
				}
				used := budget.Used()
				for current := peak.Load(); used > current && !peak.CompareAndSwap(current, used); current = peak.Load() {
				}
				if j == 0 {
					firstWaveAdmitted <- struct{}{}
					<-releaseFirstWave
				}
				held.Release()
			}
		}()
	}

	// Hold exactly one full budget of first-wave reservations. Every remaining
	// worker is now contending for capacity rather than relying on scheduler
	// timing to create overlap.
	for i := 0; i < firstWave; i++ {
		select {
		case <-firstWaveAdmitted:
		case err := <-errs:
			t.Fatalf("first-wave reserve: %v", err)
		case <-time.After(time.Second):
			t.Fatal("first wave did not fill the budget")
		}
	}
	if got := budget.Used(); got != limit {
		t.Fatalf("used with a full first wave = %d, want exactly %d", got, limit)
	}
	if got := peak.Load(); got != limit {
		t.Fatalf("peak usage before releasing first wave = %d, want exactly %d", got, limit)
	}
	unblockFirstWave()

	workersDone := make(chan struct{})
	go func() {
		wg.Wait()
		close(workersDone)
	}()
	select {
	case <-workersDone:
	case <-time.After(10 * time.Second):
		t.Fatal("stress workers did not complete within 10 seconds")
	}
	close(errs)
	for err := range errs {
		t.Errorf("reserve: %v", err)
	}
	if got := peak.Load(); got > limit {
		t.Fatalf("peak usage = %d, exceeded limit %d", got, limit)
	}
	if got := budget.Used(); got != 0 {
		t.Fatalf("reservations leaked: %d bytes remain", got)
	}
}
func TestBudgetLimitDecreaseBelowUsageBlocksUntilRelease(t *testing.T) {
	budget := NewBudget(100)
	held, err := budget.Reserve(context.Background(), 80)
	if err != nil {
		t.Fatal(err)
	}
	budget.SetLimit(40)
	if _, ok := budget.TryReserve(1); ok {
		t.Fatal("admitted a reservation while existing usage exceeds the reduced limit")
	}
	result := make(chan *Reservation, 1)
	errs := make(chan error, 1)
	go func() {
		reservation, reserveErr := budget.Reserve(context.Background(), 10)
		if reserveErr != nil {
			errs <- reserveErr
			return
		}
		result <- reservation
	}()
	select {
	case reservation := <-result:
		reservation.Release()
		t.Fatal("reservation passed while usage was still above the reduced limit")
	case err := <-errs:
		t.Fatalf("reservation failed before prior usage was released: %v", err)
	case <-time.After(20 * time.Millisecond):
	}
	held.Release()
	select {
	case reservation := <-result:
		reservation.Release()
	case err := <-errs:
		t.Fatalf("reservation after release failed: %v", err)
	case <-time.After(time.Second):
		t.Fatal("waiting reservation was not admitted after usage fell below the limit")
	}
	if got := budget.Used(); got != 0 {
		t.Fatalf("used = %d after release, want 0", got)
	}
}

func TestBudgetWaiterWakesInsideSynctestBubble(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// The Budget, its waiter and every signal are created in this bubble.
		// ProcessBudget is intentionally not used from synctest.
		budget := NewBudget(128)
		held, err := budget.Reserve(t.Context(), 128)
		if err != nil {
			t.Fatal(err)
		}
		result := make(chan *Reservation, 1)
		errs := make(chan error, 1)
		go func() {
			reservation, reserveErr := budget.Reserve(t.Context(), 64)
			if reserveErr != nil {
				errs <- reserveErr
				return
			}
			result <- reservation
		}()
		synctest.Wait()
		select {
		case reservation := <-result:
			reservation.Release()
			t.Fatal("reservation passed while the budget was fully held")
		case err := <-errs:
			t.Fatalf("waiting reservation failed: %v", err)
		default:
		}
		held.Release()
		select {
		case reservation := <-result:
			reservation.Release()
		case err := <-errs:
			t.Fatalf("reservation after release failed: %v", err)
		}
		if got := budget.Used(); got != 0 {
			t.Fatalf("budget use after release = %d, want 0", got)
		}
	})
}

package file

import (
	"context"
	"errors"
	"testing"
	"time"

	"TDrive/backend/memorylimit"
	"TDrive/backend/tgclient"
)

func TestReserveResumableDownloadBufferRejectsBeforeAllocation(t *testing.T) {
	budget := memorylimit.NewBudget(uint64(tgclient.RangeReadMaxBytes - 1))
	buffer, reservation, err := reserveResumableDownloadBuffer(context.Background(), budget)
	if buffer != nil || reservation != nil || !errors.Is(err, memorylimit.ErrReservationTooLarge) {
		t.Fatalf("buffer/reservation/error = %v/%v/%v; want nil/nil/ErrReservationTooLarge", buffer, reservation, err)
	}
	if used := budget.Used(); used != 0 {
		t.Fatalf("budget used after rejected buffer = %d, want 0", used)
	}
}

func TestReserveResumableDownloadBufferReleasesAfterUse(t *testing.T) {
	budget := memorylimit.NewBudget(uint64(tgclient.RangeReadMaxBytes))
	buffer, reservation, err := reserveResumableDownloadBuffer(context.Background(), budget)
	if err != nil {
		t.Fatalf("reserve buffer: %v", err)
	}
	if len(buffer) != tgclient.RangeReadMaxBytes {
		t.Fatalf("buffer length = %d, want %d", len(buffer), tgclient.RangeReadMaxBytes)
	}
	if used := budget.Used(); used != uint64(tgclient.RangeReadMaxBytes) {
		t.Fatalf("budget used = %d, want %d while buffer is live", used, tgclient.RangeReadMaxBytes)
	}
	reservation.Release()
	if used := budget.Used(); used != 0 {
		t.Fatalf("budget used after release = %d, want 0", used)
	}
}

func TestReserveResumableDownloadBufferHonorsCancellation(t *testing.T) {
	size := uint64(tgclient.RangeReadMaxBytes)
	budget := memorylimit.NewBudget(size)
	held, ok := budget.TryReserve(size)
	if !ok {
		t.Fatal("could not hold download buffer budget")
	}
	defer held.Release()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	buffer, reservation, err := reserveResumableDownloadBuffer(ctx, budget)
	if buffer != nil || reservation != nil || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("buffer/reservation/error = %v/%v/%v; want nil/nil/deadline exceeded", buffer, reservation, err)
	}
	if used := budget.Used(); used != size {
		t.Fatalf("budget used after cancelled wait = %d, want held reservation %d", used, size)
	}
}

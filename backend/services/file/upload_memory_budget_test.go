package file

import (
	"context"
	"testing"
	"time"

	"TDrive/backend/memorylimit"
)

func TestReservePhotoSnapshotWaitsForBudgetAndReleases(t *testing.T) {
	budget := memorylimit.NewBudget(1024)
	held, ok := budget.TryReserve(768)
	if !ok {
		t.Fatal("initial reservation was refused")
	}
	type result struct {
		reservation *memorylimit.Reservation
		admitted    bool
		err         error
	}
	done := make(chan result, 1)
	go func() {
		reservation, admitted, err := reservePhotoSnapshotWithBudget(context.Background(), budget, 512)
		done <- result{reservation: reservation, admitted: admitted, err: err}
	}()
	select {
	case got := <-done:
		t.Fatalf("photo snapshot was admitted before capacity was released: %+v", got)
	case <-time.After(20 * time.Millisecond):
	}
	held.Release()
	var got result
	select {
	case got = <-done:
	case <-time.After(time.Second):
		t.Fatal("snapshot reservation did not wake after capacity was released")
	}
	if got.err != nil || !got.admitted || got.reservation == nil {
		t.Fatalf("reservation result = %+v, want admitted snapshot", got)
	}
	got.reservation.Release()
	if used := budget.Used(); used != 0 {
		t.Fatalf("memory budget use after snapshot release = %d, want 0", used)
	}
}

func TestReservePhotoSnapshotSkipsWhenItCanNeverFit(t *testing.T) {
	budget := memorylimit.NewBudget(256)
	reservation, admitted, err := reservePhotoSnapshotWithBudget(context.Background(), budget, 512)
	if err != nil {
		t.Fatal(err)
	}
	if admitted || reservation != nil {
		t.Fatalf("reservation = %v, admitted = %v; want optional snapshot skipped", reservation, admitted)
	}
	if _, _, err := reservePhotoSnapshotWithBudget(context.Background(), budget, maxPhotoSnapshotBytes+1); err != nil {
		t.Fatalf("oversize optional snapshot should be skipped, not fail upload: %v", err)
	}
	if _, _, err := reservePhotoSnapshotWithBudget(context.Background(), budget, 0); err != nil {
		t.Fatalf("zero-size snapshot should be skipped, not fail upload: %v", err)
	}
}

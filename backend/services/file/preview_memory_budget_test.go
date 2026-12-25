package file

import (
	"errors"
	"testing"

	"TDrive/backend/memorylimit"
)

func TestPreviewFileWorkingSetAccountsOverlappingBuffers(t *testing.T) {
	got, err := previewFileWorkingSetBytes(4<<20, 4<<20)
	if err != nil {
		t.Fatal(err)
	}
	want := uint64(2*(4<<20) + 2*(4<<20) + estimatedBase64Size(4<<20)) + previewFileWorkingSetOverheadBytes
	if got != want {
		t.Fatalf("working-set estimate = %d, want %d", got, want)
	}
}

func TestPreviewFileWorkingSetRejectsOversizedAndInvalidSizes(t *testing.T) {
	for _, sizes := range [][2]int64{
		{0, 1}, {1, 0}, {-1, 1}, {1, -1},
		{maxPreviewPayloadBytes + 1, 1},
		{1, maxPreviewPayloadBytes + 1},
	} {
		if _, err := previewFileWorkingSetBytes(sizes[0], sizes[1]); !errors.Is(err, errPreviewTooLarge) {
			t.Fatalf("preview sizes %v: err=%v, want errPreviewTooLarge", sizes, err)
		}
	}
}

func TestReservePreviewFileWorkingSetAccountsAndReleases(t *testing.T) {
	budget := memorylimit.NewBudget(32 << 20)
	needed, err := previewFileWorkingSetBytes(1<<20, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	reservation, err := reservePreviewFileWorkingSet(budget, 1<<20, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if got := budget.Used(); got != needed {
		t.Fatalf("budget use = %d, want %d", got, needed)
	}
	reservation.Release()
	reservation.Release()
	if got := budget.Used(); got != 0 {
		t.Fatalf("budget use after release = %d, want 0", got)
	}
}

func TestReservePreviewFileWorkingSetSkipsWhenCapacityIsUnavailable(t *testing.T) {
	budget := memorylimit.NewBudget(1024)
	reservation, err := reservePreviewFileWorkingSet(budget, 1<<20, 1<<20)
	if !errors.Is(err, memorylimit.ErrReservationTooLarge) {
		t.Fatalf("reservation error = %v, want ErrReservationTooLarge", err)
	}
	if reservation != nil {
		t.Fatal("reservation returned despite insufficient capacity")
	}
	if got := budget.Used(); got != 0 {
		t.Fatalf("budget use after refusal = %d, want 0", got)
	}
}

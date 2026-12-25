package tgclient

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"TDrive/backend/memorylimit"

	"github.com/gotd/td/constant"
	"github.com/gotd/td/telegram/uploader"
)

func TestUploadPartWorkingSetBytesAccountsForGotdBuffers(t *testing.T) {
	part := uint64(uploader.MaximumPartSize)
	if got, want := uploadPartWorkingSetBytes(int64(constant.UploadMaxSmallSize), 0), 3*part; got != want {
		t.Fatalf("small upload working set = %d, want %d", got, want)
	}
	big := uint64(3*UploadThreads + 2) * part
	for _, test := range []struct {
		name          string
		totalSize     int64
		thumbnailSize int
	}{
		{name: "large file", totalSize: int64(constant.UploadMaxSmallSize) + 1},
		{name: "unknown-size reader", totalSize: -1},
		{name: "large thumbnail", totalSize: 1, thumbnailSize: int(constant.UploadMaxSmallSize) + 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := uploadPartWorkingSetBytes(test.totalSize, test.thumbnailSize); got != big {
				t.Fatalf("working set = %d, want %d", got, big)
			}
		})
	}
}

func TestSendFileRejectsBeforeUploaderWhenPartWorkingSetCannotFit(t *testing.T) {
	size := int64(constant.UploadMaxSmallSize) + 1
	required := uploadPartWorkingSetBytes(size, 0)
	budget := memorylimit.NewBudget(required - 1)
	client := &Gotd{uploadPartBudget: budget}

	_, err := client.SendFileWithRandomID(
		context.Background(),
		InputPeer{},
		bytes.NewReader([]byte("source")),
		"large.bin",
		"",
		size,
		nil,
		1,
	)
	if !errors.Is(err, memorylimit.ErrReservationTooLarge) {
		t.Fatalf("SendFileWithRandomID error = %v, want ErrReservationTooLarge", err)
	}
	if got := budget.Used(); got != 0 {
		t.Fatalf("budget use after refused upload = %d, want 0", got)
	}
}

func TestSendFileWaitsForPartWorkingSetAndCancelsWithoutLeak(t *testing.T) {
	size := int64(constant.UploadMaxSmallSize) + 1
	required := uploadPartWorkingSetBytes(size, 0)
	budget := memorylimit.NewBudget(required)
	held, ok := budget.TryReserve(required)
	if !ok {
		t.Fatal("failed to occupy the upload working-set budget")
	}
	client := &Gotd{uploadPartBudget: budget}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := client.SendFileWithRandomID(
			ctx,
			InputPeer{},
			bytes.NewReader([]byte("source")),
			"large.bin",
			"",
			size,
			nil,
			2,
		)
		done <- err
	}()

	select {
	case err := <-done:
		held.Release()
		t.Fatalf("upload returned while its working set was reserved: %v", err)
	case <-time.After(25 * time.Millisecond):
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			held.Release()
			t.Fatalf("upload error = %v, want context.Canceled", err)
		}
	case <-time.After(time.Second):
		held.Release()
		t.Fatal("upload did not stop after reservation cancellation")
	}
	if got := budget.Used(); got != required {
		held.Release()
		t.Fatalf("budget use after cancellation = %d, want held reservation %d", got, required)
	}
	held.Release()
	if got := budget.Used(); got != 0 {
		t.Fatalf("budget use after release = %d, want 0", got)
	}
}


func TestReserveUploadPartWorkingSetReleasesAfterUse(t *testing.T) {
	required := uploadPartWorkingSetBytes(int64(constant.UploadMaxSmallSize)+1, 0)
	budget := memorylimit.NewBudget(required)
	client := &Gotd{uploadPartBudget: budget}
	reservation, err := client.reserveUploadPartWorkingSet(context.Background(), int64(constant.UploadMaxSmallSize)+1, 0)
	if err != nil {
		t.Fatalf("reserve upload part working set: %v", err)
	}
	if got := budget.Used(); got != required {
		t.Fatalf("budget use while upload is active = %d, want %d", got, required)
	}
	reservation.Release()
	reservation.Release()
	if got := budget.Used(); got != 0 {
		t.Fatalf("budget use after reservation release = %d, want 0", got)
	}
}

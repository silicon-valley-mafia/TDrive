package mountwrite

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"TDrive/backend/memorylimit"
)

type countingStageReader struct {
	data  []byte
	reads int
}

func (r *countingStageReader) Read(p []byte) (int, error) {
	r.reads++
	if len(r.data) == 0 {
		return 0, io.EOF
	}
	n := copy(p, r.data)
	r.data = r.data[n:]
	return n, nil
}

func newBudgetedStageStore(t *testing.T, budget *memorylimit.Budget) *DiskStagingStore {
	t.Helper()
	store, err := NewDiskStagingStore(DiskStagingConfig{
		Root: filepath.Join(t.TempDir(), "staging"),
		MaxObjectBytes: 1 << 20,
		MaxAggregateBytes: 2 << 20,
		MaxConcurrent: 1,
	})
	if err != nil {
		t.Fatalf("new staging store: %v", err)
	}
	store.memoryBudget = budget
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Errorf("close staging store: %v", err)
		}
	})
	return store
}

func TestDiskStagingStoreReservesPlaintextBufferBeforeReading(t *testing.T) {
	budget := memorylimit.NewBudget(stagingBufferSize - 1)
	store := newBudgetedStageStore(t, budget)
	source := &countingStageReader{data: []byte("payload")}

	_, err := store.Stage(context.Background(),
		plaintextStageRequest("budget-denied", int64(len(source.data)), 0), source)
	if !errors.Is(err, memorylimit.ErrReservationTooLarge) {
		t.Fatalf("Stage error = %v, want ErrReservationTooLarge", err)
	}
	if source.reads != 0 {
		t.Fatalf("source reads = %d, want 0 before buffer admission", source.reads)
	}
	if used := budget.Used(); used != 0 {
		t.Fatalf("budget used after refusal = %d, want 0", used)
	}
}

func TestDiskStagingStoreReservesEncryptedWorkingSetBeforeReading(t *testing.T) {
	budget := memorylimit.NewBudget(encryptedStagingWorkingSetBytes - 1)
	store := newBudgetedStageStore(t, budget)
	source := &countingStageReader{data: []byte("payload")}
	request := plaintextStageRequest("encrypted-budget-denied", int64(len(source.data)), 0)
	request.EncryptionVersion = EncryptionTDE1
	request.MasterKey = bytes.Repeat([]byte{0x41}, masterKeySize)

	_, err := store.Stage(context.Background(), request, source)
	if !errors.Is(err, memorylimit.ErrReservationTooLarge) {
		t.Fatalf("encrypted Stage error = %v, want ErrReservationTooLarge", err)
	}
	if source.reads != 0 {
		t.Fatalf("encrypted source reads = %d, want 0 before stream-buffer admission", source.reads)
	}
	if used := budget.Used(); used != 0 {
		t.Fatalf("budget used after encrypted refusal = %d, want 0", used)
	}
}

func TestVerifyOpenedStagedFileReservesHashBufferBeforeReading(t *testing.T) {
	payload := []byte("staged hash verification")
	digest := sha256.Sum256(payload)
	path := filepath.Join(t.TempDir(), "stage")
	if err := os.WriteFile(path, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	budget := memorylimit.NewBudget(stagingBufferSize - 1)
	staged := StagedObject{Key: "hash", Path: path, StoredSize: int64(len(payload)), StoredSHA256: digest}

	err = verifyOpenedStagedFile(file, staged, budget)
	if !errors.Is(err, memorylimit.ErrReservationTooLarge) {
		t.Fatalf("verify error = %v, want ErrReservationTooLarge", err)
	}
	offset, seekErr := file.Seek(0, io.SeekCurrent)
	if seekErr != nil || offset != 0 {
		t.Fatalf("file offset = %d, err=%v; want no read before admission", offset, seekErr)
	}
	if used := budget.Used(); used != 0 {
		t.Fatalf("budget used after rejected verification = %d, want 0", used)
	}
}

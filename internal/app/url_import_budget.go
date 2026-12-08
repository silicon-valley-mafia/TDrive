package app

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sync"
	"time"
)

const (
	urlImportBatchMaxBytes  int64 = 8 << 30
	urlImportBatchIdleLimit       = 24 * time.Hour
)

var (
	errURLImportBatchActive      = errors.New("another URL import batch is already active")
	errURLImportBatchUnavailable = errors.New("URL import batch is unavailable")
	errURLImportBatchLimit       = errors.New("URL import batch exceeds its 8 GiB cumulative download limit")
)

// urlImportBatchBudget is owned by App. The mutex is deliberately held from
// acquire through the URL download and upload so two bridge calls cannot race
// the same batch's remaining-byte calculation. The frontend serializes items;
// this backend lock makes that assumption enforceable.
type urlImportBatchBudget struct {
	mu       sync.Mutex
	id       string
	used     int64
	lastUsed time.Time
}

func (b *urlImportBatchBudget) begin() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	id := hex.EncodeToString(raw[:])

	b.mu.Lock()
	defer b.mu.Unlock()
	if b.id != "" && time.Since(b.lastUsed) < urlImportBatchIdleLimit {
		return "", errURLImportBatchActive
	}
	b.id = id
	b.used = 0
	b.lastUsed = time.Now()
	return id, nil
}

func (b *urlImportBatchBudget) end(id string) {
	if id == "" {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.id == id {
		b.id = ""
		b.used = 0
		b.lastUsed = time.Time{}
	}
}

// acquire returns the remaining quota and a callback charged before each
// bounded staging write. It also returns a release function; callers must
// defer it so EndURLImportBatch and the next batch cannot race this attempt.
func (b *urlImportBatchBudget) acquire(id string) (int64, func(int64) error, func(), error) {
	b.mu.Lock()
	if id == "" || b.id != id {
		b.mu.Unlock()
		return 0, nil, nil, errURLImportBatchUnavailable
	}
	remaining := urlImportBatchMaxBytes - b.used
	if remaining <= 0 {
		b.lastUsed = time.Now()
		b.mu.Unlock()
		return 0, nil, nil, errURLImportBatchLimit
	}
	b.lastUsed = time.Now()
	consume := func(count int64) error {
		if count < 0 || count > urlImportBatchMaxBytes-b.used {
			return errURLImportBatchLimit
		}
		b.used += count
		b.lastUsed = time.Now()
		return nil
	}
	release := func() {
		b.lastUsed = time.Now()
		b.mu.Unlock()
	}
	return remaining, consume, release, nil
}

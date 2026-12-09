package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sync"
)

const (
	urlImportBatchMaxBytes  int64 = 8 << 30
	urlImportBatchMaxItems        = 20
)

var (
	errURLImportBatchActive      = errors.New("another URL import batch is already active")
	errURLImportBatchUnavailable = errors.New("URL import batch is unavailable")
	errURLImportBatchLimit       = errors.New("URL import batch exceeds its 8 GiB cumulative download limit")
	errURLImportBatchItemsLimit  = errors.New("URL import batch exceeds its 20-item limit")
)

type urlImportBatch struct {
	id       string
	ctx      context.Context
	cancel   context.CancelFunc
	used     int64
	items    int
	inFlight int
}

// urlImportBatchBudget is owned by App. Each batch has its own context and
// identity so replacing a renderer cancels its work and stale callbacks
// cannot charge a newer batch. The mutex protects counters only.
type urlImportBatchBudget struct {
	mu     sync.Mutex
	active *urlImportBatch
}

func newURLImportBatch(parent context.Context) (*urlImportBatch, error) {
	if parent == nil {
		parent = context.Background()
	}
	if err := parent.Err(); err != nil {
		return nil, err
	}
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(parent)
	return &urlImportBatch{
		id:     hex.EncodeToString(raw[:]),
		ctx:    ctx,
		cancel: cancel,
	}, nil
}

// begin starts a batch only when no renderer batch is active. It is used by
// unit-level callers that need strict overlap rejection.
func (b *urlImportBatchBudget) begin() (string, error) {
	batch, err := newURLImportBatch(context.Background())
	if err != nil {
		return "", err
	}
	b.mu.Lock()
	if b.active != nil {
		b.mu.Unlock()
		batch.cancel()
		return "", errURLImportBatchActive
	}
	b.active = batch
	b.mu.Unlock()
	return batch.id, nil
}

// replace starts a fresh renderer batch and cancels the previous one. The
// previous ID lets App synchronously remove any incomplete browser-file stages.
func (b *urlImportBatchBudget) replace(parent context.Context) (string, string, error) {
	batch, err := newURLImportBatch(parent)
	if err != nil {
		return "", "", err
	}
	b.mu.Lock()
	previous := b.active
	b.active = batch
	b.mu.Unlock()

	previousID := ""
	if previous != nil {
		previousID = previous.id
		previous.cancel()
	}
	return batch.id, previousID, nil
}

func (b *urlImportBatchBudget) activeLocked(id string) (*urlImportBatch, error) {
	batch := b.active
	if id == "" || batch == nil || batch.id != id || batch.ctx.Err() != nil {
		return nil, errURLImportBatchUnavailable
	}
	return batch, nil
}

func (b *urlImportBatchBudget) end(id string) {
	if id == "" {
		return
	}
	b.mu.Lock()
	var ended *urlImportBatch
	if b.active != nil && b.active.id == id {
		ended = b.active
		b.active = nil
	}
	b.mu.Unlock()
	if ended != nil {
		ended.cancel()
	}
}

// acquire reserves one item and returns its remaining byte budget, a callback
// charged before every bounded staging write, a release callback and the
// batch-scoped context. It never keeps b.mu locked during download or upload.
func (b *urlImportBatchBudget) acquire(id string) (int64, func(int64) error, func(), context.Context, error) {
	b.mu.Lock()
	batch, err := b.activeLocked(id)
	if err != nil {
		b.mu.Unlock()
		return 0, nil, nil, nil, err
	}
	remaining := urlImportBatchMaxBytes - batch.used
	if remaining <= 0 {
		b.mu.Unlock()
		return 0, nil, nil, nil, errURLImportBatchLimit
	}
	if batch.items >= urlImportBatchMaxItems {
		b.mu.Unlock()
		return 0, nil, nil, nil, errURLImportBatchItemsLimit
	}
	batch.items++
	batch.inFlight++
	batchCtx := batch.ctx
	b.mu.Unlock()

	consume := func(count int64) error {
		b.mu.Lock()
		defer b.mu.Unlock()
		if b.active != batch || batch.ctx.Err() != nil {
			return errURLImportBatchUnavailable
		}
		if count < 0 || count > urlImportBatchMaxBytes-batch.used {
			return errURLImportBatchLimit
		}
		batch.used += count
		return nil
	}
	var releaseOnce sync.Once
	release := func() {
		releaseOnce.Do(func() {
			b.mu.Lock()
			if batch.inFlight > 0 {
				batch.inFlight--
			}
			b.mu.Unlock()
		})
	}
	return remaining, consume, release, batchCtx, nil
}

// reserveItem accounts a browser File before its first staging chunk and
// returns the batch context that must own its staging and upload lifecycle.
func (b *urlImportBatchBudget) reserveItem(id string) (context.Context, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	batch, err := b.activeLocked(id)
	if err != nil {
		return nil, err
	}
	if batch.items >= urlImportBatchMaxItems {
		return nil, errURLImportBatchItemsLimit
	}
	batch.items++
	return batch.ctx, nil
}

// charge accounts actual bytes written by browser-file chunks. Failed writes
// do not refund quota inside a batch; this is conservative under partial I/O.
func (b *urlImportBatchBudget) charge(id string, count int64) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	batch, err := b.activeLocked(id)
	if err != nil {
		return err
	}
	if count < 0 || count > urlImportBatchMaxBytes-batch.used {
		return errURLImportBatchLimit
	}
	batch.used += count
	return nil
}

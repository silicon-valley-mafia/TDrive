package memorylimit

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

var (
	// ErrReservationTooLarge means a request cannot fit even in an otherwise
	// empty budget at its current effective limit. Callers should stream, skip,
	// or use a smaller unit rather than waiting for an impossible reservation.
	ErrReservationTooLarge = errors.New("memory budget reservation exceeds limit")
)

// Budget admits transient working sets before their allocations occur. It is
// process-local: GUI and daemon use the same implementation, while processlock
// ensures only one of them owns the account data directory at a time.
type Budget struct {
	mu      sync.Mutex
	limit   uint64
	used    uint64
	changed chan struct{}
}

// Reservation represents bytes admitted by a Budget. Release is idempotent;
// every successful Reserve/TryReserve must eventually be released.
type Reservation struct {
	budget *Budget
	bytes  uint64
	once   sync.Once
}

// NewBudget creates an isolated budget. It is useful for package-owned budgets
// and tests; application code should normally use ProcessBudget.
func NewBudget(limit uint64) *Budget {
	return &Budget{limit: limit, changed: make(chan struct{})}
}

var processBudget = NewBudget(desktopFallbackMiB * MiB * 70 / 100)

// ProcessBudget returns the singleton reservation budget for this process.
func ProcessBudget() *Budget { return processBudget }

// Limit returns the current admission ceiling in bytes.
func (b *Budget) Limit() uint64 {
	if b == nil {
		return 0
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.limit
}

// Used returns the number of bytes currently reserved.
func (b *Budget) Used() uint64 {
	if b == nil {
		return 0
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.used
}

// SetLimit changes the admission ceiling and wakes waiters. Existing
// reservations remain valid if the limit is lowered below current usage;
// subsequent reservations wait until enough bytes are released.
func (b *Budget) SetLimit(limit uint64) {
	if b == nil {
		return
	}
	b.mu.Lock()
	if b.limit != limit {
		b.limit = limit
		b.notifyLocked()
	}
	b.mu.Unlock()
}

// TryReserve admits bytes immediately or returns false without blocking.
func (b *Budget) TryReserve(bytes uint64) (*Reservation, bool) {
	if b == nil {
		return nil, false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.used > b.limit || bytes > b.limit-b.used {
		return nil, false
	}
	b.used += bytes
	return &Reservation{budget: b, bytes: bytes}, true
}

// Reserve waits until bytes fit, the limit changes, or ctx is cancelled. A
// request larger than the current total limit fails immediately.
func (b *Budget) Reserve(ctx context.Context, bytes uint64) (*Reservation, error) {
	if b == nil {
		return nil, fmt.Errorf("memory budget is unavailable")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	for {
		b.mu.Lock()
		if bytes > b.limit {
			limit := b.limit
			b.mu.Unlock()
			return nil, fmt.Errorf("%w: requested %d bytes, limit %d", ErrReservationTooLarge, bytes, limit)
		}
		if b.used <= b.limit && bytes <= b.limit-b.used {
			b.used += bytes
			reservation := &Reservation{budget: b, bytes: bytes}
			b.mu.Unlock()
			return reservation, nil
		}
		changed := b.changed
		b.mu.Unlock()

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-changed:
		}
	}
}

// Release returns the reservation to its budget exactly once.
func (r *Reservation) Release() {
	if r == nil || r.budget == nil {
		return
	}
	r.once.Do(func() {
		b := r.budget
		b.mu.Lock()
		if r.bytes <= b.used {
			b.used -= r.bytes
		} else {
			// Defensive recovery for a corrupted/double-accounted handle. The
			// once guard means valid callers never take this branch.
			b.used = 0
		}
		b.notifyLocked()
		b.mu.Unlock()
	})
}

func (b *Budget) notifyLocked() {
	close(b.changed)
	b.changed = make(chan struct{})
}

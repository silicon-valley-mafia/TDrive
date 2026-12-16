package tgclient

import (
	"context"
	"testing"

	"github.com/gotd/td/bin"
	"github.com/gotd/td/telegram"
)

type closeCountingInvoker struct{ closed int }

func (i *closeCountingInvoker) Invoke(context.Context, bin.Encoder, bin.Decoder) error { return nil }

func (i *closeCountingInvoker) Close() error {
	i.closed++
	return nil
}

func TestMediaConnDialedByAnEndedScopeIsClosedNotRegistered(t *testing.T) {
	old := telegram.NewClient(1, "hash", telegram.Options{})
	current := telegram.NewClient(1, "hash", telegram.Options{})
	g := &Gotd{pools: make(map[int]telegram.CloseInvoker), mediaClient: current}

	stale := &closeCountingInvoker{}
	g.mediaMu.Lock()
	_, err := g.registerMediaConnLocked(g.pools, old, 2, stale)
	g.mediaMu.Unlock()
	if err == nil {
		t.Fatal("a dial from an ended scope was registered")
	}
	if stale.closed != 1 || len(g.pools) != 0 {
		t.Fatalf("stale closed=%d pools=%d, want closed and unregistered", stale.closed, len(g.pools))
	}

	fresh := &closeCountingInvoker{}
	g.mediaMu.Lock()
	got, err := g.registerMediaConnLocked(g.pools, current, 2, fresh)
	g.mediaMu.Unlock()
	if err != nil || got != fresh || g.pools[2] != fresh {
		t.Fatalf("register current = %v, %v; want the fresh pool registered", got, err)
	}

	duplicate := &closeCountingInvoker{}
	g.mediaMu.Lock()
	got, err = g.registerMediaConnLocked(g.pools, current, 2, duplicate)
	g.mediaMu.Unlock()
	if err != nil || got != fresh || duplicate.closed != 1 {
		t.Fatalf("duplicate dial = %v, %v, closed=%d; want the registered pool kept", got, err, duplicate.closed)
	}

	g.closeMediaConns()
	if fresh.closed != 1 {
		t.Fatalf("scope end closed the pool %d times, want 1", fresh.closed)
	}
	late := &closeCountingInvoker{}
	g.mediaMu.Lock()
	_, err = g.registerMediaConnLocked(g.pools, current, 2, late)
	g.mediaMu.Unlock()
	if err == nil || late.closed != 1 {
		t.Fatalf("dial finishing after scope end = %v, closed=%d; want refused and closed", err, late.closed)
	}
}

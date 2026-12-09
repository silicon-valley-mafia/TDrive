package app

import (
	"context"
	"errors"
	"testing"
)

func TestURLImportPreflightSessionsAreIndependent(t *testing.T) {
	var sessions urlImportPreflightSessionManager
	firstID, err := sessions.begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	secondID, err := sessions.begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if firstID == secondID {
		t.Fatal("preflight sessions must have distinct IDs")
	}

	firstCtx, err := sessions.contextFor(firstID)
	if err != nil {
		t.Fatal(err)
	}
	secondCtx, err := sessions.contextFor(secondID)
	if err != nil {
		t.Fatal(err)
	}
	sessions.end(firstID)

	if err := firstCtx.Err(); !errors.Is(err, context.Canceled) {
		t.Fatalf("ended session context error = %v, want context.Canceled", err)
	}
	if err := secondCtx.Err(); err != nil {
		t.Fatalf("ending one preflight session canceled another: %v", err)
	}
	if _, err := sessions.contextFor(firstID); !errors.Is(err, errURLImportPreflightUnavailable) {
		t.Fatalf("ended session lookup error = %v, want unavailable", err)
	}

	sessions.end(secondID)
	if err := secondCtx.Err(); !errors.Is(err, context.Canceled) {
		t.Fatalf("second session context error = %v, want context.Canceled", err)
	}
}

func TestURLImportPreflightSessionDoesNotReplaceAcquisitionBatch(t *testing.T) {
	var budget urlImportBatchBudget
	batchID := startTestURLImportBatch(t, &budget)
	batchCtx, err := budget.contextFor(batchID)
	if err != nil {
		t.Fatal(err)
	}

	var sessions urlImportPreflightSessionManager
	preflightID, err := sessions.begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	preflightCtx, err := sessions.contextFor(preflightID)
	if err != nil {
		t.Fatal(err)
	}
	sessions.end(preflightID)

	if err := preflightCtx.Err(); !errors.Is(err, context.Canceled) {
		t.Fatalf("preflight context error = %v, want context.Canceled", err)
	}
	if err := batchCtx.Err(); err != nil {
		t.Fatalf("ending preflight session canceled active acquisition batch: %v", err)
	}

	budget.end(batchID)
}

func TestURLImportPreflightSessionInheritsAppCancellation(t *testing.T) {
	parent, cancelParent := context.WithCancel(context.Background())
	defer cancelParent()
	var sessions urlImportPreflightSessionManager
	id, err := sessions.begin(parent)
	if err != nil {
		t.Fatal(err)
	}
	ctx, err := sessions.contextFor(id)
	if err != nil {
		t.Fatal(err)
	}

	cancelParent()
	if err := ctx.Err(); !errors.Is(err, context.Canceled) {
		t.Fatalf("parent cancellation error = %v, want context.Canceled", err)
	}
	if _, err := sessions.contextFor(id); !errors.Is(err, errURLImportPreflightUnavailable) {
		t.Fatalf("canceled session lookup error = %v, want unavailable", err)
	}
	sessions.end(id)
}

func TestURLImportPreflightSessionRejectsEmptyAndUnknownIDs(t *testing.T) {
	var sessions urlImportPreflightSessionManager
	if _, err := sessions.contextFor(""); !errors.Is(err, errURLImportPreflightUnavailable) {
		t.Fatalf("empty session lookup error = %v, want unavailable", err)
	}
	if _, err := sessions.contextFor("missing"); !errors.Is(err, errURLImportPreflightUnavailable) {
		t.Fatalf("unknown session lookup error = %v, want unavailable", err)
	}
}

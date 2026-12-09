package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sync"
)

var errURLImportPreflightUnavailable = errors.New("URL import preflight session is unavailable")

type urlImportPreflightSession struct {
	ctx    context.Context
	cancel context.CancelFunc
}

// urlImportPreflightSessionManager owns cancellation for review-time metadata
// requests independently from the single active acquisition-budget batch.
type urlImportPreflightSessionManager struct {
	mu       sync.Mutex
	sessions map[string]*urlImportPreflightSession
}

func (m *urlImportPreflightSessionManager) begin(parent context.Context) (string, error) {
	if parent == nil {
		parent = context.Background()
	}
	if err := parent.Err(); err != nil {
		return "", err
	}
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	id := hex.EncodeToString(raw[:])
	ctx, cancel := context.WithCancel(parent)

	m.mu.Lock()
	if m.sessions == nil {
		m.sessions = make(map[string]*urlImportPreflightSession)
	}
	for expiredID, session := range m.sessions {
		if session.ctx.Err() != nil {
			delete(m.sessions, expiredID)
			session.cancel()
		}
	}
	m.sessions[id] = &urlImportPreflightSession{ctx: ctx, cancel: cancel}
	m.mu.Unlock()
	return id, nil
}

func (m *urlImportPreflightSessionManager) contextFor(id string) (context.Context, error) {
	m.mu.Lock()
	session := m.sessions[id]
	if id == "" || session == nil || session.ctx.Err() != nil {
		delete(m.sessions, id)
		m.mu.Unlock()
		return nil, errURLImportPreflightUnavailable
	}
	ctx := session.ctx
	m.mu.Unlock()
	return ctx, nil
}

func (m *urlImportPreflightSessionManager) end(id string) {
	if id == "" {
		return
	}
	m.mu.Lock()
	session := m.sessions[id]
	delete(m.sessions, id)
	m.mu.Unlock()
	if session != nil {
		session.cancel()
	}
}

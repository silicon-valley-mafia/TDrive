package mountdav

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	pathpkg "path"
	"strings"
	"sync"
	"time"

	"TDrive/backend/mountfs"
)

const (
	defaultPendingCreateGrace = 3 * time.Second
	defaultPendingCreatePoll  = 250 * time.Millisecond
)

// pendingCreateEntry tracks one deferred empty-file commit.
type pendingCreateEntry struct {
	armedAt    time.Time
	superseded bool
	commit     func(ctx context.Context)
}

// pendingCreateStore briefly defers committing an empty (zero-byte) PUT that
// creates a brand-new path, instead of committing it immediately.
//
// macOS's WebDAV client routinely creates such an empty placeholder before
// writing the real content as a follow-up PUT under a lock -- this is normal,
// harmless client behavior, not a bug (confirmed by direct reproduction: a
// real mount_webdav mount against a real writable, encrypted server correctly
// completes this exact two-step sequence, including under tens of seconds of
// added network latency per step). But if that follow-up write is ever lost
// for any reason -- a client hiccup, a transient remote failure -- the empty
// placeholder was already durably committed, and is indistinguishable from a
// genuinely complete, correct small upload.
//
// Deferring the commit closes that gap: if a write to the same path arrives
// before the grace period elapses (the normal case), the empty create is
// superseded and never committed at all -- only the real content ever
// becomes visible. Only a path that is genuinely never touched again gets
// its empty file committed, once the grace window elapses, preserving a
// deliberate empty-file creation (e.g. touch(1) through the mount).
type pendingCreateStore struct {
	mu         sync.Mutex
	entries    map[string]*pendingCreateEntry
	committing map[string]chan struct{}
	grace      time.Duration
	now        func() time.Time

	stopOnce sync.Once
	stop     chan struct{}
	done     chan struct{}
}

// newPendingCreateStore starts the background reaper immediately, so now
// (the store's clock) must be supplied here rather than mutated afterward --
// there is no race-free way to swap it once the reaper goroutine is running.
// A nil now defaults to time.Now.
func newPendingCreateStore(grace, pollInterval time.Duration, now func() time.Time) *pendingCreateStore {
	if grace <= 0 {
		grace = defaultPendingCreateGrace
	}
	if pollInterval <= 0 {
		pollInterval = defaultPendingCreatePoll
	}
	if now == nil {
		now = time.Now
	}
	store := &pendingCreateStore{
		entries:    make(map[string]*pendingCreateEntry),
		committing: make(map[string]chan struct{}),
		grace:      grace,
		now:        now,
		stop:       make(chan struct{}),
		done:       make(chan struct{}),
	}
	go store.run(pollInterval)
	return store
}

func (s *pendingCreateStore) run(pollInterval time.Duration) {
	defer close(s.done)
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-s.stop:
			return
		case <-ticker.C:
			s.reapDue(context.Background())
		}
	}
}

// arm defers commit until grace elapses unsuperseded. Any existing pending
// entry for path is superseded and replaced (a second empty PUT to the same
// still-uncommitted path simply extends the grace window).
func (s *pendingCreateStore) arm(path string, commit func(ctx context.Context)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if existing, ok := s.entries[path]; ok {
		existing.superseded = true
		slog.Debug("mountdav: pending empty create re-armed, extending grace window", "path", path)
	} else {
		slog.Debug("mountdav: pending empty create armed", "path", path, "grace", s.grace)
	}
	s.entries[path] = &pendingCreateEntry{armedAt: s.now(), commit: commit}
}

// supersede cancels any pending empty create for path so it is never
// committed. Callers use this before any other mutation of the same path
// proceeds -- a real write, a delete, or a directory create all represent
// fresher intent than a not-yet-committed empty placeholder.
func (s *pendingCreateStore) supersede(path string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if existing, ok := s.entries[path]; ok {
		existing.superseded = true
		slog.Debug("mountdav: pending empty create superseded, will never commit", "path", path)
	}
	delete(s.entries, path)
}

// reapDue commits every pending entry whose grace period has elapsed and
// that has not been superseded, then removes it. Exposed directly (not only
// reachable via the background ticker) so tests can drive it deterministically
// with an injected clock instead of waiting on a real timer.
func (s *pendingCreateStore) reapDue(ctx context.Context) {
	s.mu.Lock()
	now := s.now()
	due := make([]pendingCommit, 0)
	for path, entry := range s.entries {
		if entry.superseded {
			delete(s.entries, path)
			continue
		}
		if now.Sub(entry.armedAt) >= s.grace {
			due = append(due, s.beginCommitLocked(path, entry))
		}
	}
	s.mu.Unlock()
	for _, item := range due {
		slog.Info("mountdav: grace period elapsed with no follow-up write, committing empty file", "path", item.path)
		s.runCommit(ctx, item)
	}
}

// flush commits, right now, every pending entry at path or beneath it, and
// waits for any such commit already in flight. A namespace operation such as
// MOVE must see the empty file the client was told it created, and must not
// leave a deferred commit behind to recreate it at the old path afterwards.
func (s *pendingCreateStore) flush(ctx context.Context, path string) {
	s.mu.Lock()
	due := make([]pendingCommit, 0)
	inFlight := make([]chan struct{}, 0)
	for committingPath, finished := range s.committing {
		if pendingPathWithin(committingPath, path) {
			inFlight = append(inFlight, finished)
		}
	}
	for entryPath, entry := range s.entries {
		if !pendingPathWithin(entryPath, path) {
			continue
		}
		if entry.superseded {
			delete(s.entries, entryPath)
			continue
		}
		due = append(due, s.beginCommitLocked(entryPath, entry))
	}
	s.mu.Unlock()
	for _, item := range due {
		slog.Debug("mountdav: committing pending empty create before a dependent operation", "path", item.path)
		s.runCommit(ctx, item)
	}
	for _, finished := range inFlight {
		select {
		case <-finished:
		case <-ctx.Done():
			return
		}
	}
}

// pending reports whether path holds a not-yet-committed empty create, and
// when it was armed.
func (s *pendingCreateStore) pending(path string) (time.Time, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.entries[path]
	if !ok || entry.superseded {
		return time.Time{}, false
	}
	return entry.armedAt, true
}

// pendingChildren returns the not-yet-committed empty creates directly
// inside directory, keyed by path, with the time each was armed.
func (s *pendingCreateStore) pendingChildren(directory string) map[string]time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	children := make(map[string]time.Time)
	for path, entry := range s.entries {
		if !entry.superseded && pathpkg.Dir(path) == directory {
			children[path] = entry.armedAt
		}
	}
	return children
}

type pendingCommit struct {
	path     string
	entry    *pendingCreateEntry
	finished chan struct{}
}

// beginCommitLocked removes entry from the pending set and records its commit
// as in flight. The caller must hold s.mu, and must then call runCommit.
func (s *pendingCreateStore) beginCommitLocked(path string, entry *pendingCreateEntry) pendingCommit {
	delete(s.entries, path)
	finished := make(chan struct{})
	s.committing[path] = finished
	return pendingCommit{path: path, entry: entry, finished: finished}
}

func (s *pendingCreateStore) runCommit(ctx context.Context, item pendingCommit) {
	defer func() {
		s.mu.Lock()
		if s.committing[item.path] == item.finished {
			delete(s.committing, item.path)
		}
		s.mu.Unlock()
		close(item.finished)
	}()
	item.entry.commit(ctx)
}

func pendingPathWithin(candidate, root string) bool {
	return candidate == root || root == "/" || strings.HasPrefix(candidate, root+"/")
}

// Close stops the background reaper and waits for it to exit. Any entries
// still pending, not yet due, are discarded without committing -- matching
// process-restart behavior, since this in-memory state cannot survive one
// either way. Safe to call once, from Server.Stop.
func (s *pendingCreateStore) Close() {
	s.stopOnce.Do(func() { close(s.stop) })
	<-s.done
}

// tryDeferEmptyCreate briefly holds an empty (zero-byte) create for a
// currently-nonexistent path instead of committing it immediately. Reports
// whether it deferred the write. If the path already exists, this is an
// ordinary truncating overwrite, not a new-file placeholder, and must
// proceed immediately like any other PUT.
func (application *readApplication) tryDeferEmptyCreate(ctx context.Context, path string) bool {
	if application.pendingCreates == nil {
		return false
	}
	if _, err := application.fs.Stat(ctx, path); err == nil {
		return false
	} else if !os.IsNotExist(err) {
		// Stat failed for some other reason (e.g. context deadline): do not
		// risk masking a real error behind a deferred, best-effort write.
		return false
	}
	slog.Debug("mountdav: deferring empty create for a new path", "path", path)
	application.pendingCreates.arm(path, func(commitCtx context.Context) {
		application.commitDeferredEmptyCreate(commitCtx, path)
	})
	return true
}

// commitDeferredEmptyCreate performs the actual empty-file commit once the
// grace period has elapsed unsuperseded. It re-checks existence immediately
// before committing: a request this store has no visibility into (a
// concurrent write racing the original, unlocked empty PUT) could have
// created the path in the meantime, and this must never overwrite that with
// empty content. The Stat is only a cheap early exit: the Put also carries
// If-None-Match: *, which the coordinator evaluates atomically with its
// commit, so a write landing between the two cannot be clobbered either.
func (application *readApplication) commitDeferredEmptyCreate(ctx context.Context, path string) {
	if _, err := application.fs.Stat(ctx, path); err == nil {
		slog.Debug("mountdav: deferred empty create skipped, path already exists from an out-of-band write", "path", path)
		return
	}
	operationID, err := randomOperationID()
	if err != nil {
		slog.Error("mountdav: deferred empty create failed to generate operation id", "path", path, "error", err)
		return
	}
	_, err = application.writer.Put(ctx, PutRequest{
		OperationID:   operationID,
		Path:          path,
		ContentLength: 0,
		Conditions: MutationConditions{
			IfNoneMatch: ETagConditions{Present: true, Any: true},
		},
	}, io.LimitReader(nil, 0))
	if errors.Is(err, ErrWritePreconditionFailed) {
		slog.Debug("mountdav: deferred empty create skipped, path was created concurrently", "path", path)
		return
	}
	if err != nil {
		slog.Warn("mountdav: deferred empty create commit failed", "path", path, "error", err)
		return
	}
	slog.Debug("mountdav: deferred empty create committed", "path", path)
}

// pendingCreateInfo reports a still-deferred empty create at name as the
// empty file the client was already told it created, so reads issued before
// the deferred commit lands do not find it missing. It returns name cleaned
// the way propfindSnapshot keys its entries.
func (application *readApplication) pendingCreateInfo(name string) (string, fileInfo, bool) {
	if application.pendingCreates == nil {
		return "", fileInfo{}, false
	}
	clean, err := cleanWebDAVName(name)
	if err != nil {
		return "", fileInfo{}, false
	}
	writable, err := cleanWritablePath(clean)
	if err != nil {
		return "", fileInfo{}, false
	}
	armedAt, ok := application.pendingCreates.pending(writable)
	if !ok {
		return "", fileInfo{}, false
	}
	return clean, pendingCreateFileInfo(writable, armedAt), true
}

// addPendingCreateChildren lists still-deferred empty creates in a Depth: 1
// PROPFIND snapshot of their parent directory.
func (application *readApplication) addPendingCreateChildren(snapshot *propfindSnapshot, name string) {
	if application.pendingCreates == nil {
		return
	}
	clean, err := cleanWebDAVName(name)
	if err != nil {
		return
	}
	children, listed := snapshot.children[clean]
	if !listed {
		return
	}
	writable, err := cleanWritablePath(clean)
	if err != nil {
		return
	}
	for childPath, armedAt := range application.pendingCreates.pendingChildren(writable) {
		key := pathpkg.Join(clean, pathpkg.Base(childPath))
		if _, exists := snapshot.entries[key]; exists {
			continue
		}
		info := pendingCreateFileInfo(childPath, armedAt)
		snapshot.entries[key] = info
		children = append(children, info)
	}
	snapshot.children[clean] = children
}

func pendingCreateFileInfo(writable string, armedAt time.Time) fileInfo {
	return newFileInfo(mountfs.Entry{
		ID:      writable,
		Name:    pathpkg.Base(writable),
		Kind:    mountfs.KindFile,
		ModTime: armedAt,
	})
}

package main

import (
	"context"
	"sync"

	"github.com/emaharmony/prizm/internal/event"
)

// turnUsageStoreRef is a late-bound event store for per-turn usage telemetry:
// the multi-agent components are composed before the SQLiteEventStore opens,
// so the executor receives this stable reference and the store is attached
// once opened. Before attachment (and when nil) events are dropped —
// telemetry is never load-bearing for correctness.
type turnUsageStoreRef struct {
	mu    sync.RWMutex
	inner *event.SQLiteEventStore
}

func (t *turnUsageStoreRef) attach(store *event.SQLiteEventStore) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.inner = store
}

func (t *turnUsageStoreRef) Store(ctx context.Context, evt event.Event) error {
	t.mu.RLock()
	store := t.inner
	t.mu.RUnlock()
	if store == nil {
		return nil // telemetry best-effort; never blocks governed execution
	}
	return store.Store(ctx, evt)
}

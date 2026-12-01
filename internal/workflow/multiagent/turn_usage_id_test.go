package multiagent

import (
	"context"
	"testing"

	"github.com/emaharmony/prizm/internal/event"
	"github.com/emaharmony/prizm/internal/subagent"
)

// D1 acceptance: distinct turns persist as distinct event-store rows; a
// replayed turn (same run/attempt/turn/stage) collapses onto ONE row —
// exactly-once telemetry under restart, and never the old collapse-to-one
// row behavior.
func TestTurnUsageEventExactlyOnceUnderReplay(t *testing.T) {
	dir := t.TempDir()
	store, err := event.NewSQLiteEventStore(dir + "/events.db")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	mk := func(turn int) event.Event {
		u := subagent.TurnUsage{AttemptID: "attempt-1", Turn: turn, Stage: "tool_call", Model: "m", UsageKnown: true, PromptTokens: 100, CompletionTokens: 5}
		return turnUsageEvent("run-d1", u, map[string]any{"turn": turn})
	}
	first := mk(1)
	second := mk(2)
	if first.ID == second.ID {
		t.Fatalf("distinct turns must derive distinct ids: %s", first.ID)
	}
	if first.ID == "" || second.ID == "" {
		t.Fatal("ids must be non-empty (D1 regression guard)")
	}
	for _, evt := range []event.Event{first, second, mk(1) /* replay */} {
		if err := store.Store(context.Background(), evt); err != nil {
			t.Fatal(err)
		}
	}
	events, err := store.Query(context.Background(), event.EventFilter{Type: event.EventMultiAgentRoleTurnUsage})
	if err != nil {
		t.Fatal(err)
	}
	turnEvents := 0
	ids := map[string]bool{}
	for _, evt := range events {
		if evt.Type == event.EventMultiAgentRoleTurnUsage {
			turnEvents++
			ids[evt.ID] = true
		}
	}
	if turnEvents != 2 || len(ids) != 2 {
		t.Fatalf("replay must collapse to 2 rows, got %d rows / %d ids", turnEvents, len(ids))
	}
	// Determinism: same identity, same id (independent of emission time).
	if again := mk(1); again.ID != first.ID {
		t.Fatalf("derivation not deterministic: %s vs %s", again.ID, first.ID)
	}
}

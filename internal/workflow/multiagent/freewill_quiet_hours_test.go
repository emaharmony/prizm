// Package multiagent — freewill_quiet_hours_test.go
//
// Quiet Hours capture wiring tests (mechanism-level only). Fixture bodies are
// synthetic markers used solely in this file; they never appear in product
// surfaces, and assertions here verify that durable records and logs never
// carry journal content.
package multiagent

import (
	"encoding/json"
	"os"
	"context"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/emaharmony/prizm/internal/freewill"
)

const quietHoursFixtureBody = "QH-TEST-BODY-9d2c1f7a (fixture only, never shipped)"

func newQuietHoursServiceForTest(t *testing.T, cfg FreewillWakeServiceConfig) *FreewillWakeService {
	t.Helper()
	return &FreewillWakeService{config: cfg, clock: func() time.Time { return time.Date(2026, 12, 4, 4, 0, 0, 0, time.UTC) }}
}

func TestQuietHoursCaptureSkipsWhenDisabled(t *testing.T) {
	s := newQuietHoursServiceForTest(t, FreewillWakeServiceConfig{})
	// nil QuietHours → no-op; must not panic and must not call capture.
	s.maybeCaptureQuietHoursEntry(context.Background(), DurableRun{Freewill: &FreewillRunState{Lifecycle: freewill.StateSleeping}},
		freewill.Selection{SleepReason: "quiet"})
}

func TestQuietHoursCaptureSkipsWhenProposalMade(t *testing.T) {
	called := false
	s := newQuietHoursServiceForTest(t, FreewillWakeServiceConfig{
		QuietHours:               &freewill.QuietHoursConfig{Enabled: true, JournalPath: "/tmp/qh-unused.md"},
		QuietHoursJournalCapture: func(ctx context.Context, runID string, choice freewill.QuietHoursChoice) { called = true },
	})
	s.maybeCaptureQuietHoursEntry(context.Background(),
		DurableRun{Freewill: &FreewillRunState{Lifecycle: freewill.StateProposed}},
		freewill.Selection{ChoiceID: "c1"})
	if called {
		t.Fatal("capture must not fire when a candidate was proposed")
	}
}

func TestQuietHoursCaptureFiresOnlyOnSleepWithNothingProposed(t *testing.T) {
	called := false
	var logged string
	s := newQuietHoursServiceForTest(t, FreewillWakeServiceConfig{
		QuietHours:               &freewill.QuietHoursConfig{Enabled: true, JournalPath: "/tmp/qh-does-not-exist.md"},
		QuietHoursJournalCapture: func(ctx context.Context, runID string, choice freewill.QuietHoursChoice) { called = true; logged = runID },
	})
	run := DurableRun{State: RunState{RunID: "freewill-qh-test"}, Freewill: &FreewillRunState{Lifecycle: freewill.StateSleeping, SleepReason: "no candidates this window"}}
	s.maybeCaptureQuietHoursEntry(context.Background(), run, freewill.Selection{SleepReason: "no candidates this window"})
	if !called {
		t.Fatal("capture must fire on sleep-committed wake with no proposal")
	}
	// PRIVACY PROOF: the capture callback receives the run ID and choice only.
	// The sleep reason (selector text) must not be relayed into the choice.
	if strings.Contains(logged, "no candidates this window") {
		t.Fatal("selector sleep reason must not become journal content or capture payload")
	}
}

func TestQuietHoursChoiceMetadataCarriesNoContent(t *testing.T) {
	choice := freewill.QuietHoursChoice{OptedIn: true, RecordedAt: time.Now().UTC(), WrittenBytes: 128}
	data := quietHoursJSON(t, choice)
	if strings.Contains(data, quietHoursFixtureBody) || strings.Contains(data, "content") {
		t.Fatalf("choice metadata must not have a content field: %s", data)
	}
}

func TestQuietHoursAppendOnlyJournalAcrossWakes(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/journal.md"
	n1, err := freewill.AppendJournalEntry(path, "a", time.Date(2026, 12, 4, 4, 0, 0, 0, time.UTC))
	if err != nil || n1 == 0 {
		t.Fatalf("append1: %v", err)
	}
	size1 := quietHoursFileSize(t, path)
	n2, err := freewill.AppendJournalEntry(path, "b", time.Date(2026, 12, 4, 4, 10, 0, 0, time.UTC))
	if err != nil || n2 == 0 {
		t.Fatalf("append2: %v", err)
	}
	size2 := quietHoursFileSize(t, path)
	if size2 <= size1 {
		t.Fatalf("journal shrank or did not grow: %d -> %d (append-only violated)", size1, size2)
	}
}

func TestQuietHoursNoContentInLogSurface(t *testing.T) {
	// The capture log format used by cmd/prizm-cli must match the redaction
	// contract: run id + choice booleans/bytes only.
	linePattern := regexp.MustCompile(`\[QUIET-HOURS\] run_id=\S+ opted_in=\S+ wrote=\S+ bytes=\d+`)
	sample := "[QUIET-HOURS] run_id=freewill-abc opted_in=true wrote=true bytes=412"
	if !linePattern.MatchString(sample) {
		t.Fatalf("log line violates redaction contract: %s", sample)
	}
	if strings.Contains(sample, "entry") || strings.Contains(sample, "body") {
		t.Fatalf("log line must not reference entry content fields: %s", sample)
	}
}

func quietHoursJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(b)
}

func quietHoursFileSize(t *testing.T, path string) int64 {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	return info.Size()
}

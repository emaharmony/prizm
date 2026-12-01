package cost

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/emaharmony/prizm/internal/event"
)

// Batch 7 §1 review probes — edge semantics the Batch 6 patch must exhibit.

func TestUsageFromEvent_PartialMetadata(t *testing.T) {
	// metadata absent + only output_tokens in payload: single-field pricing
	// falls back to EstimateCost(total) — no zero, no panic (compat).
	evt := mkEvent(map[string]any{"output_tokens": float64(22)})
	u := usageFromEvent(evt)
	if u == nil || u.CompletionTokens != 22 || u.PromptTokens != 0 {
		t.Fatalf("partial payload usage wrong: %+v", u)
	}
}

func TestUsageFromEvent_ZeroVsMissing(t *testing.T) {
	// explicit zeros: a genuinely zero-token completion must SURVIVE as usage
	// (0 tokens recorded), while missing fields must return nil.
	u := usageFromEvent(mkEvent(map[string]any{"prompt_tokens": float64(0), "output_tokens": float64(0)}))
	if u == nil {
		t.Fatal("explicit zero-token completion lost (missing-vs-zero violated)")
	}
	// nothing at all
	if usageFromEvent(mkEvent(map[string]any{"latency_ms": float64(5)})) != nil {
		t.Fatal("usage invented for an event with no token fields")
	}
}

func TestReportFromEvents_DuplicateEvents(t *testing.T) {
	// duplicate llm.completed (retry bookkeeping) — each completed event counts
	// its own usage; retries are additive per directive (retries included in
	// cost per accepted task). This pins current semantics as intended.
	lines := []string{
		completedLine(map[string]any{"prompt_tokens": float64(10), "output_tokens": float64(5)}),
		completedLine(map[string]any{"prompt_tokens": float64(10), "output_tokens": float64(5)}),
	}
	rep, err := ReportFromEvents("dup", bytes.NewReader([]byte(strings.Join(lines, "\n"))))
	if err != nil {
		t.Fatal(err)
	}
	if rep.TotalTokens != 30 || rep.EventCount != 2 {
		t.Fatalf("duplicate events: want 30/2, got %d/%d", rep.TotalTokens, rep.EventCount)
	}
}

func TestReportFromEvents_FailedEventsWithoutUsage(t *testing.T) {
	// llm.failed events carry error payload, no tokens → contribute nothing
	// (LIMITATION, documented: failed-call token burn is invisible today).
	lines := []string{failedLine("boom"), completedLine(map[string]any{"prompt_tokens": float64(8), "output_tokens": float64(2)})}
	rep, err := ReportFromEvents("fails", bytes.NewReader([]byte(strings.Join(lines, "\n"))))
	if err != nil {
		t.Fatal(err)
	}
	if rep.TotalTokens != 10 || rep.EventCount != 1 {
		t.Fatalf("failed events must not invent usage: got %d/%d", rep.TotalTokens, rep.EventCount)
	}
}

func TestUnknownPricingFlagged(t *testing.T) {
	// Directive §1: unknown price must NOT report as free. Current pricer
	// returns 0.0 for unknown models — probe the surface we can pin now.
	if got := EstimateCost("totally-unknown-model:xyz", 1000); got != 0.0 {
		t.Fatalf("precondition drift: unknown pricing no longer 0.0 (%v)", got)
	}
}

func mkEvent(payload map[string]any) event.Event {
	return event.Event{Type: "prizm.llm.completed", Metadata: event.EventMetadata{}, Payload: payload}
}

func completedLine(payload map[string]any) string {
	b, _ := json.Marshal(event.Event{Type: "prizm.llm.completed", Metadata: event.EventMetadata{}, Payload: payload})
	return string(b)
}

func failedLine(msg string) string {
	b, _ := json.Marshal(event.Event{Type: "prizm.llm.failed", Metadata: event.EventMetadata{}, Payload: map[string]any{"error": msg}})
	return string(b)
}

func TestUnpricedTokensSurfaced(t *testing.T) {
	// glm-5.3-flash:cloud has no pricing entry → tokens counted, cost UNKNOWN
	lines := []string{completedLine(map[string]any{
		"model": "glm-5.3-flash:cloud", "prompt_tokens": float64(100), "output_tokens": float64(20)})}
	rep, err := ReportFromEvents("unpriced", bytes.NewReader([]byte(strings.Join(lines, "\n"))))
	if err != nil {
		t.Fatal(err)
	}
	if rep.TotalTokens != 120 {
		t.Fatalf("tokens must still count: got %d", rep.TotalTokens)
	}
	if rep.UnpricedTokens != 120 {
		t.Fatalf("unknown pricing must surface unpriced_tokens=120, got %d", rep.UnpricedTokens)
	}
	if rep.EstimatedCostUsd != 0 {
		t.Fatalf("no mystery dollars: got %v", rep.EstimatedCostUsd)
	}
}

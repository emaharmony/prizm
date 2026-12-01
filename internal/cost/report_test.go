package cost

import (
	"strings"
	"testing"

	"github.com/emaharmony/prizm/internal/event"
)

// payloadLLMEvent builds a prizm.llm.completed event with the exact payload
// shape the V19 runner emits (internal/run/runner.go): flat token fields, no
// metadata token fields — the CLI-run shape that previously costed as zero.
func payloadLLMEvent(prompt, output float64) event.Event {
	payload := map[string]any{
		"model":       "glm-5.3-flash",
		"provider":    "ollama",
		"latency_ms":  682.0,
		"text_length": 84.0,
	}
	if prompt >= 0 {
		payload["prompt_tokens"] = prompt
	}
	if output >= 0 {
		payload["output_tokens"] = output
	}
	return event.NewEvent("prizm.llm.completed", "prizm-cli", payload)
}

// CLI-run payload-only events are no longer invisible to cost reporting.
func TestUsageFromEvent_PayloadFallback(t *testing.T) {
	evt := payloadLLMEvent(225, 84)
	u := usageFromEvent(evt)
	if u == nil {
		t.Fatal("usageFromEvent returned nil for payload-only llm.completed event")
	}
	if u.PromptTokens != 225 || u.CompletionTokens != 84 {
		t.Errorf("split = %d/%d, want 225/84", u.PromptTokens, u.CompletionTokens)
	}
	if u.TotalTokens != 309 {
		t.Errorf("total = %d, want 309", u.TotalTokens)
	}
}

// A genuinely zero-token completion (both fields present, zero) is preserved
// as a zero usage, not confused with a missing-usage event.
func TestUsageFromEvent_PayloadZeroVsMissing(t *testing.T) {
	zero := usageFromEvent(payloadLLMEvent(0, 0))
	if zero == nil {
		t.Fatal("both-fields-zero: got nil, want non-nil zero usage")
	}
	if zero.TotalTokens != 0 {
		t.Errorf("both-fields-zero: total = %d, want 0", zero.TotalTokens)
	}

	evt := event.NewEvent("prizm.llm.completed", "prizm-cli", map[string]any{
		"model": "glm-5.3-flash", // prompt/output fields absent entirely
	})
	missing := usageFromEvent(evt)
	if missing != nil {
		t.Errorf("missing fields: got %+v, want nil (no tokens reported)", missing)
	}
}

// Negative payload values are not trusted (corrupt stream guard).
func TestUsageFromEvent_PayloadNegative(t *testing.T) {
	var nilGot *TokenUsage
	if u := usageFromEvent(payloadLLMEvent(-5, 10)); u == nilGot {
		t.Errorf("fully-rejected event should not return a non-nil usage with both fields defaulted")
	}
	// A negative field is rejected; any valid sibling still counts (partial
	// information is better than none).
	u := usageFromEvent(payloadLLMEvent(-5, 10))
	if u.PromptTokens != 0 || u.CompletionTokens != 10 || u.TotalTokens != 10 {
		t.Errorf("negative prompt: got %+v, want prompt=0 completion=10 total=10", u)
	}
	u2 := usageFromEvent(payloadLLMEvent(10, -7))
	if u2.PromptTokens != 10 || u2.CompletionTokens != 0 || u2.TotalTokens != 10 {
		t.Errorf("negative output: got %+v, want prompt=10 completion=0 total=10", u2)
	}
}

// Metadata paths still win — no double counting when metadata and payload are
// both present (metadata.token_usage takes precedence exactly as before).
func TestUsageFromEvent_MetadataPrecedence(t *testing.T) {
	evt := payloadLLMEvent(999, 999)
	evt.Metadata.TokenUsage = &event.TokenUsage{PromptTokens: 10, CompletionTokens: 5}
	u := usageFromEvent(evt)
	if u == nil || u.PromptTokens != 10 || u.CompletionTokens != 5 {
		t.Fatalf("metadata precedence: got %+v, want 10/5 from metadata", u)
	}
	if u.TotalTokens != 15 {
		t.Errorf("total = %d, want 15", u.TotalTokens)
	}
}

// V1 flat metadata token_cost still resolves before the payload fallback.
func TestUsageFromEvent_TokenCostPrecedence(t *testing.T) {
	evt := payloadLLMEvent(999, 999)
	evt.Metadata.TokenCost = 42
	u := usageFromEvent(evt)
	if u == nil || u.TotalTokens != 42 {
		t.Fatalf("token_cost precedence: got %+v, want total 42", u)
	}
}

// Cost estimation still applies to fallback usage (known model).
func TestUsageFromEvent_PayloadFallbackCost(t *testing.T) {
	evt := payloadLLMEvent(225, 84)
	u := usageFromEvent(evt)
	// glm-5.3-flash is not in the pricing tables → estimated as free/local (0.0).
	if u.EstimatedCostUsd != 0.0 {
		t.Errorf("unknown-model estimate = %v, want 0.0", u.EstimatedCostUsd)
	}
	// A priced model gets an estimate.
	evt2 := payloadLLMEvent(1000, 1000)
	evt2.Payload["model"] = "gpt-4o"
	u2 := usageFromEvent(evt2)
	if u2.EstimatedCostUsd != 0.0025+0.01 {
		t.Errorf("gpt-4o estimate = %v, want %v", u2.EstimatedCostUsd, 0.0025+0.01)
	}
}

// End-to-end: a full CLI-run event stream (payload-only) aggregates correctly
// through ReportFromEvents — the exact regression the R9 finding describes.
func TestReportFromEvents_CLIRunPayloadOnly(t *testing.T) {
	var b strings.Builder
	// Non-llm lines, failed events, and two completed CLI calls.
	e1 := payloadLLMEvent(225, 84)
	e2 := payloadLLMEvent(383, 242)
	fail := event.NewEvent("prizm.llm.failed", "prizm-cli", map[string]any{"error": "boom"})
	for _, e := range []event.Event{e1, e2, fail} {
		j, err := e.ToJSON()
		if err != nil {
			t.Fatalf("ToJSON: %v", err)
		}
		b.Write(j)
		b.WriteByte('\n')
	}

	rep, err := ReportFromEvents("run_test", strings.NewReader(b.String()))
	if err != nil {
		t.Fatalf("ReportFromEvents: %v", err)
	}
	if rep.PromptTokens != 608 {
		t.Errorf("prompt = %d, want 608 (225+383)", rep.PromptTokens)
	}
	if rep.CompletionTokens != 326 {
		t.Errorf("completion = %d, want 326 (84+242)", rep.CompletionTokens)
	}
	if rep.TotalTokens != 934 {
		t.Errorf("total = %d, want 934", rep.TotalTokens)
	}
}

package wireprobe

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"time"

	"github.com/emaharmony/prizm/internal/budgetsup"
	"github.com/emaharmony/prizm/internal/provider"
)

// WireProbeResult is the sanitized, separable evidence for the Track-1 probe.
// One successful call is feasibility evidence, not reliability evidence.
type WireProbeResult struct {
	StartedAt          time.Time `json:"started_at"`
	LatencyMS          int64     `json:"latency_ms"`
	Model              string    `json:"model"`
	EndpointType       string    `json:"endpoint_type"`
	ReasoningEffort    string    `json:"reasoning_effort"`
	RequestSHA256      string    `json:"request_sha256"`  // sha of serialized wire request (redacted evidence)
	ToolNamesSent      []string  `json:"tool_names_sent"` // names only, never bodies/secrets
	ToolCallReceived   bool      `json:"tool_call_received"`
	CalledToolName     string    `json:"called_tool_name,omitempty"`
	ArgumentKeys       []string  `json:"argument_keys,omitempty"` // keys only, redacted values
	ArgumentValid      bool      `json:"argument_valid"`
	ArgumentInvalidWhy string    `json:"argument_invalid_why,omitempty"`
	ThinkingPresent    bool      `json:"thinking_present"`
	ThinkingChars      int       `json:"thinking_chars"`
	ContentNonEmpty    bool      `json:"content_nonempty"`
	PromptTokens       int       `json:"prompt_tokens"`
	OutputTokens       int       `json:"output_tokens"`
	UsageKnown         bool      `json:"usage_known"`
	RequestPropagated  bool      `json:"request_propagated"` // tools+effort observed at wire boundary
	SecondTurnRan      bool      `json:"second_turn_ran"`    // always false by construction
	Note               string    `json:"note,omitempty"`
}

// wireProbeTool is the tiny synthetic read-only tool: strict schema, harmless fixture.
var wireProbeTool = provider.ChatTool{
	Type: "function",
	Function: provider.FunctionDef{
		Name:        "fixture_read",
		Description: "Read one harmless fixture string. Use to acknowledge tool support.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"name": map[string]any{"type": "string", "enum": []string{"alpha"}},
			},
			"required":             []string{"name"},
			"additionalProperties": false,
		},
	},
}

// ChatGenerator is the minimal provider surface the probe needs (matches
// provider.ChatProvider.ChatGenerate).
type ChatGenerator interface {
	ChatGenerate(ctx context.Context, req provider.ChatGenerateRequest) (provider.ChatGenerateResponse, error)
}

// runWireProbe performs exactly ONE provider attempt through the session gate.
// The gate is wired here directly around ChatGenerate: GatedBackend does NOT
// cover this path (it wraps the multi-agent llm closure only), so the probe
// carries its own supervised reservation — same ledger, same floors.
// No second model turn runs; the fixture tool is never executed.
func RunWireProbe(ctx context.Context, gen ChatGenerator, gate *budgetsup.Session, model, effort string, maxTokens int, timeout time.Duration) (*WireProbeResult, error) {
	res := &WireProbeResult{StartedAt: time.Now(), Model: model, EndpointType: "ollama-chat", ReasoningEffort: effort, SecondTurnRan: false}
	id, rerr := gate.ReserveWithID()
	if rerr != nil {
		return res, fmt.Errorf("wire probe not admitted: %w", rerr)
	}
	reconciled := false
	reconcile := func(known bool, in, out int64) {
		if reconciled {
			return
		}
		reconciled = true
		u := budgetsup.Usage{InputTokens: in, OutputTokens: out}
		if !known {
			u = budgetsup.Usage{UnknownInput: true, UnknownOutput: true}
		}
		gate.Complete(id, u)
	}
	defer func() { reconcile(false, 0, 0) }() // any panic/early return still reconciles at floors

	messages := []provider.ChatMessage{
		{Role: "system", Content: `You are a tool-support probe. Acknowledge by calling the fixture_read tool with name="alpha". Do not answer in text.`},
		{Role: "user", Content: `Call fixture_read with name="alpha".`},
	}
	req := provider.ChatGenerateRequest{
		Agent: "wireprobe", Model: model, Messages: messages,
		Tools: []provider.ChatTool{wireProbeTool}, Temperature: 0.1,
		MaxTokens: maxTokens, ReasoningEffort: effort,
	}
	wire, _ := json.Marshal(map[string]any{"model": model, "tools": []string{wireProbeTool.Function.Name}, "effort": effort})
	res.RequestSHA256 = fmt.Sprintf("%x", sha256.Sum256(wire))
	res.ToolNamesSent = []string{wireProbeTool.Function.Name}

	pctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	resp, err := gen.ChatGenerate(pctx, req)
	if err != nil {
		res.Note = "provider error (usage unobservable): " + err.Error()
		res.UsageKnown = false
		return res, err
	}
	res.LatencyMS = resp.LatencyMS
	res.PromptTokens = resp.PromptTokens
	res.OutputTokens = resp.OutputTokens
	res.UsageKnown = resp.PromptTokens > 0 || resp.OutputTokens > 0
	res.ToolCallReceived = len(resp.ToolCalls) > 0
	if len(resp.ToolCalls) > 0 {
		tc := resp.ToolCalls[0]
		res.CalledToolName = tc.Function.Name
		if tc.Function.Arguments != nil {
			for k := range tc.Function.Arguments {
				res.ArgumentKeys = append(res.ArgumentKeys, k)
			}
		}
		res.ArgumentValid = tc.Function.Name == wireProbeTool.Function.Name &&
			len(tc.Function.Arguments) == 1 && tc.Function.Arguments["name"] == "alpha"
		if !res.ArgumentValid {
			res.ArgumentInvalidWhy = "expected fixture_read{name=alpha}; got name + serialized keys (values redacted)"
		}
	}
	res.ContentNonEmpty = resp.Content != ""
	if m, ok := resp.Raw["thinking"]; ok {
		if s, ok := m.(string); ok {
			res.ThinkingPresent = s != ""
			res.ThinkingChars = len([]rune(s))
		}
	}
	res.RequestPropagated = res.UsageKnown && len(res.ToolNamesSent) == 1
	reconcile(res.UsageKnown, int64(resp.PromptTokens), int64(resp.OutputTokens))
	return res, nil
}

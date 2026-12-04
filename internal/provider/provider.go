// Package provider defines the LLM provider interface for Prizm.
//
// Provider implementations live in sub-packages:
//   - provider/mock     — deterministic mock for testing
//   - provider/ollama    — local Ollama instances (/api/generate)
//   - provider/openai    — OpenAI and OpenAI-compatible APIs
//   - provider/chain     — provider chaining with tier-based fallback
//
// Import the sub-package directly to use a provider:
//
//	import "github.com/emaharmony/prizm/internal/provider/mock"
//	p := mock.New()
package provider

import (
	"context"
	"errors"
	"time"
)

// HTTPFailure is a safe provider transport diagnosis. It intentionally omits
// response bodies and request data so it can cross durable execution boundaries.
type HTTPFailure struct {
	StatusCode     int
	RetryAfterWait time.Duration
}

func (e *HTTPFailure) Error() string { return "provider: HTTP request failed" }

func (e *HTTPFailure) HTTPStatusCode() int {
	if e == nil || e.StatusCode < 100 || e.StatusCode > 599 {
		return 0
	}
	return e.StatusCode
}

func (e *HTTPFailure) RetryAfter() time.Duration {
	if e == nil || e.RetryAfterWait <= 0 {
		return 0
	}
	return e.RetryAfterWait
}

// Provider is the interface for LLM generation backends.
type Provider interface {
	Generate(ctx context.Context, req GenerateRequest) (GenerateResponse, error)
}

// RunScope confines a provider invocation to a durable run workspace. It is
// used only by providers that can launch their own local tools.
type RunScope struct {
	Workspace string
	ReadOnly  bool
}

// RunScopedProvider is an optional provider boundary for backends that can
// execute native tools. Callers use it to prevent a delegated run from falling
// back to a process-global workspace or a mutation-capable native sandbox.
type RunScopedProvider interface {
	Provider
	GenerateInRunScope(context.Context, GenerateRequest, RunScope) (GenerateResponse, error)
}

// NativeToolProvider identifies a backend that can execute tools outside
// Prizm's governed tool executor. Such a backend must be run-scoped whenever
// it participates in delegated execution.
type NativeToolProvider interface {
	Provider
	UsesNativeTools() bool
}

// ErrQuotaExhausted indicates a provider/model has hit an account-level
// usage quota (e.g. "weekly usage limit reached"), as opposed to a
// transient rate limit. Implementations should wrap their returned error
// with this (fmt.Errorf("...: %w", ErrQuotaExhausted)) when they detect
// this condition, so FailoverProvider knows not to retry the same target
// and to skip it for the rest of the process's lifetime — retrying
// immediately (or on the next message) can't succeed since the quota
// won't reset until the provider's own billing cycle does.
var ErrQuotaExhausted = errors.New("provider: quota exhausted")

// GenerateRequest is the input to a provider's Generate call.
type GenerateRequest struct {
	RunID         string  `json:"run_id"`
	CorrelationID string  `json:"correlation_id"`
	Agent         string  `json:"agent"`
	Project       string  `json:"project"`
	Task          string  `json:"task"`
	Prompt        string  `json:"prompt"`
	System        string  `json:"system,omitempty"` // V76: System prompt for cache_control support
	Model         string  `json:"model"`
	Temperature   float64 `json:"temperature"`
	MaxTokens     int     `json:"max_tokens"`
	// ReasoningEffort optionally selects a model-supported named thinking level
	// (e.g. low|high|max for GLM-5.3-family models). Empty string preserves the
	// provider default. Providers reject unsupported values explicitly rather
	// than silently mapping them.
	ReasoningEffort string `json:"reasoning_effort,omitempty"`
}

// GenerateResponse is the result from a provider's Generate call.
type GenerateResponse struct {
	Text         string         `json:"text"`
	Model        string         `json:"model"`
	Provider     string         `json:"provider"`
	LatencyMS    int64          `json:"latency_ms"`
	PromptTokens int            `json:"prompt_tokens"`
	OutputTokens int            `json:"output_tokens"`
	Raw          map[string]any `json:"raw,omitempty"`
	// ThinkingChars is a provider-confirmed observable: the length of the
	// model's returned <think> text (0 when none was returned). It corroborates
	// that a named reasoning effort CHANGED server behavior; it does not by
	// itself characterize the effect. HTTP 200 alone proves nothing (Batch 7 §1).
	ThinkingChars   int    `json:"thinking_chars,omitempty"`
	EffortRequested string `json:"effort_requested,omitempty"`
	EffortObserved  string `json:"effort_observed,omitempty"` // "thinking-present" | "thinking-absent"
}

// ProviderTier classifies providers by cost.
type ProviderTier string

const (
	TierFree ProviderTier = "free"
	TierPaid ProviderTier = "paid"
)

// TokenChunk represents a batch of tokens from a streaming LLM response.
type TokenChunk struct {
	Tokens   []string
	Index    int
	Finished bool
	Error    error
	Raw      map[string]any `json:"raw,omitempty"` // provider-specific metadata (e.g., stop_reason)
}

// StreamingProvider extends Provider with streaming generation capability.
type StreamingProvider interface {
	Provider
	GenerateStream(ctx context.Context, req GenerateRequest) (<-chan TokenChunk, error)
}

// NamedProvider is an optional interface for providers that have a name.
type NamedProvider interface {
	Provider
	Name() string
}

// TieredProvider is an optional interface for cost classification.
type TieredProvider interface {
	Provider
	Tier() ProviderTier
}

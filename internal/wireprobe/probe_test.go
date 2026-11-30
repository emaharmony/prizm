package wireprobe

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/emaharmony/prizm/internal/budgetsup"
	"github.com/emaharmony/prizm/internal/provider"
)

// fakeProbeGen is a deterministic fake ChatGenerator (no live provider).
type fakeProbeGen struct {
	resp provider.ChatGenerateResponse
	err  error
}

func (f *fakeProbeGen) ChatGenerate(ctx context.Context, req provider.ChatGenerateRequest) (provider.ChatGenerateResponse, error) {
	return f.resp, f.err
}

func newProbeGate(t *testing.T, path string, attempts int) *budgetsup.Session {
	t.Helper()
	s, err := budgetsup.OpenSession(path, budgetsup.Limits{MaxAttempts: attempts, MaxInputTokens: -1, MaxOutputTokens: -1, WallClock: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestWireProbeAdmittedAndValidated(t *testing.T) {
	gate := newProbeGate(t, t.TempDir()+"/ledger.json", 1)
	gen := &fakeProbeGen{resp: provider.ChatGenerateResponse{
		Model: "glm-5.3-flash:cloud", PromptTokens: 210, OutputTokens: 18,
		ToolCalls: []provider.ToolCall{{Function: provider.FunctionCall{Name: "fixture_read", Arguments: map[string]any{"name": "alpha"}}}},
		Raw:       map[string]any{"thinking": "short"},
	}}
	res, err := RunWireProbe(context.Background(), gen, gate, "glm-5.3-flash:cloud", "low", 512, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if !res.ToolCallReceived || !res.ArgumentValid || res.ThinkingChars != 5 {
		t.Fatalf("bad probe result: %+v", res)
	}
	if res.SecondTurnRan {
		t.Fatal("second turn must never run")
	}
	if !res.UsageKnown {
		t.Fatal("usage should be known on success")
	}
}

func TestWireProbeErrorReconcilesUnknownFloors(t *testing.T) {
	gate := newProbeGate(t, t.TempDir()+"/ledger.json", 1)
	gen := &fakeProbeGen{err: errors.New("boom")}
	res, err := RunWireProbe(context.Background(), gen, gate, "glm-5.3-flash:cloud", "low", 512, time.Minute)
	if err == nil {
		t.Fatal("expected error surfaced")
	}
	if res.UsageKnown {
		t.Fatal("usage must be unknown on transport error")
	}
	_, _, in, out, unknown, _, _ := gate.Supervisor().Snapshot()
	if in != 2000 || out != 500 || unknown != 2 {
		t.Fatalf("unknown floors not charged: in=%d out=%d unknown=%d", in, out, unknown)
	}
}

func TestWireProbeNotAdmittedWhenBudgetSpent(t *testing.T) {
	path := t.TempDir() + "/ledger.json"
	gate := newProbeGate(t, path, 1)
	gen := &fakeProbeGen{resp: provider.ChatGenerateResponse{PromptTokens: 10}}
	if _, err := RunWireProbe(context.Background(), gen, gate, "m", "low", 1, time.Minute); err != nil {
		t.Fatal(err)
	}
	// Restart-safe: the prior owner releases the ledger (flock), then the
	// ledger reopens with unchanged budget → second probe refused.
	gate.Close()
	gate2 := newProbeGate(t, path, 1)
	calls := 0
	counting := &probeCountingGen{inner: gen, counter: &calls}
	if _, err := RunWireProbe(context.Background(), counting, gate2, "m", "low", 1, time.Minute); err == nil {
		t.Fatal("second probe must be refused by the ledger")
	}
	if calls != 0 {
		t.Fatal("provider invoked despite refusal")
	}
}

type probeCountingGen struct {
	inner   ChatGenerator
	counter *int
}

func (p *probeCountingGen) ChatGenerate(ctx context.Context, req provider.ChatGenerateRequest) (provider.ChatGenerateResponse, error) {
	*p.counter++
	return p.inner.ChatGenerate(ctx, req)
}

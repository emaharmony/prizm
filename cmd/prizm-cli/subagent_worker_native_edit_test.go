package main

import (
	stdcontext "context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/emaharmony/prizm/internal/provider"
	"github.com/emaharmony/prizm/internal/subagent"
	"github.com/emaharmony/prizm/internal/tool"
	v2 "github.com/emaharmony/prizm/internal/workflow/v2"
)

// captureTool records the input envelope the executor passes through after
// native-edit normalization. It never mutates anything.
type captureTool struct{ captured map[string]any }

func (c *captureTool) Name() string { return "apply_patch_proposal" }
func (c *captureTool) Description() string {
	return "captures the normalized proposal envelope for lane tests"
}
func (c *captureTool) Schema() tool.ToolSchema { return tool.ToolSchema{} }
func (c *captureTool) Execute(_ stdcontext.Context, input map[string]any) (tool.ToolResult, error) {
	c.captured = input
	return tool.ToolResult{Success: true, Output: map[string]any{"note": "captured"}, FailureEffect: tool.FailureEffectNoEffects}, nil
}

func nativeEditHarness(t *testing.T) (string, *captureTool, subagent.LLMFunc, func(string, map[string]any) (string, error)) {
	t.Helper()
	ws := t.TempDir()
	run := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = ws
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
	}
	run("init", "-q")
	if err := os.WriteFile(filepath.Join(ws, "calc.go"), []byte("package main\n\nfunc add(a, b int) int {\n\treturn a - b\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	run("add", ".")
	run("commit", "-q", "-m", "seed")

	probe := &chatProbeProvider{response: provider.ChatGenerateResponse{
		Content: `{"type":"tool_request","tool":"apply_patch_proposal","input":{"path":"calc.go","edits":[{"find":"return a - b","replace":"return a + b"}]}}`,
	}}
	registry := provider.NewProviderRegistry()
	registry.Register("text-model", probe, provider.ModelInfo{ProviderName: "text-provider"})
	capture := &captureTool{}
	tools := tool.NewRegistry()
	if err := tools.Register(capture); err != nil {
		t.Fatal(err)
	}
	policy := tool.DefaultPolicyConfig()
	backend := &subAgentBackend{providers: registry, exec: tool.NewExecutor(tools, &policy)}
	llm, parse, execute, err := backend.Bind(subagent.AgentRuntime{AgentID: "developer", Provider: "text-provider", Model: "text-model", WorkDir: ws})
	if err != nil {
		t.Fatal(err)
	}
	turn, err := llm(stdcontext.Background(), []v2.Message{{Role: "user", Content: "fix sub"}}, subagent.ReplyAllowance{})
	if err != nil {
		t.Fatal(err)
	}
	action := parse(turn.Text)
	return ws, capture, llm, func(_ string, in map[string]any) (string, error) {
		return execute(stdcontext.Background(), action.Tool, in)
	}
}

func TestNativeEditLaneDefaultDenial(t *testing.T) {
	t.Setenv("PRIZM_SUBAGENT_NATIVE_EDIT", "")
	_, capture, _, exec := nativeEditHarness(t)
	_, err := exec("apply_patch_proposal", map[string]any{
		"path": "calc.go", "edits": []any{map[string]any{"find": "return a - b", "replace": "return a + b"}},
	})
	var safe *subagent.SafeFailureError
	if !errors.As(err, &safe) || safe.Code != "malformed_tool_input" {
		t.Fatalf("default denial expected SafeFailureError, got %T %v", err, err)
	}
	if capture.captured != nil {
		t.Fatal("tool executed under denied lane")
	}
}

func TestNativeEditLaneConvertsIntentToCanonicalEnvelope(t *testing.T) {
	t.Setenv("PRIZM_SUBAGENT_NATIVE_EDIT", "1")
	_, capture, _, exec := nativeEditHarness(t)
	out, err := exec("apply_patch_proposal", map[string]any{
		"path": "calc.go", "edits": []any{map[string]any{"find": "return a - b", "replace": "return a + b"}},
	})
	if err != nil {
		t.Fatalf("lane execution: %v", err)
	}
	if !strings.Contains(out, "captured") {
		t.Fatalf("unexpected result %q", out)
	}
	if capture.captured == nil || capture.captured["patch"] == nil || capture.captured["base_sha"] == nil {
		t.Fatalf("canonical envelope missing: %#v", capture.captured)
	}
	patch := capture.captured["patch"].(string)
	if !strings.Contains(patch, "-\treturn a - b") || !strings.Contains(patch, "+\treturn a + b") {
		t.Fatalf("derived patch wrong: %q", patch)
	}
}

func TestNativeEditLaneMalformedIntentIsCorrectable(t *testing.T) {
	t.Setenv("PRIZM_SUBAGENT_NATIVE_EDIT", "1")
	_, capture, _, exec := nativeEditHarness(t)
	_, err := exec("apply_patch_proposal", map[string]any{
		"path": "calc.go", "edits": []any{map[string]any{"find": "no such text", "replace": "x"}},
	})
	var corr *subagent.CorrectableToolError
	if !errors.As(err, &corr) || corr.Code != "patch_validation_failed" {
		t.Fatalf("want correctable patch_validation_failed, got %T %v", err, err)
	}
	if capture.captured != nil {
		t.Fatal("tool executed on malformed intent")
	}
}

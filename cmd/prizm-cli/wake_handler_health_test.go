package main

import (
	"os"

	"github.com/emaharmony/prizm/internal/orchestrator"
	"path/filepath"
	"strings"
	"testing"
)

// TestWorkflowHealthCheck_RunLifecycle drives the stateful core:
// run 1 baselines silently, run 2 reports only NEW error signatures.
func TestWorkflowHealthCheck_RunLifecycle(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "test.log")

	logContent := "2026/12/03 10:00:00 [SCHEDULER] started, 3 job(s) registered\n" +
		"2026/12/03 10:06:00 scoped prompt memory requires trusted workspace, run, user\n"
	if err := os.WriteFile(logPath, []byte(logContent), 0o644); err != nil {
		t.Fatal(err)
	}

	// Run 1 (baseline): historical errors exist but NOTHING may be reported.
	if out := workflowHealthCheckRun(&WakeHandler{}, dir, logPath); out != "" {
		t.Fatalf("baseline run must be silent, got: %s", out)
	}

	// Run 2 with no new lines: still silent.
	if out := workflowHealthCheckRun(&WakeHandler{}, dir, logPath); out != "" {
		t.Fatalf("no-news run must be silent, got: %s", out)
	}

	// Run 3 with NEW errors appended: report exactly the new signatures.
	newLines := "2026/12/03 11:00:00 [ORCHESTRATOR] agent lumi inference failed: ollama returned status 410\n" +
		"2026/12/03 11:01:00 [ORCHESTRATOR] agent mango inference failed: ollama returned status 410\n" +
		"2026/12/03 11:02:00 [WAKE] WARN failed to start wake handler: nats dial refused\n"
	if err := os.WriteFile(logPath, []byte(logContent+newLines), 0o644); err != nil {
		t.Fatal(err)
	}
	out := workflowHealthCheckRun(&WakeHandler{}, dir, logPath)
	if out == "" {
		t.Fatal("new errors must be reported")
	}
	for _, want := range []string{"agent lumi inference failed", "agent mango inference failed", "nats dial refused"} {
		if !strings.Contains(out, want) {
			t.Errorf("report missing %q", want)
		}
	}
	// Historical scoped-memory line must never appear.
	if strings.Contains(out, "trusted workspace") {
		t.Error("quiet line leaked into report")
	}
}

func TestWorkflowHealthCheck_DeadModelDetection(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "test.log")
	content := "2026/12/03 12:00:00 [CONTEXT] compression enabled (model: deepseek-v4-flash:cloud, ttl: 5m)\n" +
		"2026/12/03 12:01:00 [CONTEXT] compression enabled (model: glm-5.3-flash:cloud, ttl: 5m)\n"
	if err := os.WriteFile(logPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	findings, _, _ := scanLogForFindings(logPath, 0)
	// First scan baselines silently regardless of content.
	if len(findings) != 0 {
		t.Fatalf("baseline scan must be silent, got %v", findings)
	}
	// Second scan over the same content should surface the dead model once.
	content2 := content + "2026/12/03 13:00:00 [AGENT] fallbacks[0]=deepseek-v4-flash:cloud not found\n"
	if err := os.WriteFile(logPath, []byte(content2), 0o644); err != nil {
		t.Fatal(err)
	}
	findings, _, _ = scanLogForFindings(logPath, int64(len(content)))
	if len(findings) != 1 {
		for i, f := range findings {
			t.Logf("finding %d: kind=%s summary=%s", i, f.Kind, f.Summary)
		}
		t.Fatalf("want 1 finding (dead model), got %d", len(findings))
	}
	if findings[0].Kind != "dead-model" || !strings.Contains(findings[0].Summary, "deepseek-v4-flash:cloud") {
		t.Fatalf("wrong finding: %+v", findings[0])
	}
}

func TestWorkflowHealthCheck_QuietLinesSuppressed(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "test.log")
	content := "2026/12/03 12:00:00 ERROR scoped prompt memory requires trusted workspace, run, user, session\n"
	if err := os.WriteFile(logPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	findings, _, _ := scanLogForFindings(logPath, 0)
	if len(findings) != 0 {
		t.Fatalf("quiet line should be suppressed, got %v", findings)
	}
	// Advance the cursor then append another quiet line — still silent.
	findings, _, _ = scanLogForFindings(logPath, int64(len(content)))
	if len(findings) != 0 {
		t.Fatalf("known noisy-but-tracked lines must never alert, got %v", findings)
	}
}

func TestWorkflowHealthCheck_SchedulerRegistration(t *testing.T) {
	wh := &WakeHandler{}
	// healthLogPath falls back to /tmp/prizm.log which exists in the deploy
	// environment but not unit tests — the check should gracefully return
	// nothing when the log is unreadable rather than panicking.
	_ = wh.checkSchedulerRegistration()
}

func TestWorkflowHealthCheck_ReportFormat(t *testing.T) {
	findings := []healthFinding{
		{Kind: "error", Count: 3, Summary: "agent lumi inference failed: ollama returned status 410", Last: "2026/12/03 10:03:00", Example: "x"},
		{Kind: "dead-model", Count: 1, Summary: "Dead/retired model \"qwen3:8b\" referenced"},
	}
	out := formatHealthReport(findings, "")
	if !strings.Contains(out, "Workflow Health Check") {
		t.Fatal("missing title")
	}
	if !strings.Contains(out, "×3") {
		t.Fatal("missing count multiplier")
	}
	if !strings.Contains(out, "qwen3:8b") {
		t.Fatal("missing dead model name")
	}
	// Silence path: empty findings render as empty string via caller.
	if workflowHealthCheckOutput([]healthFinding{}) != "" {
		t.Fatal("empty findings must produce empty output (stay silent)")
	}
}

func TestWakeActionChannelPrecedence(t *testing.T) {
	// Payload beats config beats code default.
	cfg := &orchestrator.Config{Prizm: orchestrator.PrizmConfig{
		WakeActions: map[string]orchestrator.WakeActionConfig{
			"workflow_health_check": {Channel: "222"},
		},
	}}
	if got := resolveWakeChannel(cfg, "workflow_health_check", "333", map[string]any{"channel": "111"}); got != "111" {
		t.Errorf("payload should win: got %q", got)
	}
	if got := resolveWakeChannel(cfg, "workflow_health_check", "333", map[string]any{}); got != "222" {
		t.Errorf("config should beat fallback: got %q", got)
	}
	if got := resolveWakeChannel(cfg, "other_action", "333", map[string]any{}); got != "333" {
		t.Errorf("unconfigured action falls back: got %q", got)
	}
	if got := resolveWakeChannel(nil, "workflow_health_check", "333", map[string]any{}); got != "333" {
		t.Errorf("nil config falls back: got %q", got)
	}
	// Empty payload channel must NOT zero out the fallback.
	if got := resolveWakeChannel(nil, "workflow_health_check", "333", map[string]any{"channel": ""}); got != "333" {
		t.Errorf("empty payload channel means no override: got %q", got)
	}
}

func TestWakeActionEventTriggerGate(t *testing.T) {
	// No config → cron-only, event triggers disabled.
	wh := &WakeHandler{}
	if wh.healthTriggersOnRunEnd() {
		t.Fatal("default must be cron-only (no config)")
	}
	// trigger: event → enabled.
	wh = &WakeHandler{cfg: &orchestrator.Config{Prizm: orchestrator.PrizmConfig{
		WakeActions: map[string]orchestrator.WakeActionConfig{
			"workflow_health_check": {Trigger: "event"},
		},
	}}}
	if !wh.healthTriggersOnRunEnd() {
		t.Error("trigger=event must enable run-end checks")
	}
	// trigger: cron explicitly → disabled.
	wh = &WakeHandler{cfg: &orchestrator.Config{Prizm: orchestrator.PrizmConfig{
		WakeActions: map[string]orchestrator.WakeActionConfig{
			"workflow_health_check": {Trigger: "cron"},
		},
	}}}
	if wh.healthTriggersOnRunEnd() {
		t.Error("trigger=cron must NOT enable run-end checks")
	}
	// trigger: both → enabled.
	wh = &WakeHandler{cfg: &orchestrator.Config{Prizm: orchestrator.PrizmConfig{
		WakeActions: map[string]orchestrator.WakeActionConfig{
			"workflow_health_check": {Trigger: "both"},
		},
	}}}
	if !wh.healthTriggersOnRunEnd() {
		t.Error("trigger=both must enable run-end checks")
	}
}

func TestPingChannelForAction(t *testing.T) {
	cfg := &orchestrator.Config{Prizm: orchestrator.PrizmConfig{
		WakeActions: map[string]orchestrator.WakeActionConfig{
			"workflow_health_check": {Channel: "cfg-chan"},
		},
	}}
	if got := pingChannelForAction(cfg, "workflow_health_check"); got != "cfg-chan" {
		t.Errorf("config channel must win: got %q", got)
	}
	// No config → code fallback.
	if got := pingChannelForAction(nil, "workflow_health_check"); got == "" {
		t.Error("code fallback expected for known action")
	}
	// Unknown action, no config → empty.
	if got := pingChannelForAction(nil, "no_such_action"); got != "" {
		t.Errorf("unknown action must resolve empty, got %q", got)
	}
}

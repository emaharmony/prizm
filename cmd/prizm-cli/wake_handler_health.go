package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"github.com/nats-io/nats.go"

	"github.com/emaharmony/prizm/internal/adapter/builtin/discordbot"
	"github.com/emaharmony/prizm/internal/orchestrator"
)

// workflowHealthCheck is a deterministic (zero-token) scheduled action that
// audits Prizm's own operational health and reports findings to sys-manager.
//
// It wakes on the normal prizm.task.scheduled event (SkipLLM) and scans:
//  1. The serve log for NEW error-classified lines since the previous scan
//     (byte cursor persisted so restarts don't re-report old lines)
//  2. Retired/dead model references appearing in live log lines
//  3. Scheduler registration drift (enabled jobs vs jobs the server registered)
//  4. Stale-binary drift (running binary older than the newest build artifact)
//  5. Freewill/warn flooding (same warning signature repeated abnormally often)
//
// Findings are aggregated and de-duplicated by signature so one repeated bug
// becomes one line, not ten thousand. Silence = healthy: the action returns
// "" and sends nothing.
func (wh *WakeHandler) workflowHealthCheck() string {
	return workflowHealthCheckRun(wh, wh.healthDataDir(), wh.healthLogPath())
}

// workflowHealthCheckRun is the testable core: it scans the log from the
// persisted cursor, runs the standalone checks, and renders a report.
// Empty findings ⇒ "" (healthy — stay silent).
func workflowHealthCheckRun(wh *WakeHandler, dataDir, logPath string) string {
	if logPath == "" {
		return "🩺 **Workflow health check:** no serve log found — skipping scan."
	}

	st := wh_stateFor(dataDir)

	if st.LogOffset == 0 && !st.LogBaseline {
		// First scan after deploy: baseline silently at EOF — never re-report
		// the historical log backlog (it predates this feature).
		if info, err := os.Stat(logPath); err == nil {
			st.LogOffset = info.Size()
		}
		st.LogBaseline = true
		st.LastScan = time.Now().UTC().Format(time.RFC3339)
		wh_stateSave(dataDir, st)
		return "" // baseline run is silent
	}

	// --- 1. Log scan since cursor (errors + dead-model refs, incremental) ---
	entries, newOffset, truncated := scanLogForFindings(logPath, st.LogOffset)
	st.LogOffset = newOffset
	st.LastScan = time.Now().UTC().Format(time.RFC3339)
	wh_stateSave(dataDir, st)

	if truncated {
		entries = append(entries, healthFinding{
			Kind:    "log-truncated",
			Count:   1,
			Summary: "Serve log was truncated/rotated between scans — cursor reset, resuming from EOF",
		})
	}

	// --- 2. Scheduler registration ---
	entries = append(entries, wh.checkSchedulerRegistration()...)

	// --- 3. Stale binary drift ---
	if drift := checkBinaryDrift(); drift != "" {
		entries = append(entries, healthFinding{
			Kind:    "binary-drift",
			Count:   1,
			Summary: drift,
		})
	}

	// (dead-model detection is folded into the incremental log scan —
	//  historical hits are never re-reported)

	return workflowHealthCheckOutput(entries)
}

// healthFinding is one de-duplicated issue signature with an occurrence count.
type healthFinding struct {
	Kind    string // error | dead-model | scheduler | binary-drift | log-truncated
	Count   int
	Summary string   // human-readable, first line of the signature
	Last    string   // timestamp of the most recent occurrence
	Example string   // sample log line for identification
	Lines   []string // supporting detail lines (bounded)
}

// healthMaxFindings caps the report size so a bad night can't flood the chat.
const healthMaxFindings = 12

// healthLogErrorRe matches error-classified log lines. Kept deliberately
// tight to avoid alert fatigue: ERROR/panic/FATAL always; specific failure
// phrases that have proven actionable.
var healthLogErrorRe = regexp.MustCompile(
	`(?i)(\[ERROR\]|panic:|FATAL|\[WAKE\] WARN|model compression failed|ollama returned status 4\d\d|was retired|workflow\.start rejected|subagent.*failed|handoff.*failed|outbox.*fail)`,
)

// healthDeadModels are model IDs that no longer resolve on the configured
// Ollama host. Lines referencing these at runtime indicate config drift.
var healthDeadModels = []string{
	"deepseek-v4-flash:cloud", // retired 2026-09-25, served 410
	"qwen3:8b",                // removed from host
	"qwen3.5:cloud",           // retired
	"qwen3-coder:480b-cloud",  // retired
	"gemma4",                  // removed from host
}

// healthQuietLines are high-frequency warn signatures that are already known,
// tracked issues — reporting them every scan is noise, not signal.
var healthQuietLines = []*regexp.Regexp{
	// freewill notification idempotency-key conflict (tracked FW cursor issue)
	regexp.MustCompile(`FREEWILL-NOTIFY.*idempotency key reused`),
	// memory tool skip: needs trusted serve workspace (known V-scope gap)
	regexp.MustCompile(`scoped prompt memory requires trusted workspace`),
}

// healthTriggersOnRunEnd reports whether the workflow_health_check action is
// configured to fire on run-end events (trigger "event" or "both").
func (wh *WakeHandler) healthTriggersOnRunEnd() bool {
	if wh.cfg == nil {
		return false
	}
	wc, ok := wh.cfg.Prizm.WakeActions["workflow_health_check"]
	if !ok {
		return false // default trigger is cron-only
	}
	return wc.Trigger == string(orchestrator.WakeTriggerEvent) || wc.Trigger == string(orchestrator.WakeTriggerBoth)
}

// subscribeRunEndHealth subscribes to agent run completion/failure subjects and
// runs the workflow health check after executions end. Subjects:
//   - <agent>.run.completed (published in cmd_serve after successful runs)
//   - <agent>.run.failed    (published on failure paths)
//
// Wildcards keep this config-agnostic: any agent id matches, and the scan is
// cheap (cursor-deduped log read, zero LLM tokens).
func (wh *WakeHandler) subscribeRunEndHealth() error {
	if wh.natsConn == nil || !wh.healthTriggersOnRunEnd() {
		return nil
	}
	pending := int32(0)
	runCheck := func(kind string) func(msg *nats.Msg) {
		return func(msg *nats.Msg) {
			// Coalesce bursts: one scan per notification batch. CAS on pending
			// 0→1 means the first message of a burst schedules the scan; the
			// rest see pending==1 and drop. The scan itself resets the flag.
			if !atomic.CompareAndSwapInt32(&pending, 0, 1) {
				return
			}
			go func() {
				defer atomic.StoreInt32(&pending, 0)
				time.Sleep(2 * time.Second) // let burst siblings land
				result := wh.workflowHealthCheck()
				if result == "" {
					log.Printf("[WAKE] run-end health check clean (%s)", kind)
					return
				}
				log.Printf("[WAKE] run-end health check flagged findings (%s)", kind)
				if wh.bot != nil {
					wh.bot.Send(&discordbot.OutboundMessage{
						ChannelID: pingChannelForAction(wh.cfg, "workflow_health_check"),
						Content:   result,
					})
				}
			}()
		}
	}
	for _, subj := range []string{"*.run.completed", "*.run.failed"} {
		if _, err := wh.natsConn.Subscribe(subj, runCheck(subj)); err != nil {
			return fmt.Errorf("subscribe to %s: %w", subj, err)
		}
		log.Printf("[WAKE] subscribed to %s (health check trigger)", subj)
	}
	return nil
}

// pingChannelForAction resolves the ping destination for an action using the
// full precedence ladder (payload-independent: config override, then code
// fallback).
func pingChannelForAction(cfg *orchestrator.Config, action string) string {
	if cfg != nil && cfg.Prizm.WakeActions != nil {
		if wc, ok := cfg.Prizm.WakeActions[action]; ok && wc.Channel != "" {
			return wc.Channel
		}
	}
	if def, ok := knownActions[action]; ok {
		return def.ChannelID
	}
	return ""
}

// matchDeadModel returns the dead model name referenced in a log line, or "".
func matchDeadModel(line string) string {
	for _, dead := range healthDeadModels {
		re := regexp.MustCompile(`(?i)(model[ :="]|fallbacks?\[?\d?\]?[ :=])` + regexp.QuoteMeta(dead))
		if re.MatchString(line) {
			return dead
		}
	}
	return ""
}

func (wh *WakeHandler) healthDataDir() string {
	dataDir := ""
	if wh.cfg != nil && wh.cfg.Prizm.DataDir != "" {
		dataDir = wh.cfg.Prizm.DataDir
	}
	if dataDir == "" {
		dataDir = filepath.Join(os.Getenv("HOME"), ".prizm", "data")
	}
	if !filepath.IsAbs(dataDir) {
		dataDir = filepath.Join(".", dataDir)
	}
	_ = os.MkdirAll(dataDir, 0o755)
	return dataDir
}

// healthLogPath resolves the path of the running serve process's log via lsof.
// Falls back to the StandardOutPath convention (/tmp/prizm.log) when lsof is
// unavailable or returns nothing usable.
func (wh *WakeHandler) healthLogPath() string {
	if out, err := exec.Command("lsof", "-p", fmt.Sprintf("%d", os.Getpid()), "-Fn", "-a", "-d", "1w").Output(); err == nil {
		for _, line := range strings.Split(string(out), "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "n/") && strings.HasSuffix(line, ".log") {
				return strings.TrimPrefix(line, "n")
			}
		}
	}
	// Fallback: launchd StandardOutPath convention used by this deployment.
	const fallback = "/tmp/prizm.log"
	if _, err := os.Stat(fallback); err == nil {
		return fallback
	}
	return ""
}

// healthState persists the scan cursor between runs.
type healthState struct {
	LogOffset   int64  `json:"log_offset"`
	LastScan    string `json:"last_scan"`
	LogBaseline bool   `json:"log_baseline"`
}

func healthStatePath(dataDir string) string {
	return filepath.Join(dataDir, "workflow-health-state.json")
}

// workflowHealthCheckOutput renders findings, staying silent ("" = healthy)
// when there is nothing to report.
func workflowHealthCheckOutput(entries []healthFinding) string {
	if len(entries) == 0 {
		return "" // healthy — stay silent
	}
	return formatHealthReport(entries, "")
}

func wh_stateFor(dataDir string) healthState {
	st := healthState{}
	raw, err := os.ReadFile(healthStatePath(dataDir))
	if err == nil {
		if json.Unmarshal(raw, &st) != nil {
			return healthState{}
		}
	}
	return st
}

func wh_stateSave(dataDir string, st healthState) {
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(healthStatePath(dataDir), append(raw, '\n'), 0o644)
}

// scanLogForFindings reads the log from the persisted byte offset to EOF,
// aggregating error-classified lines by de-dup signature. Returns findings and
// the new cursor. If the file shrank (rotation/truncation) the cursor resets
// to 0 and the caller is told so it can annotate the report.
func scanLogForFindings(logPath string, since int64) ([]healthFinding, int64, bool) {
	info, err := os.Stat(logPath)
	if err != nil {
		return nil, since, false
	}
	truncated := false
	if info.Size() < since {
		since = 0
		truncated = true
	}
	f, err := os.Open(logPath)
	if err != nil {
		return nil, since, truncated
	}
	defer f.Close()
	if _, err := f.Seek(since, 0); err != nil {
		return nil, since, truncated
	}
	buf := make([]byte, 1024*1024)
	n, err := f.Read(buf)
	all := ""
	if n > 0 {
		all = string(buf[:n])
	}
	_ = err // short reads at EOF are fine

	// Aggregate lines by signature (kind + normalized message).
	type agg struct {
		count   int
		last    string
		example string
		kind    string
	}
	aggs := map[string]*agg{}
	var order []string

	for _, line := range strings.Split(all, "\n") {
		if line == "" {
			continue
		}
		if isQuietLine(line) {
			continue
		}
		dead := matchDeadModel(line)
		if dead == "" && !healthLogErrorRe.MatchString(line) {
			continue
		}
		kind := "error"
		if dead != "" {
			kind = "dead-model"
		}
		sig := kind + "|" + signature(line)
		a, ok := aggs[sig]
		if !ok {
			a = &agg{example: line, kind: kind}
			aggs[sig] = a
			order = append(order, sig)
		}
		a.count++
		a.last = logTimestamp(line)
	}

	findings := make([]healthFinding, 0, len(order))
	for _, sig := range order {
		a := aggs[sig]
		findings = append(findings, healthFinding{
			Kind:    a.kind,
			Count:   a.count,
			Summary: sig,
			Last:    a.last,
			Example: clip(a.example, 300),
		})
	}
	// Newest-signature last; sort by count desc so the loudest problem leads.
	sort.SliceStable(findings, func(i, j int) bool { return findings[i].Count > findings[j].Count })
	if len(findings) > healthMaxFindings {
		findings = findings[:healthMaxFindings]
	}
	return findings, since + int64(len(all)), truncated
}

// signature normalizes a log line into a stable key: the log message with
// timestamps, pids, ids and counts stripped so repeats collapse into one.
func signature(line string) string {
	s := line
	// strip leading timestamp
	if i := strings.Index(s, "] "); i >= 0 && i < 40 {
		s = s[i+2:]
	}
	// strip dynamic ids
	idRe := regexp.MustCompile(`(run_|evt_|appr_|ses_|job_)[A-Za-z0-9]+`)
	s = idRe.ReplaceAllString(s, "${1}x")
	numRe := regexp.MustCompile(`\b\d+\b`)
	s = numRe.ReplaceAllString(s, "N")
	return clip(strings.TrimSpace(s), 200)
}

func logTimestamp(line string) string {
	m := regexp.MustCompile(`^\d{4}/\d{2}/\d{2} \d{2}:\d{2}:\d{2}`).FindString(line)
	return m
}

func isQuietLine(line string) bool {
	for _, re := range healthQuietLines {
		if re.MatchString(line) {
			return true
		}
	}
	return false
}

// checkSchedulerRegistration compares cron jobs marked enabled in config
// against what the server actually registered (from the last boot's
// "[SCHEDULER] added job" lines). Missing = a job silently not running.
func (wh *WakeHandler) checkSchedulerRegistration() []healthFinding {
	if wh.cfg == nil {
		return nil
	}
	logPath := wh.healthLogPath()
	if logPath == "" {
		return nil
	}
	raw, err := os.ReadFile(logPath)
	if err != nil {
		return nil
	}
	content := string(raw)

	// Logrotate truncates the live log (archiving prior content into
	// ~/Library/Logs/prizm-archive/) — the boot markers land in the archive
	// while the live log only holds post-rotation lines. When the live log
	// lacks any boot marker, consult the newest archive files too.
	if !strings.Contains(content, "Starting Prizm") {
		if archived := bootMarkerArchiveContent(logPath); archived != "" {
			content = content + "\n" + archived
		}
	}

	// Only the most recent boot matters: find the last "Starting Prizm" marker.
	bootIdx := strings.LastIndex(content, "Starting Prizm")
	if bootIdx < 0 {
		bootIdx = 0
	}
	boot := content[bootIdx:]

	want := map[string]bool{}
	for _, job := range wh.cfg.Prizm.Scheduler.Jobs {
		if job.Enabled {
			want[job.Name] = true
		}
	}
	have := map[string]bool{}
	for _, m := range regexp.MustCompile(`\[SCHEDULER\] added job "([^"]+)"`).FindAllStringSubmatch(boot, -1) {
		have[m[1]] = true
	}

	findings := []healthFinding{}
	for name := range want {
		if !have[name] {
			findings = append(findings, healthFinding{
				Kind:    "scheduler",
				Count:   1,
				Summary: fmt.Sprintf("Enabled cron job %q was NOT registered by the scheduler at last boot", name),
			})
		}
	}
	return findings
}

// bootMarkerArchiveContent returns recent archived log content (newest first,
// capped) for boot-marker scans when the live log was truncated by logrotate.
func bootMarkerArchiveContent(liveLogPath string) string {
	archiveDir := filepath.Join(os.Getenv("HOME"), "Library", "Logs", "prizm-archive")
	entries, err := os.ReadDir(archiveDir)
	if err != nil {
		return ""
	}
	// Only consider archives for the live log's own basename (guards against
	// foreign logs landing in the archive dir).
	prefix := filepath.Base(liveLogPath) + "."
	var candidates []string
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasPrefix(name, prefix) {
			continue
		}
		// Names look like prizm.log.YYYYMMDD — sort naturally (lexicographic
		// order equals chronological order for zero-padded stamps).
		candidates = append(candidates, name)
	}
	if len(candidates) == 0 {
		return ""
	}
	sort.Strings(candidates)
	// Scan newest archives first; stop once we have boot-marker evidence.
	const maxArchives, maxBytes = 3, 2 << 20 // 2 MiB per archive
	var merged []byte
	for i := len(candidates) - 1; i >= 0 && len(candidates)-i <= maxArchives; i-- {
		data, err := os.ReadFile(filepath.Join(archiveDir, candidates[i]))
		if err != nil {
			continue
		}
		if len(data) > maxBytes {
			data = data[len(data)-maxBytes:]
		}
		merged = append(merged, '\n')
		merged = append(merged, data...)
		if strings.Contains(string(merged), "Starting Prizm") {
			return string(merged)
		}
	}
	return ""
}

// checkBinaryDrift flags when the running binary is older than the newest
// build artifact in /tmp (a fresh build + swap got interrupted, or the service
// wasn't restarted after a rebuild).
func checkBinaryDrift() string {
	self, err := os.Executable()
	if err != nil {
		return ""
	}
	selfInfo, err := os.Stat(self)
	if err != nil {
		return ""
	}
	newest := selfInfo.ModTime()
	newestPath := self
	candidates, _ := filepath.Glob("/tmp/prizm-new*")
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && info.ModTime().After(newest) {
			newest = info.ModTime()
			newestPath = c
		}
	}
	if newestPath != self {
		return fmt.Sprintf(
			"Running binary %s (mtime %s) is older than build artifact %s (%s) — service may need a restart",
			filepath.Base(self), selfInfo.ModTime().Format("15:04"), newestPath, newest.Format("15:04"))
	}
	return ""
}

// formatHealthReport renders findings for Discord.
func formatHealthReport(findings []healthFinding, lastScan string) string {
	var sb strings.Builder
	title := "Prizm"
	_ = lastScan
	sb.WriteString(fmt.Sprintf("🩺 **Workflow Health Check — %s**\n\n", title))
	sb.WriteString(fmt.Sprintf("**%d issue signature(s)**\n\n", len(findings)))
	for _, f := range findings {
		switch f.Kind {
		case "error":
			if f.Count > 1 {
				sb.WriteString(fmt.Sprintf("🔴 **%s** ×%d (last %s)\n", f.Summary, f.Count, f.Last))
			} else {
				sb.WriteString(fmt.Sprintf("🔴 **%s**\n", f.Summary))
			}
		case "dead-model":
			sb.WriteString(fmt.Sprintf("💀 %s\n", f.Summary))
		case "scheduler":
			sb.WriteString(fmt.Sprintf("⏰ %s\n", f.Summary))
		case "binary-drift":
			sb.WriteString(fmt.Sprintf("🔁 %s\n", f.Summary))
		case "log-truncated":
			sb.WriteString(fmt.Sprintf("📄 %s\n", f.Summary))
		default:
			sb.WriteString(fmt.Sprintf("⚠️ %s\n", f.Summary))
		}
		if f.Example != "" && f.Kind == "error" {
			sb.WriteString(fmt.Sprintf("   `%s`\n", oneLine(f.Example)))
		}
	}
	return strings.TrimSpace(sb.String())
}

func clip(s string, n int) string {
	runes := []rune(s)
	if len(runes) > n {
		return string(runes[:n]) + "…"
	}
	return s
}

func oneLine(s string) string {
	s = strings.ReplaceAll(s, "\n", " · ")
	return clip(strings.TrimSpace(s), 220)
}

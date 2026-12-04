package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/emaharmony/prizm/internal/freewill"
	"github.com/emaharmony/prizm/internal/provider"
)

// freewillQuietHoursJournal implements the host's Quiet Hours capture edge.
//
// When a scheduled or event wake commits a terminal sleep (the selector
// proposed nothing), the host offers the agent a private journaling
// opportunity: a single chat request whose system prompt is neutral about
// content — it names no topics, supplies no templates, and seeds nothing.
// The agent may write anything, or effectively nothing (a one-word decline).
// The body is appended verbatim to the agent-owned journal file and is never
// copied into durable run records, event payloads, or logs.
//
// Constraints honored here:
//   - No prescribed topics, no seeds, no examples.
//   - Journal contents appear only in the journal file (0600).
//   - A declined or failed journal never blocks or alters the wake result.
//   - Reporting surfaces carry only the choice metadata (opts-in, bytes, ok).
type freewillQuietHoursJournal struct {
	provider provider.ChatProvider
	model    string
	// agentID scopes the journal file ownership binding in logs only.
	agentID     string
	journalPath string
}

// quietHoursJournalDecline is what the agent sends when it does not want to
// journal this wake. Treated as a decline: nothing is appended.
const quietHoursJournalDecline = "(declined)"

// maybeCaptureQuietHoursJournal returns the capture function installed on
// FreewillWakeServiceConfig when Quiet Hours is enabled, or nil (off is the
// default). It satisfies the multiagent.QuietHoursJournalCapture signature.
func maybeCaptureQuietHoursJournal(enabled bool, chatProvider provider.ChatProvider, model, agentID, journalPath string) func(context.Context, string, freewill.QuietHoursChoice) {
	if !enabled || strings.TrimSpace(journalPath) == "" {
		return nil
	}
	j := freewillQuietHoursJournal{provider: chatProvider, model: model, agentID: agentID, journalPath: journalPath}
	return j.capture
}

func (j freewillQuietHoursJournal) capture(ctx context.Context, runID string, choice freewill.QuietHoursChoice) {
	// Only sleep-committed wakes reach here; the choice marker records that
	// the journaling opportunity was offered and whether anything was written.
	choice.OptedIn = true
	choice.RecordedAt = choice.RecordedAt.UTC()
	if j.provider == nil || j.model == "" {
		log.Printf("[QUIET-HOURS] run_id=%s skipped=provider_unavailable", runID)
		return
	}
	body, err := j.agentJournalBody(ctx)
	if err != nil {
		log.Printf("[QUIET-HOURS] run_id=%s write_err=true reason=provider", runID)
		choice.WriteErr = true
		return
	}
	trimmed := strings.TrimSpace(body)
	if trimmed == "" || trimmed == quietHoursJournalDecline {
		// The agent declined to write. That is a valid quiet-hour outcome;
		// nothing is appended and no entry metadata is recorded.
		log.Printf("[QUIET-HOURS] run_id=%s opted_in=true wrote=declined", runID)
		return
	}
	if len(trimmed) > 8192 {
		// Bounded output guard; the truncation is applied without inspecting content.
		trimmed = trimmed[:8192]
	}
	written, err := freewill.AppendJournalEntry(j.journalPath, trimmed, choice.RecordedAt)
	if err != nil {
		// Fail-closed: log-and-continue. The wake result is untouched.
		log.Printf("[QUIET-HOURS] run_id=%s write_err=true", runID)
		choice.WriteErr = true
		return
	}
	choice.WrittenBytes = written
	// Never log the body or any content-derived value; size only.
	log.Printf("[QUIET-HOURS] run_id=%s opted_in=true wrote=true bytes=%d", runID, written)
	_ = os.Getpid() // keep os import for composition-root parity; no-op
}

// agentJournalBody asks the agent — through its existing chat provider — what
// (if anything) it wants to write this wake. The system prompt is deliberately
// content-neutral: it states the opportunity and the privacy boundary, and
// prescribes nothing. This is the first genuine journaling opportunity: what
// gets written is the agent's alone.
func (j freewillQuietHoursJournal) agentJournalBody(ctx context.Context) (string, error) {
	if j.provider == nil {
		return "", errors.New("quiet hours: chat provider unavailable")
	}
	systemPrompt := "You have a private moment with nothing you must do. If you want, write a short private journal entry — anything you choose, or nothing. " +
		"It is appended only to your own private journal file that no one reads for you. " +
		"Reply with the entry text only, or exactly \"(declined)\" without quotes if you prefer not to write. No preamble, no signatures, no metadata."
	response, err := j.provider.ChatGenerate(ctx, provider.ChatGenerateRequest{
		Agent: "freewill-quiet-hours", Model: j.model, Temperature: 0.7, MaxTokens: 1024,
		Messages: []provider.ChatMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: "A wake just ended in sleep — no proposal was needed. Your private journaling window is open."},
		},
	})
	if err != nil {
		return "", fmt.Errorf("quiet hours: chat: %w", err)
	}
	return response.Content, nil
}

// resolvedQuietHoursJournalPath expands a relative journal path against the
// workspace root (or the owner's prizm-workspace default) and returns an
// absolute path. Empty input yields the empty string (feature off).
func resolvedQuietHoursJournalPath(workspaceRoot, configured string) string {
	trimmed := strings.TrimSpace(configured)
	if trimmed == "" {
		return ""
	}
	if filepath.IsAbs(trimmed) {
		return trimmed
	}
	return filepath.Join(workspaceRoot, trimmed)
}

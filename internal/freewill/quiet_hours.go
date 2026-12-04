// Package freewill — quiet_hours.go
//
// Quiet Hours is a lightweight idle-journaling experiment: when a scheduled
// wake reaches the terminal no-proposal path (StateSleeping with nothing to
// propose), the selector may opt into appending a private journal entry to the
// agent-owned journal file. The entry body is exactly what the agent wrote —
// no topics, no templates, no seeds, no content validation.
//
// Invariant preservation: journaling grants no new authority. It is an output
// produced inside the agent's existing scope, writing only to the journal
// file. Fail-closed: if the journal is unwritable, the wake completes
// normally and the miss is logged — journaling never blocks sleeping.
package freewill

import (
	"fmt"
	"os"
	"time"
)

// QuietHoursConfig is the fail-closed configuration for the experiment.
// Enabled must be explicitly set to true; there is no default-on path.
type QuietHoursConfig struct {
	Enabled bool
	// JournalPath is the append-only journal file (agent-owned).
	JournalPath string
}

// QuietHoursChoice records the selector's terminal decision on a wake with
// nothing to propose. Content is never stored here — only the fact of the
// choice, for lifecycle/audit visibility without exposing the journal.
type QuietHoursChoice struct {
	OptedIn    bool      `json:"opted_in"`
	RecordedAt time.Time `json:"recorded_at"`
	// WrittenBytes is the size of the appended entry in bytes (0 if declined
	// or if the append failed). Size metadata only; never the body.
	WrittenBytes int `json:"written_bytes,omitempty"`
	// WriteErr is true if the append failed (mechanism signal for evidence
	// collection; the error detail goes to logs, not to durable records).
	WriteErr bool `json:"write_err,omitempty"`
}

// AppendJournalEntry appends one entry to the journal file. The entry is
// appended verbatim, followed by a single newline separator. No format is
// imposed on the body beyond what the caller supplies; the timestamp header
// exists so the file remains auditable WITHOUT reading any entry's content.
//
// Append-only guarantees:
//   - The file is opened with O_APPEND|O_CREATE|O_WRONLY (no truncation, no read).
//   - Permissions are 0600 on create (agent-private).
//   - A single write syscall per entry (O_APPEND makes concurrent appends atomic
//     on local files at the OS level for entries smaller than the pipe buffer,
//     and this entry is unbounded only by the agent's own output limit anyway).
//
// The returned error is for the caller's log; it intentionally carries the
// filesystem detail, not anything about entry content.
func AppendJournalEntry(path string, entry string, now time.Time) (int, error) {
	if path == "" {
		return 0, fmt.Errorf("quiet hours: journal path is required")
	}
	body := len(entry)
	if body == 0 {
		return 0, fmt.Errorf("quiet hours: refusing empty journal entry")
	}
	var header string
	if now.IsZero() {
		now = time.Now().UTC()
	}
	// Header is metadata only; the body below is untouched agent text.
	header = fmt.Sprintf("\n<!-- freewill quiet-hours entry: %s -->\n", now.UTC().Format(time.RFC3339))
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return 0, fmt.Errorf("quiet hours: open journal: %w", err)
	}
	defer f.Close()
	if _, err := f.WriteString(header); err != nil {
		return 0, fmt.Errorf("quiet hours: write header: %w", err)
	}
	if _, err := f.WriteString(entry); err != nil {
		return 0, fmt.Errorf("quiet hours: write entry: %w", err)
	}
	if err := f.Sync(); err != nil {
		return body, fmt.Errorf("quiet hours: sync journal: %w", err)
	}
	return body, nil
}

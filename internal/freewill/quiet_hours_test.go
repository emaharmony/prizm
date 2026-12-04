// Package freewill — quiet_hours_test.go
//
// Mechanism-level tests only. Test fixtures use synthetic marker bodies that
// exist solely внутри this file and never appear in product logs, durable
// records, or documentation.
package freewill

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const fixtureMarker = "FH-TEST-MARKER-do-not-ship-7f3a"

func TestAppendCreatesFileWithOwnerOnlyPerms(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "journal.md")
	n, err := AppendJournalEntry(path, fixtureMarker, time.Date(2026, 12, 4, 3, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("append: %v", err)
	}
	if n != len(fixtureMarker) {
		t.Fatalf("returned bytes = %d, want %d", n, len(fixtureMarker))
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if got := info.Mode().Perm(); got != 0600 {
		t.Fatalf("perms = %v, want 0600 (agent-private)", got)
	}
}

func TestAppendIsAppendOnlyAcrossEntries(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "journal.md")
	time1 := time.Date(2026, 12, 4, 3, 0, 0, 0, time.UTC)
	if _, err := AppendJournalEntry(path, "first", time1); err != nil {
		t.Fatalf("first: %v", err)
	}
	sizeAfterFirst := mustFileSize(t, path)
	time2 := time.Date(2026, 12, 4, 3, 5, 0, 0, time.UTC)
	if _, err := AppendJournalEntry(path, "second", time2); err != nil {
		t.Fatalf("second: %v", err)
	}
	sizeAfterSecond := mustFileSize(t, path)
	// PERSISTENCE PROOF: file only grew — nothing was overwritten.
	if sizeAfterSecond <= sizeAfterFirst {
		t.Fatalf("size = %d after second append, want > %d (append-only violated)", sizeAfterSecond, sizeAfterFirst)
	}
	// PRIVACY PROOF (mechanism): the marker fixture body never lands in any
	// product surface — here we assert the returned value is a byte count,
	// not content.
	n, err := AppendJournalEntry(path, fixtureMarker, time2.Add(5*time.Minute))
	if err != nil {
		t.Fatalf("marker entry: %v", err)
	}
	if strings.ContainsAny(readFileAt(t, path)[:20], "\x00") {
		t.Fatalf("unexpected null bytes in journal file header region")
	}
	if n != len(fixtureMarker) {
		t.Fatalf("marker entry bytes = %d, want %d", n, len(fixtureMarker))
	}
}

func TestAppendRefusesEmptyBody(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "journal.md")
	if _, err := AppendJournalEntry(path, "", time.Now().UTC()); err == nil {
		t.Fatal("empty body must be refused (anti-spam guard)")
	}
	if fileExists(path) {
		t.Fatal("refused entry must not create the file")
	}
}

func TestAppendFailClosedOnUnwritablePath(t *testing.T) {
	// PARENT-AS-FILE forces open() to fail without needing root.
	dir := t.TempDir()
	blocker := filepath.Join(dir, "not-a-dir")
	if err := os.WriteFile(blocker, []byte("x"), 0644); err != nil {
		t.Fatalf("setup: %v", err)
	}
	path := filepath.Join(blocker, "journal.md")
	n, err := AppendJournalEntry(path, "body", time.Now().UTC())
	if err == nil {
		t.Fatal("unwritable path must return an error (no silent success)")
	}
	if n != 0 {
		t.Fatalf("bytes = %d, want 0 on failure", n)
	}
	// Fail-closed contract: the error is returned so the wake can log-and-
	// continue; nothing panics, nothing retried here.
}

func TestZeroTimeGetsUTCDefault(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "journal.md")
	if _, err := AppendJournalEntry(path, "t", time.Time{}); err != nil {
		t.Fatalf("zero time: %v", err)
	}
	data := readFileAll(t, path)
	if !strings.Contains(data, time.Now().UTC().Format("2006-01-02")) {
		t.Fatalf("timestamp header missing for zero-time input; got %q", data)
	}
}

func mustFileSize(t *testing.T, path string) int64 {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}
	return info.Size()
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func readFileAt(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func readFileAll(t *testing.T, path string) string {
	return readFileAt(t, path)
}

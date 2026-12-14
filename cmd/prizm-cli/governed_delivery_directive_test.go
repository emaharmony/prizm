package main

import (
	"strings"
	"testing"
)

// M2.2 (governed delivery): directive REQUIRED_READS parsing contract.
func TestParseRequiredReadsDirective(t *testing.T) {
	prompt := `Independent verification for M2C.

REQUIRED_READS: docs/contracts/content-inventory.v1.md, README.md
REQUIRED_READS: [docs/m2/m2b-golden-results.md]
Rest of the brief...`
	got := parseRequiredReadsDirective(prompt)
	want := []string{"docs/contracts/content-inventory.v1.md", "README.md", "docs/m2/m2b-golden-results.md"}
	if len(got) != len(want) {
		t.Fatalf("want %v got %v", want, got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("line %d: want %q got %q", i, want[i], got[i])
		}
	}
}

func TestParseRequiredReadsEmpty(t *testing.T) {
	if got := parseRequiredReadsDirective("no contract here"); got != nil {
		t.Fatalf("empty contract expected, got %v", got)
	}
	if got := parseRequiredReadsDirective("REQUIRED_READS: "); got != nil {
		t.Fatalf("blank list → nil, got %v", got)
	}
	if got := parseRequiredReadsDirective(strings.Repeat("x", 10)); got != nil {
		t.Fatalf("junk-safe, got %v", got)
	}
}

func TestParseDeliverablesDirective(t *testing.T) {
	prompt := "Do the work.\nDELIVERABLES: RUNS.md, docs/notes.md\nDELIVERABLES: [evidence/summary.md]\n"
	got := parseDeliverablesDirective(prompt)
	want := []string{"RUNS.md", "docs/notes.md", "evidence/summary.md"}
	if len(got) != len(want) {
		t.Fatalf("want %v got %v", want, got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("line %d: want %q got %q", i, want[i], got[i])
		}
	}
	if got := parseDeliverablesDirective("none here"); got != nil {
		t.Fatalf("empty → nil, got %v", got)
	}
}

func TestParseBaselineDirective(t *testing.T) {
	if got := parseBaselineDirective("work\nBASELINE: 9b2c8f5\nmore"); got != "9b2c8f5" {
		t.Fatalf("BASELINE pin not parsed: %q", got)
	}
	if got := parseBaselineDirective("no pin"); got != "" {
		t.Fatalf("absent → empty, got %q", got)
	}
}

func TestParseWorkTypeDirective(t *testing.T) {
	if got := parseWorkTypeDirective("brief\nWORK_TYPE: docs\nend"); got != "docs" {
		t.Fatalf("work type not parsed: %q", got)
	}
	if got := parseWorkTypeDirective("WORK_TYPE: Planning"); got != "planning" {
		t.Fatalf("case-normalized, got %q", got)
	}
	if got := parseWorkTypeDirective("none"); got != "" {
		t.Fatalf("absent → empty, got %q", got)
	}
}

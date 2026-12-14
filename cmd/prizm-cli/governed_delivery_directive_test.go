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

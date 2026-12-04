// Package reviewpkg assembles compact reviewer evidence packages (Batch 11
// §4 prototype). The reviewer keeps independent read access; the package is
// a bounded, provenance-tagged summary — never a replacement for review,
// never a suppression of negative evidence.
package reviewpkg

import (
	"fmt"
	"strings"
)

// Excerpt is a provenance-tagged source excerpt included in the package.
type Excerpt struct {
	Source string // e.g. "isbn.go:12-18 (worktree @ run_...)"
	Reason string // why this excerpt is relevant
	Text   string // bounded excerpt (already truncatable)
}

// TestReport is one validation outcome.
type TestReport struct {
	Profile string // e.g. go_test_all
	Status  string // passed | failed | unknown
	Detail  string // bounded failure detail; empty on pass
}

// Risk is an explicitly unresolved item. Never auto-omitted.
type Risk struct {
	Description string
	Severity    string // low | medium | high | unknown
}

// Input is everything the assembler needs, all durable or already collected.
type Input struct {
	TaskID         string
	Acceptance     []string  // bounded acceptance criteria
	CanonicalDiff  string    // the full canonical patch (small by policy)
	Excerpts       []Excerpt // relevant file excerpts with provenance
	Tests          []TestReport
	Risks          []Risk
	DiagnosticNote string // bounded summary of parse-layer diagnostics if any
}

// Package is the assembled reviewer evidence package.
type Package struct {
	Body string
	Size int
}

const (
	maxExcerptLen = 400
	maxDetailLen  = 250
	maxDiffLen    = 16 * 1024 // canonical patches are small; bound defensively
)

func bounded(s string, limit int, label string) string {
	if len(s) <= limit {
		return s
	}
	return fmt.Sprintf("%s… [truncated %s at %d/%d bytes]", s[:limit], label, limit, len(s))
}

// Assemble renders the evidence package deterministically. Negative evidence
// (failed/unknown tests, risks) is structurally never dropped: failed and
// unknown test reports are always included in full, and the Risks section
// is present even when empty.
func Assemble(in Input) Package {
	var b strings.Builder
	fmt.Fprintf(&b, "## Evidence package — %s\n\n", in.TaskID)

	b.WriteString("### Acceptance criteria\n")
	if len(in.Acceptance) == 0 {
		b.WriteString("- (none provided — reviewer must request task context)\n")
	}
	for i, a := range in.Acceptance {
		fmt.Fprintf(&b, "%d. %s\n", i+1, bounded(a, maxExcerptLen, "acceptance item"))
	}

	b.WriteString("\n### Canonical diff\n")
	fmt.Fprintf(&b, "```diff\n%s```\n", bounded(in.CanonicalDiff, maxDiffLen, "diff"))

	b.WriteString("\n### Relevant excerpts (with provenance)\n")
	if len(in.Excerpts) == 0 {
		b.WriteString("- (none attached)\n")
	}
	for _, e := range in.Excerpts {
		fmt.Fprintf(&b, "- %s — %s\n  ```\n  %s\n  ```\n", e.Source, e.Reason,
			bounded(strings.TrimRight(e.Text, "\n"), maxExcerptLen, "excerpt"))
	}

	b.WriteString("\n### Test results\n")
	if len(in.Tests) == 0 {
		b.WriteString("- (none recorded — status UNKNOWN)\n")
	}
	for _, t := range in.Tests {
		fmt.Fprintf(&b, "- %s: %s\n", t.Profile, t.Status)
		if t.Status != "passed" && t.Detail != "" {
			fmt.Fprintf(&b, "  detail: %s\n", bounded(t.Detail, maxDetailLen, "failure detail"))
		}
	}

	b.WriteString("\n### Unresolved risks\n")
	if len(in.Risks) == 0 {
		b.WriteString("- (none declared by developer — not an assertion of safety)\n")
	}
	for _, r := range in.Risks {
		fmt.Fprintf(&b, "- [%s] %s\n", r.Severity, bounded(r.Description, maxDetailLen, "risk"))
	}

	if strings.TrimSpace(in.DiagnosticNote) != "" {
		b.WriteString("\n### Diagnostics\n")
		fmt.Fprintf(&b, "%s\n", bounded(in.DiagnosticNote, maxDetailLen, "diagnostics"))
	}
	return Package{Body: b.String(), Size: b.Len()}
}

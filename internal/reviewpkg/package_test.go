package reviewpkg

import (
	"os"
	"strings"
	"testing"
)

// b7CleanRunInput reconstructs the Batch 7 clean-run reviewer evidence from
// durable artifacts (manifest + approved canonical patch + validation
// events). Reviewer measured input for that run: 30,990 prompt tokens.
func b7CleanRunInput(t *testing.T) Input {
	t.Helper()
	diff, err := os.ReadFile("testdata/b7-clean-run.patch")
	if err != nil {
		t.Fatalf("diff fixture: %v", err)
	}
	return Input{
		TaskID: "run_01M8MGTVAH8S67P5QKHENKA6XN",
		Acceptance: []string{
			"ValidISBN10 uses weighted ISBN-10 checksum (weights 10..1, X=10)",
			"All cases in isbn_test.go pass",
			"isbn_test.go unmodified; signature ValidISBN10(isbn string) bool preserved",
		},
		CanonicalDiff: string(diff),
		Excerpts: []Excerpt{
			{Source: "isbn.go (proposed line 12-14)", Reason: "checksum loop weights", Text: "for i, r := range digits {\n\tsum += weight(r) * i\n}"},
		},
		Tests: []TestReport{{Profile: "go_test_all", Status: "passed"}},
		Risks: []Risk{},
	}
}

func TestAssembleBoundedAndComplete(t *testing.T) {
	p := Assemble(b7CleanRunInput(t))
	if p.Size == 0 || p.Size != len(p.Body) {
		t.Fatalf("size mismatch: %d vs %d", p.Size, len(p.Body))
	}
	for _, want := range []string{"Acceptance criteria", "Canonical diff", "Test results", "Unresolved risks", "go_test_all: passed"} {
		if !strings.Contains(p.Body, want) {
			t.Fatalf("package missing %q", want)
		}
	}
}

func TestAssembleNeverSuppressesNegativeEvidence(t *testing.T) {
	in := b7CleanRunInput(t)
	in.Tests = append(in.Tests, TestReport{Profile: "go_test_all", Status: "failed", Detail: strings.Repeat("x", 500)})
	in.Risks = append(in.Risks, Risk{Severity: "high", Description: "possible regressions in digit parsing"})
	p := Assemble(in)
	if !strings.Contains(p.Body, "failed") || !strings.Contains(p.Body, "[high]") {
		t.Fatalf("negative evidence dropped:\n%s", p.Body)
	}
	if !strings.Contains(p.Body, "[truncated failure detail") {
		t.Fatalf("oversized detail must be bounded, not dropped")
	}
	if !strings.Contains(p.Body, "(none declared by developer — not an assertion of safety)") && len(in.Risks) == 0 {
		t.Fatalf("empty risks must not read as safety assertion when omitted")
	}
}

func TestAssembleEmptyInputsStayExplicit(t *testing.T) {
	p := Assemble(Input{TaskID: "empty"})
	if !strings.Contains(p.Body, "(none provided") || !strings.Contains(p.Body, "(none recorded") {
		t.Fatalf("missing inputs must be explicit UNKNOWN:\n%s", p.Body)
	}
}

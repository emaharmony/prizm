package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/emaharmony/prizm/internal/reviewpkg"
	"github.com/emaharmony/prizm/internal/workflow/multiagent"
)

// reviewerCompactEditor is the Batch 12 Run-3 wiring of the reviewpkg
// prototype: when PRIZM_REVIEWER_COMPACT=1, the reviewer's prompt receives a
// deterministic evidence package (assembled by internal/reviewpkg from the
// durable canonical diff + validation records on disk) instead of re-reading
// workspace files. Default-off; the editor never reads workspace source,
// only the run's own durable artifacts.
func reviewerCompactEditor(runDir, acceptanceSummary string) func(multiagent.RoleRunRequest, string) string {
	return func(request multiagent.RoleRunRequest, prompt string) string {
		if os.Getenv("PRIZM_REVIEWER_COMPACT") != "1" {
			return prompt
		}
		if request.Run.CurrentRole != multiagent.RoleReviewer {
			return prompt
		}
		if strings.Contains(prompt, reviewpkgMarker) {
			return prompt // idempotent across visits/retries
		}
		body, ok := assembleReviewerPackage(runDir, acceptanceSummary)
		if !ok {
			return prompt // fall back to legacy behavior; never fabricate
		}
		return prompt + "\n\n" + body
	}
}

const reviewpkgMarker = "REVIEWER EVIDENCE PACKAGE"

// assembleReviewerPackage reads ONLY durable run artifacts: every canonical
// patch under <runDir>/approved-task and every validation json under
// <runDir>/validation. Missing artifacts degrade to "not ok" (the caller
// falls back) — the reviewer is never handed an invented package.
func assembleReviewerPackage(runDir, acceptanceSummary string) (string, bool) {
	patches, err := boundedDirList(filepath.Join(runDir, "approved-task"), ".patch", 4)
	if err != nil || len(patches) == 0 {
		return "", false
	}
	var diffParts []string
	for _, p := range patches {
		data, err := os.ReadFile(p)
		if err != nil {
			return "", false
		}
		if len(data) > 48*1024 {
			data = data[:48*1024]
		}
		diffParts = append(diffParts, "-- canonical patch: "+filepath.Base(p)+" --\n"+string(data))
	}
	reports, err := boundedDirList(filepath.Join(runDir, "validation"), ".json", 12)
	if err != nil {
		return "", false
	}
	var tests []reviewpkg.TestReport
	for _, r := range reports {
		data, err := os.ReadFile(r)
		if err != nil {
			return "", false
		}
		var rec struct {
			Profile string `json:"profile"`
			Status  string `json:"status"`
		}
		if json.Unmarshal(data, &rec) != nil || rec.Profile == "" || rec.Status == "" {
			return "", false
		}
		tests = append(tests, reviewpkg.TestReport{Profile: rec.Profile, Status: rec.Status})
	}
	pkg := reviewpkg.Assemble(reviewpkg.Input{
		TaskID:        "run-qual",
		Acceptance:    []string{acceptanceSummary},
		CanonicalDiff: strings.Join(diffParts, "\n"),
		Tests:         tests,
		Risks:         []reviewpkg.Risk{{Description: "(none declared by developer — not an assertion of safety)", Severity: "unknown"}},
	})
	return reviewpkgMarker + " (authoritative; the package below contains the complete canonical patch and validation outcomes — do NOT read workspace or source files; review ONLY from this package):\n" + pkg.Body, true
}

func boundedDirList(dir, ext string, max int) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ext) {
			continue
		}
		paths = append(paths, filepath.Join(dir, e.Name()))
	}
	if len(paths) > max {
		return nil, fmt.Errorf("artifact count exceeds bound: %d", len(paths))
	}
	sort.Strings(paths)
	return paths, nil
}

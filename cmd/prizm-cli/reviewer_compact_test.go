package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/emaharmony/prizm/internal/workflow/multiagent"
)

func compactFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "approved-task"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "validation"), 0o755); err != nil {
		t.Fatal(err)
	}
	patch := "diff --git a/slug.go b/slug.go\n--- a/slug.go\n+++ b/slug.go\n@@ -1,1 +1,1 @@\n-foo\n+bar"
	if err := os.WriteFile(filepath.Join(dir, "approved-task", "apply_test.patch"), []byte(patch), 0o600); err != nil {
		t.Fatal(err)
	}
	val := `{"profile":"go_test_all","status":"passed"}`
	if err := os.WriteFile(filepath.Join(dir, "validation", "go_test_all.json"), []byte(val), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func compactRequest(role multiagent.Role) multiagent.RoleRunRequest {
	return multiagent.RoleRunRequest{Run: multiagent.RunView{CurrentRole: role, Task: multiagent.TaskReference{ID: "task-1"}}}
}

func TestReviewerCompactEditorGates(t *testing.T) {
	dir := compactFixture(t)
	editor := reviewerCompactEditor(dir, "go test ./... passes")

	// Env off (default): prompt unchanged even for the reviewer.
	t.Setenv("PRIZM_REVIEWER_COMPACT", "")
	base := "ROLE: reviewer\nTASK: x"
	if got := editor(compactRequest(multiagent.RoleReviewer), base); got != base {
		t.Fatalf("default must be off: %q", got)
	}

	t.Setenv("PRIZM_REVIEWER_COMPACT", "1")
	// Reviewer gets the package.
	pkg := editor(compactRequest(multiagent.RoleReviewer), base)
	if !strings.Contains(pkg, reviewpkgMarker) || !strings.Contains(pkg, "apply_test.patch") || !strings.Contains(pkg, "go_test_all") || !strings.Contains(pkg, "passed") {
		t.Fatalf("package not assembled: %q", pkg)
	}
	// Idempotent across visits.
	if pkg2 := editor(compactRequest(multiagent.RoleReviewer), pkg); pkg2 != pkg {
		t.Fatal("editor must be idempotent")
	}
	// Non-reviewer roles untouched.
	if got := editor(compactRequest(multiagent.RoleDeveloper), base); got != base {
		t.Fatalf("non-reviewer must be untouched: %q", got)
	}
}

func TestReviewerCompactEditorFallsBackWithoutArtifacts(t *testing.T) {
	t.Setenv("PRIZM_REVIEWER_COMPACT", "1")
	empty := t.TempDir()
	editor := reviewerCompactEditor(empty, "acceptance")
	base := "ROLE: reviewer"
	if got := editor(compactRequest(multiagent.RoleReviewer), base); got != base {
		t.Fatalf("missing durable artifacts must fall back (never fabricate): %q", got)
	}
}

func TestReviewerCompactEditorBoundsArtifactCounts(t *testing.T) {
	t.Setenv("PRIZM_REVIEWER_COMPACT", "1")
	dir := compactFixture(t)
	for i := 0; i < 6; i++ {
		name := filepath.Join(dir, "approved-task", fmt.Sprintf("apply_%d.patch", i))
		if err := os.WriteFile(name, []byte("diff --git a/x b/x\n--- a/x\n+++ b/x\n@@ -1 +1 @@\n-a\n+b"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	editor := reviewerCompactEditor(dir, "acceptance")
	base := "ROLE: reviewer"
	if got := editor(compactRequest(multiagent.RoleReviewer), base); got != base {
		t.Fatal("artifact-count bound must force fallback, not a bloated package")
	}
}

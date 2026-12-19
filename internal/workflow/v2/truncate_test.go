package v2

import (
	"strings"
	"testing"
)

// Regression for the 2026-12-16 serve crash (run gl-1797427102):
// FormatPlanForApproval truncates task descriptions with max=120, and
// truncate's head+tail form computed s[:max-200] = s[:-80] → panic
// "slice bounds out of range [:-80]" took down the whole serve process
// mid-PLAN, right before the plan approval card rendered.
func TestTruncateSmallMaxDoesNotPanic(t *testing.T) {
	long := strings.Repeat("x", 500)
	got := truncate(long, 120)
	if len(got) != 120 {
		t.Fatalf("truncate(len=500, max=120) = %d chars, want 120", len(got))
	}
	if got != long[:120] {
		t.Fatalf("truncate(max=120) should be a plain head slice")
	}
}

func TestTruncateLargeMaxKeepsHeadTailForm(t *testing.T) {
	long := strings.Repeat("a", 42) + strings.Repeat("b", 400) + strings.Repeat("c", 42)
	got := truncate(long, 300)
	if len(got) <= 300 {
		t.Fatalf("head+tail form with marker should exceed max, got %d", len(got))
	}
	if !strings.Contains(got, "... [truncated ") {
		t.Fatalf("expected truncation marker in output")
	}
	if !strings.HasPrefix(got, strings.Repeat("a", 42)) || !strings.HasSuffix(got, strings.Repeat("c", 42)) {
		t.Fatalf("expected both head and tail preserved")
	}
}

func TestTruncatePassthrough(t *testing.T) {
	if got := truncate("short", 120); got != "short" {
		t.Fatalf("short passthrough broken: %q", got)
	}
}

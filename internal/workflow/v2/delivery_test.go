package v2

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// M3 (governed delivery) tests: delivery promises reconciled against the
// remote via engine-owned git plumbing (mocked here; real exec in prod).

func withGitxMock(t *testing.T, fn func(ctx context.Context, dir string, args ...string) (string, error)) {
	t.Helper()
	prev := gitxRunImpl
	gitxRunImpl = fn
	t.Cleanup(func() { gitxRunImpl = prev })
}

func TestDeliveryInSyncPasses(t *testing.T) {
	withGitxMock(t, func(_ context.Context, _ string, args ...string) (string, error) {
		if args[0] == "ls-remote" {
			return "abc123def456\trefs/heads/feat/run\n", nil
		}
		if args[0] == "rev-parse" {
			return "abc123def456\n", nil
		}
		return "", nil
	})
	s := m1State()
	rs := s.ReconcileDelivery(context.Background(), "/repo", "feat/run", true)
	if !rs.Queried || !rs.InSync {
		t.Fatalf("in-sync delivery must reconcile clean: %+v", rs)
	}
	if gaps := s.DeliveryGaps(true); len(gaps) != 0 {
		t.Fatalf("no gaps expected: %v", gaps)
	}
}

func TestDeliveryBranchAbsentFromRemote(t *testing.T) {
	withGitxMock(t, func(_ context.Context, _ string, args ...string) (string, error) {
		if args[0] == "ls-remote" {
			return "", nil // branch never pushed
		}
		if args[0] == "rev-parse" {
			return "abc123def456\n", nil
		}
		return "", nil
	})
	s := m1State()
	rs := s.ReconcileDelivery(context.Background(), "/repo", "feat/run", true)
	if rs.InSync {
		t.Fatalf("absent branch must not count as synced: %+v", rs)
	}
	gaps := s.DeliveryGaps(true)
	if len(gaps) != 1 || !strings.Contains(gaps[0], "absent from remote") {
		t.Fatalf("gap must name the absent branch: %v", gaps)
	}
}

func TestDeliveryPushStale(t *testing.T) {
	withGitxMock(t, func(_ context.Context, _ string, args ...string) (string, error) {
		if args[0] == "ls-remote" {
			return "old1234567890\trefs/heads/feat/run\n", nil
		}
		if args[0] == "rev-parse" {
			return "new1234567890\n", nil
		}
		return "", nil
	})
	s := m1State()
	_ = s.ReconcileDelivery(context.Background(), "/repo", "feat/run", true)
	gaps := s.DeliveryGaps(true)
	if len(gaps) != 1 || !strings.Contains(gaps[0], "differs from local HEAD") {
		t.Fatalf("stale push must be named: %v", gaps)
	}
	if gaps != nil && !strings.Contains(gaps[0], "old123") {
		t.Fatalf("stale gap should carry the remote SHA: %v", gaps)
	}
}

func TestDeliveryNoRepoIsHonestAbsence(t *testing.T) {
	s := m1State()
	rs := s.ReconcileDelivery(context.Background(), "", "feat/run", true)
	if rs.Queried || rs.CheckFailed == "" {
		t.Fatalf("no-repo must be honestly unqueried: %+v", rs)
	}
	// No repo → no push promise enforceable → no fabricated gaps.
	if gaps := s.DeliveryGaps(false); len(gaps) != 0 {
		t.Fatalf("no push promise → no gaps: %v", gaps)
	}
}

func TestReportRendersDeliveryStatus(t *testing.T) {
	s := m1State()
	s.Delivery = &RemoteState{RepoPath: "/repo", Branch: "feat/run", RemoteHead: "abc123def456", LocalHead: "abc123def456", InSync: true, Queried: true}
	out := FormatFinalReport(s)
	if !strings.Contains(out, "Delivery:") || !strings.Contains(out, "in sync") {
		t.Fatalf("report must show delivery truth:\n%s", out)
	}
	s.Delivery.CheckFailed = "branch absent from remote origin (promised push not delivered)"
	out = FormatFinalReport(s)
	if !strings.Contains(out, "absent from remote") {
		t.Fatalf("report must show delivery failure:\n%s", out)
	}
}

func TestDeliverablesContractVerified(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "RUNS.md"), []byte("evidence"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := m1State()
	s.SetDeliveryExpectations([]string{"RUNS.md", "MISSING.md", "RUNS.md"})
	if len(s.DeliveryExpectationPaths()) != 2 {
		t.Fatalf("dedup expected, got %v", s.DeliveryExpectationPaths())
	}
	_ = s.VerifyDeliveryExpectations(dir)
	unmet := s.UnmetDeliveryExpectations()
	if len(unmet) != 1 || !strings.Contains(unmet[0], "MISSING.md") {
		t.Fatalf("missing deliverable must be named: %v", unmet)
	}
	// Met expectations carry no note in the unmet list.
	if d := s.DeliveryExpectations; len(d) != 2 || !d[0].Met || d[1].Met {
		t.Fatalf("expectation met/unmet flags wrong: %+v", d)
	}
}

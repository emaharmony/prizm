package v2

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// M4 (governed delivery) tests: baseline freshness is resolved mechanically
// against origin, with honest failure naming — never faked fresh.

var errOriginUnresolvable = errors.New("not a valid object")

func TestBaselineFreshWhenOriginUnmoved(t *testing.T) {
	withGitxMock(t, func(_ context.Context, _ string, args ...string) (string, error) {
		if len(args) == 0 {
			return "", nil
		}
		switch args[0] {
		case "rev-parse":
			if args[1] == "HEAD" {
				return "localhead123456\n", nil
			}
			return "originhead12345\n", nil
		case "merge-base":
			return "originhead12345\n", nil
		}
		return "", nil
	})
	s := m1State()
	bc := s.ReconcileBaseline(context.Background(), "/repo", "")
	if !bc.Checked || !bc.Fresh {
		t.Fatalf("unmoved origin must be fresh: %+v", bc)
	}
	if warns := s.BaselineWarnings(); len(warns) != 0 {
		t.Fatalf("fresh baseline has no warnings: %v", warns)
	}
}

func TestBaselineStaleNamed(t *testing.T) {
	withGitxMock(t, func(_ context.Context, _ string, args ...string) (string, error) {
		if len(args) == 0 {
			return "", nil
		}
		switch args[0] {
		case "rev-parse":
			if args[1] == "HEAD" {
				return "localhead123456\n", nil
			}
			return "originhead12345\n", nil
		case "merge-base":
			return "olderbase123456\n", nil
		case "rev-list":
			return "7\n", nil
		}
		return "", nil
	})
	s := m1State()
	bc := s.ReconcileBaseline(context.Background(), "/repo", "")
	if bc.Fresh || bc.StaleCommits != 7 {
		t.Fatalf("stale baseline must count commits: %+v", bc)
	}
	warns := s.BaselineWarnings()
	if len(warns) != 1 || !strings.Contains(warns[0], "7 commit") {
		t.Fatalf("card warning must name staleness: %v", warns)
	}
}

func TestBaselineFetchFailureHonest(t *testing.T) {
	withGitxMock(t, func(_ context.Context, _ string, args ...string) (string, error) {
		if len(args) > 0 && args[0] == "fetch" {
			return "", context.DeadlineExceeded
		}
		if len(args) > 0 && args[0] == "rev-parse" && args[1] != "HEAD" {
			return "", errOriginUnresolvable
		}
		return "", nil
	})
	s := m1State()
	bc := s.ReconcileBaseline(context.Background(), "/repo", "")
	if bc.Fresh || bc.Checked {
		t.Fatalf("unfetchable origin must not be faked fresh: %+v", bc)
	}
	if warns := s.BaselineWarnings(); len(warns) != 1 || !strings.Contains(warns[0], "baseline check failed") {
		t.Fatalf("warning must name the failure: %v", warns)
	}
}

func TestBaselineShaPinResolved(t *testing.T) {
	withGitxMock(t, func(_ context.Context, _ string, args ...string) (string, error) {
		if len(args) == 0 {
			return "", nil
		}
		switch args[0] {
		case "cat-file":
			return "blob\n", nil
		case "rev-parse":
			if args[1] == "HEAD" {
				return "localhead123456\n", nil
			}
			return "originhead12345\n", nil
		case "merge-base":
			return "originhead12345\n", nil
		}
		return "", nil
	})
	s := m1State()
	bc := s.ReconcileBaseline(context.Background(), "/repo", "abc123def456")
	if bc.PinnedSHA != "abc123def456" || !bc.Fresh {
		t.Fatalf("sha pin must resolve and compare: %+v", bc)
	}
}

func TestBaselineNoRepoHonest(t *testing.T) {
	s := m1State()
	bc := s.ReconcileBaseline(context.Background(), "", "")
	if bc.Checked || bc.Fresh || bc.CheckFailed == "" {
		t.Fatalf("no repo → honestly unchecked: %+v", bc)
	}
}

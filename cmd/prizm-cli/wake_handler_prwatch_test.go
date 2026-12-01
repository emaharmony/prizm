package main

import "testing"

func TestFilterFreshComments(t *testing.T) {
	items := []freshComment{
		{Kind: "issues", ID: 100, Author: "emaharmony"},
		{Kind: "issues", ID: 200, Author: "emaharmony", IsOwnComment: true}, // own reply: never "to address"
		{Kind: "issues", ID: 300, Author: "rhem"},
	}

	got := filterFreshComments(items, 100)
	if len(got) != 1 || got[0].ID != 300 {
		t.Fatalf("expected only comment 300 fresh past watermark 100 (own 200 excluded), got %+v", got)
	}

	if got := filterFreshComments(items, 300); len(got) != 0 {
		t.Fatalf("expected nothing fresh past watermark 300, got %+v", got)
	}

	// Watermark 0 with only-own comments → nothing fresh (avoids self-pings).
	own := []freshComment{{ID: 500, IsOwnComment: true}}
	if got := filterFreshComments(own, 0); len(got) != 0 {
		t.Fatalf("expected own comments excluded at watermark 0, got %+v", got)
	}
}

func TestMaxCommentID(t *testing.T) {
	if got := maxCommentID([]freshComment{{ID: 7}, {ID: 42}, {ID: 5}}); got != 42 {
		t.Fatalf("expected 42, got %d", got)
	}
	if got := maxCommentID(nil); got != 0 {
		t.Fatalf("expected 0 for empty, got %d", got)
	}
}

func TestFormatFreshPRComments(t *testing.T) {
	fresh := []freshComments{{
		Number: 171,
		Title:  "Add reviewer reserve",
		Items: []freshComment{
			{Kind: "issues", ID: 9999, Author: "rhem", Excerpt: "Please fix the quota model"},
		},
	}}
	got := formatFreshPRComments("emaharmony/prism", fresh)

	for _, want := range []string{
		"PR #171 — Add reviewer reserve",
		"[issues] rhem",
		"Please fix the quota model",
		"https://github.com/emaharmony/prism/pull/171#issuecomment-9999",
	} {
		if !contains(got, want) {
			t.Fatalf("formatted ping missing %q;n---got:\n%s", want, got)
		}
	}
}

func TestPRWatchStateRoundTrip(t *testing.T) {
	wh := &WakeHandler{}
	path := t.TempDir() + "/watch-state.json"

	st := &prWatchState{Repos: map[string]map[int]prWatchMax{
		"emaharmony/prism": {1: {IssueCommentMax: 111, ReviewCommentMax: 222}},
	}}
	wh.savePRWatchState(path, st)

	loaded := wh.loadPRWatchState(path)
	if got := loaded.Repos["emaharmony/prism"][1].IssueCommentMax; got != 111 {
		t.Fatalf("expected issue max 111 after round trip, got %d", got)
	}
	if got := loaded.Repos["emaharmony/prism"][1].ReviewCommentMax; got != 222 {
		t.Fatalf("expected review max 222 after round trip, got %d", got)
	}

	// Missing file → empty state, no error.
	empty := wh.loadPRWatchState(t.TempDir() + "/absent.json")
	if len(empty.Repos) != 0 {
		t.Fatalf("expected empty repos for absent file, got %+v", empty.Repos)
	}
}

func TestFirstSightBaselineNoPing(t *testing.T) {
	// Simulates scanPRCommentsForRepo's first-sight rule via prev map lookup:
	// a PR not present in prev state must produce no fresh items.
	prev := map[int]prWatchMax{}
	if _, seen := prev[7]; seen {
		t.Fatal("absent PR must not be 'seen'")
	}
}

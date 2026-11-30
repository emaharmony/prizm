package gitx

import (
	"errors"
	"fmt"
	"strings"
)

// PatchDiagnostic is a deterministic, bounded explanation of why a unified
// diff failed validation. It carries only structural facts derived from the
// patch text itself (marker presence, hunk counts) — never file contents or
// provider output — so it can be safely fed back into a model retry loop.
type PatchDiagnostic struct {
	// Rule identifies the failed check, e.g. "hunk_count_mismatch".
	Rule string `json:"rule"`
	// Detail is one bounded sentence with the concrete numbers involved.
	Detail string `json:"detail"`
	// HasDiffHeader/HasOldHeader/HasNewHeader/HasHunkHeader record which
	// standard unified-diff markers were present in the submission.
	HasDiffHeader bool `json:"has_diff_header"`
	HasOldHeader  bool `json:"has_old_header"`
	HasNewHeader  bool `json:"has_new_header"`
	HasHunkHeader bool `json:"has_hunk_header"`
}

func (d PatchDiagnostic) Error() string { return d.Rule + ": " + d.Detail }

// hunkState tracks declared vs observed body counts for one hunk.
type hunkState struct {
	old         int
	neu         int
	declaredOld int
	declaredNew int
}

// diagRule constants are the stable allowlisted diagnostic IDs.
const (
	diagEmpty            = "empty_patch"
	diagNoMarkers        = "no_diff_markers"
	diagCountMismatch    = "hunk_count_mismatch"
	diagBeyondDeclared   = "hunk_lines_beyond_declared"
	diagExceedsDeclared  = "hunk_lines_exceed_declared"
	diagMalformedBody    = "malformed_hunk_body"
	diagMalformedHeader  = "malformed_hunk_header"
	diagUnconsumed       = "unconsumed_lines_after_hunk"
	diagTooLarge         = "patch_too_large"
	diagNonRetryableSent = "internal_parse_error"
)

// maxPatchDiagBytes bounds the non-marker detail text.
const maxPatchDiagBytes = 220

// DiagnosePatch returns a bounded deterministic diagnostic for a patch that
// PatchSourceRanges rejects, or nil when the patch parses cleanly. It re-runs
// the same classification PatchSourceRanges performs so the feedback loop and
// the validator can never disagree about what went wrong.
func DiagnosePatch(patch string) *PatchDiagnostic {
	if strings.TrimSpace(patch) == "" {
		return &PatchDiagnostic{Rule: diagEmpty, Detail: "patch is empty or whitespace"}
	}
	if len(patch) > MaxPatchBytes {
		return &PatchDiagnostic{Rule: diagTooLarge, Detail: fmt.Sprintf("patch size %d exceeds maximum %d bytes", len(patch), MaxPatchBytes)}
	}
	if _, err := PatchSourceRanges(patch); err == nil {
		return nil
	}
	lines := strings.Split(patch, "\n")
	inHunk := false
	afterHunk := false
	var hunks []hunkState
	var malformedHeaders []string
	for _, raw := range lines {
		line := strings.TrimSuffix(raw, "\r")
		if inHunk {
			cur := &hunks[len(hunks)-1]
			if line == "" && raw == "" && lineDone(lines, raw) {
				continue
			}
			if strings.HasPrefix(line, "diff --git ") || strings.HasPrefix(line, "@@ ") {
				if cur.old != cur.declaredOld || cur.neu != cur.declaredNew {
					return &PatchDiagnostic{Rule: diagCountMismatch,
						Detail:        fmt.Sprintf("hunk declared -%d,+%d but carried %d old-side and %d new-side body lines", cur.declaredOld, cur.declaredNew, cur.old, cur.neu),
						HasDiffHeader: hasMarker(lines, "diff --git "), HasOldHeader: hasMarker(lines, "--- "), HasNewHeader: hasMarker(lines, "+++ "), HasHunkHeader: true,
					}
				}
				inHunk = strings.HasPrefix(line, "@@ ")
				if inHunk {
					if st, ok := parseDiagHunkHeader(line); ok {
						hunks = append(hunks, st)
					} else {
						malformedHeaders = append(malformedHeaders, truncForDiag(line))
					}
				}
				continue
			}
			if line == "\\ No newline at end of file" {
				continue
			}
			if line == "" && isLastLine(lines, raw) {
				continue
			}
			if len(line) > 0 && (line[0] == ' ' || line[0] == '+' || line[0] == '-') {
				if cur.old == cur.declaredOld && cur.neu == cur.declaredNew {
					return &PatchDiagnostic{Rule: diagBeyondDeclared,
						Detail:        fmt.Sprintf("hunk declared -%d,+%d but body continues past both counts", cur.declaredOld, cur.declaredNew),
						HasDiffHeader: hasMarker(lines, "diff --git "), HasOldHeader: hasMarker(lines, "--- "), HasNewHeader: hasMarker(lines, "+++ "), HasHunkHeader: true,
					}
				}
				if line[0] == ' ' || line[0] == '-' {
					cur.old++
				}
				if line[0] == ' ' || line[0] == '+' {
					cur.neu++
				}
				continue
			}
			return &PatchDiagnostic{Rule: diagMalformedBody,
				Detail:        "hunk body line does not start with ' ', '+', '-' (line: " + truncForDiag(line) + ")",
				HasDiffHeader: hasMarker(lines, "diff --git "), HasOldHeader: hasMarker(lines, "--- "), HasNewHeader: hasMarker(lines, "+++ "), HasHunkHeader: true,
			}
		}
		if afterHunk {
			if line == "" && isLastLine(lines, raw) {
				continue
			}
			if !strings.HasPrefix(line, "diff --git ") && !strings.HasPrefix(line, "@@ ") {
				return &PatchDiagnostic{Rule: diagUnconsumed,
					Detail:        "content after a completed hunk is not a new hunk or file header (line: " + truncForDiag(line) + ")",
					HasDiffHeader: hasMarker(lines, "diff --git "), HasOldHeader: hasMarker(lines, "--- "), HasNewHeader: hasMarker(lines, "+++ "), HasHunkHeader: true,
				}
			}
			afterHunk = false
		}
		switch {
		case strings.HasPrefix(line, "--- "):
			// header accepted; path parsing already happened in PatchSourceRanges
		case strings.HasPrefix(line, "@@ "):
			if st, ok := parseDiagHunkHeader(line); ok {
				hunks = append(hunks, st)
				inHunk = true
			} else {
				return &PatchDiagnostic{Rule: diagMalformedHeader,
					Detail:        "hunk header does not match '@@ -start[,count] +start[,count] @@' (line: " + truncForDiag(line) + ")",
					HasDiffHeader: hasMarker(lines, "diff --git "), HasOldHeader: hasMarker(lines, "--- "), HasNewHeader: hasMarker(lines, "+++ "), HasHunkHeader: true,
				}
			}
		}
		if strings.HasPrefix(line, "diff --git ") {
			// file header marker; no state
		}
	}
	// finalize: check trailing hunk counts
	if inHunk && len(hunks) > 0 {
		cur := &hunks[len(hunks)-1]
		if cur.old != cur.declaredOld || cur.neu != cur.declaredNew {
			return &PatchDiagnostic{Rule: diagCountMismatch,
				Detail:        fmt.Sprintf("hunk declared -%d,+%d but carried %d old-side and %d new-side body lines", cur.declaredOld, cur.declaredNew, cur.old, cur.neu),
				HasDiffHeader: hasMarker(lines, "diff --git "), HasOldHeader: hasMarker(lines, "--- "), HasNewHeader: hasMarker(lines, "+++ "), HasHunkHeader: true,
			}
		}
	}
	// Empty old/new counts: a hunk header like @@ -1,0 +0,0 @@ is structurally
	// valid to the parser, so reaching here with no diagnosis means the actual
	// PatchSourceRanges error came from a path or header edge we do not model.
	return &PatchDiagnostic{Rule: diagNonRetryableSent, Detail: PatchSourceRangesMust(patch)}
}

func isLastLine(lines []string, raw string) bool {
	if len(lines) == 0 {
		return false
	}
	return strings.TrimSuffix(lines[len(lines)-1], "\r") == strings.TrimSuffix(raw, "\r") && raw != ""
}

func lineDone(lines []string, raw string) bool { return isLastLine(lines, raw) }

func hasMarker(lines []string, prefix string) bool {
	for _, l := range lines {
		if strings.HasPrefix(strings.TrimSuffix(l, "\r"), prefix) {
			return true
		}
	}
	return false
}

func truncForDiag(line string) string {
	const prefixBytes = 40
	if len([]byte(line)) <= prefixBytes {
		return "'" + strings.ReplaceAll(line, "'", "") + "'"
	}
	return "'" + strings.ReplaceAll(string([]byte(line)[:prefixBytes]), "'", "") + "…'"
}

// parseDiagHunkHeader mirrors PatchSourceRanges' header rules.
func parseDiagHunkHeader(line string) (hunkState, bool) {
	var st hunkState
	var ok bool
	st.declaredOld, st.declaredNew, ok = parseDiagCounts(line)
	return st, ok
}

// parseDiagCounts extracts declared old/new counts from a hunk header.
func parseDiagCounts(line string) (int, int, bool) {
	var oldPart, newPart string
	var consumed string
	if !strings.HasPrefix(line, "@@ ") {
		return 0, 0, false
	}
	consumed = strings.TrimPrefix(line, "@@ ")
	neg, rest, found := cutToken(consumed)
	if !found {
		return 0, 0, false
	}
	oldPart = neg
	pos, _, found := cutToken(rest)
	if !found {
		return 0, 0, false
	}
	newPart = pos
	if !strings.HasPrefix(newPart, "+") {
		return 0, 0, false
	}
	oldCount, ok1 := parseDiagCount(oldPart)
	newCount, ok2 := parseDiagCount(newPart)
	if !ok1 || !ok2 {
		return 0, 0, false
	}
	return oldCount, newCount, true
}

// cutToken splits off the first whitespace-delimited token.
func cutToken(s string) (string, string, bool) {
	i := 0
	for i < len(s) && s[i] != ' ' && s[i] != '\t' {
		i++
	}
	if i == 0 {
		return "", s, false
	}
	return s[:i], s[min(i+1, len(s)):], true
}

func parseDiagCount(part string) (int, bool) {
	if part == "" {
		return 0, false
	}
	neg := strings.HasPrefix(part, "-")
	pos := strings.HasPrefix(part, "+")
	body := part
	if neg || pos {
		body = part[1:]
	}
	if body == "" {
		return 1, true
	}
	n := 0
	for _, r := range body {
		if r < '0' || r > '9' {
			return 0, false
		}
		n = n*10 + int(r-'0')
		if n > 1_000_000 {
			return 0, false
		}
	}
	_ = neg
	_ = pos
	return n, true
}

// PatchSourceRangesMust re-derives the authoritative parse error for a patch
// already known to fail; used only to keep diagnostic vs validator agreement.
func PatchSourceRangesMust(patch string) string {
	_, err := PatchSourceRanges(patch)
	if err == nil {
		return ""
	}
	return err.Error()
}

var errDiagUnused = errors.New("diag: unused sentinel")

package v2

import (
	"fmt"
	"strings"
	"time"
)

// --- Assumption resolution (V60) ---

// ResolutionMarkerPrefix is the inline declaration the LLM uses to mark an
// assumption resolved with evidence:
//
//	ASSUMPTION_RESOLVED: ASM-001 | evidence: what I verified and where
//
// Also accepted: ASSUMPTION_RESOLVER_CONTRADICTED: ASM-002 | evidence: ...
// for assumptions the work disproved (status → contradicted).
const (
	ResolutionMarkerPrefix        = "ASSUMPTION_RESOLVED:"
	ResolutionContradictedPrefix  = "ASSUMPTION_RESOLVER_CONTRADICTED:"
	resolutionEvidenceSep         = "|"
	resolutionEvidenceKey         = "evidence:"
	ResolutionUnknownID           = ""
)

// parseAssumptionResolutions scans LLM text for ASSUMPTION_RESOLVED markers and
// applies them to state. Returns the list of assumption IDs that changed.
//
// Accepted line forms:
//
//	ASSUMPTION_RESOLVED: ASM-003 | evidence: repo file X line Y says Z
//	ASSUMPTION_RESOLVED: ASM-003
//	ASSUMPTION_RESOLVER_CONTRADICTED: ASM-004 | evidence: docs contradict this
//
// Matching is tolerant: the ID may be "ASM-003" or "003" or "3"; unknown IDs
// are reported back so the caller can surface guidance to the LLM.
func parseAssumptionResolutions(text string, state *WorkflowState) []string {
	lines := strings.Split(text, "\n")
	resolved := make([]string, 0)
	for _, line := range lines {
		line = strings.TrimSpace(line)
		status := ""
		prefix := ""
		switch {
		case strings.HasPrefix(line, ResolutionMarkerPrefix):
			status, prefix = "addressed", ResolutionMarkerPrefix
		case strings.HasPrefix(line, ResolutionContradictedPrefix):
			status, prefix = "contradicted", ResolutionContradictedPrefix
		default:
			continue
		}

		body := strings.TrimPrefix(line, prefix)
		parts := strings.SplitN(body, resolutionEvidenceSep, 2)
		idPart := strings.TrimSpace(parts[0])
		evidence := ""
		if len(parts) == 2 {
			evidence = strings.TrimSpace(parts[1])
			// Doc form is "| evidence: {text}" — strip the key if the model
			// followed it literally so Resolution stays clean prose.
			evidence = strings.TrimSpace(strings.TrimPrefix(evidence, resolutionEvidenceKey))
		}

		id := normalizeAssumptionID(idPart)
		if id == ResolutionUnknownID {
			continue
		}
		if changed := state.ResolveAssumption(id, status, evidence); changed {
			resolved = append(resolved, id)
		}
	}
	return resolved
}

// normalizeAssumptionID maps flexible ID spellings onto the canonical
// "ASM-%03d" form. Returns "" when nothing plausible remains.
func normalizeAssumptionID(raw string) string {
	raw = strings.TrimSpace(strings.TrimPrefix(raw, "ASM-"))
	if raw == "" {
		return ResolutionUnknownID
	}
	n := 0
	for _, c := range raw {
		if c < '0' || c > '9' {
			return ResolutionUnknownID
		}
		n = n*10 + int(c-'0')
		if n > 9999 {
			return ResolutionUnknownID
		}
	}
	if n <= 0 {
		return ResolutionUnknownID
	}
	return fmt.Sprintf("ASM-%03d", n)
}

// ResolveAssumption applies a status + evidence to one assumption by ID.
// Returns false when the ID is unknown. Contradicted evidence is always kept
// (it is new information); an "addressed" attempt that carries no evidence is
// accepted but recorded with a generic note so QA can flag it.
func (s *WorkflowState) ResolveAssumption(id, status, evidence string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, a := range s.Assumptions {
		if a.ID != id {
			continue
		}
		if evidence == "" && status == "addressed" {
			evidence = "(no evidence string provided; marked addressed by LLM)"
		}
		s.Assumptions[i].Status = status
		s.Assumptions[i].Resolution = evidence
		s.Assumptions[i].UpdatedAt = time.Now().UTC().Format(time.RFC3339)
		return true
	}
	return false
}

// OpenAssumptionIDs lists IDs of assumptions not yet addressed/contradicted.
func (s *WorkflowState) OpenAssumptionIDs() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	open := make([]string, 0, len(s.Assumptions))
	for _, a := range s.Assumptions {
		if a.Status != "addressed" && a.Status != "contradicted" {
			open = append(open, a.ID)
		}
	}
	return open
}

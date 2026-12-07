package v2

import (
	"fmt"
	"strings"
)

// V62 gate authorization: approval/review events are only honored when the
// claimed identity matches a configured approver/required-reviewer (with alias
// equivalence). Fail-closed where configured, fail-open-where-unconfigured to
// respect legacy workflows (a warning is logged once per engine).
//
// Alias model: a gate lists canonical identities (e.g. "ema"); the workflow's
// global approver_aliases maps a canonical identity to equivalences
// (Discord IDs, usernames). Any listed alias or the canonical identity itself
// authorizes; everything else is rejected and logged.

// normalizeIdentity canonicalizes an identity string: trim, lower, strip a
// leading "@". Discord IDs and usernames pass through unchanged.
func normalizeIdentityRaw(id string) string {
	id = strings.TrimSpace(strings.ToLower(id))
	id = strings.TrimPrefix(id, "@")
	return id
}

// identityAllowed reports whether claimant matches any accepted identity
// (canonical or alias). Empty accepted lists mean "not configured" → allowed
// with legacy semantics (the gate itself decides when it has enough approvers).
func identityAllowed(claimant string, accepted []string, aliases map[string][]string) bool {
	if len(accepted) == 0 {
		return true // not configured — legacy open behavior
	}
	c := normalizeIdentityRaw(claimant)
	if c == "" {
		return false
	}
	for _, a := range accepted {
		an := normalizeIdentityRaw(a)
		if an != "" && an == c {
			return true
		}
		// alias direction 1: canonical → [aliases]
		for _, alias := range aliases[an] {
			if normalizeIdentityRaw(alias) == c {
				return true
			}
		}
	}
	// alias direction 2: alias → canonical entries like "rhem: ema"
	for alias, canonical := range aliases {
		if normalizeIdentityRaw(alias) == c {
			for _, target := range canonical {
				tn := normalizeIdentityRaw(target)
				for _, a := range accepted {
					if normalizeIdentityRaw(a) == tn {
						return true
					}
				}
			}
		}
	}
	return false
}

// gateApprovers returns the configured approvers for a FEEDBACK_PRE-style gate.
func (e *Engine) gateApprovers(phaseName string) []string {
	if cfg := e.config.GetPhase(phaseName); cfg != nil {
		return cfg.Gate.Approvers
	}
	return nil
}

// gateReviewers returns the configured required reviewers for a
// FEEDBACK_POST-style gate.
func (e *Engine) gateReviewers(phaseName string) []string {
	if cfg := e.config.GetPhase(phaseName); cfg != nil {
		return cfg.Gate.RequiredReviewers
	}
	return nil
}

// gateAcceptsEvent reports whether this event type belongs to this phase's gate:
// approvals belong to approval (FEEDBACK_PRE-type) gates, reviews to
// review_pass (FEEDBACK_POST-type) gates. Rejecting cross-type events prevents
// a review claim from polluting an approval phase (and vice versa).
// gateEventMismatch, when non-empty, means evtType cannot release phaseName's
// gate (e.g. a review claim at an approval gate). Callers log AND emit
// gate.unauthorized so the dashboard can show rejected attempts.
func (e *Engine) gateEventMismatch(evtType, phaseName string) string {
	cfg := e.config.GetPhase(phaseName)
	if cfg == nil {
		return "" // unknown phase config: legacy open
	}
	switch evtType {
	case "approval":
		if cfg.Type == "feedback_pre" || cfg.Gate.Type == "approval" {
			return ""
		}
		return "approval not accepted at this gate"
	case "review":
		if cfg.Type == "feedback_post" || cfg.Gate.Type == "review_pass" || cfg.Type == "feedback" {
			return ""
		}
		return "review not accepted at this gate"
	}
	return ""
}

// identityAliases returns the workflow-wide alias table.
func (e *Engine) identityAliases() map[string][]string {
	if e.config == nil {
		return nil
	}
	return e.config.Global.ApproverAliases
}

// canonicalIdentity maps an accepted alias to its canonical identity so
// status records use one stable key. Falls back to the normalized input when
// the claimant is not an alias of any accepted identity.
func canonicalIdentity(claimant string, accepted []string, aliases map[string][]string) string {
	c := normalizeIdentityRaw(claimant)
	for _, a := range accepted {
		an := normalizeIdentityRaw(a)
		if an == "" {
			continue
		}
		if an == c {
			return an
		}
		for _, alias := range aliases[an] {
			if normalizeIdentityRaw(alias) == c {
				return an
			}
		}
	}
	return c
}

// e-level wrappers used by handleExternalEvent (keep call sites terse).
func (e *Engine) normalizeIdentity(id string) (string, error) { return normalizeIdentityRaw(id), nil }

func (e *Engine) identityAllowed(claimant string, accepted []string) bool {
	return identityAllowed(claimant, accepted, e.identityAliases())
}

var _ = fmt.Sprintf // fmt reserved for future identity diagnostics

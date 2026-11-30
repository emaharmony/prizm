package subagent

// TurnUsage records one provider turn's bounded usage facts (Batch 11
// telemetry gate). No prompt/response content ever enters this struct —
// only counts, durations, effort names and safe refs.
type TurnUsage struct {
	Role             string
	AttemptID        string
	Turn             int
	Stage            string // "explore", "prerequisite", "final"
	Model            string
	RequestedEffort  string
	PromptTokens     int
	CompletionTokens int
	UsageKnown       bool // false = explicit unknown (charged at floors upstream), never silently zero
	LatencyMS        int64
	ToolTurn         bool
	RetryReason      string
}

// TurnUsageSink receives per-turn usage. Nil sink = no telemetry.
type TurnUsageSink func(TurnUsage)

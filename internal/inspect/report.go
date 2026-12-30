// Package inspect analyzes Makefile declarations without invoking Make.
package inspect

// Report is the versioned static inspection result shared by both renderers.
// Keep parser, graph and safety engine implementation details out of the schema.
type Report struct {
	SchemaVersion int          `json:"schema_version"`
	Makefile      string       `json:"makefile"`
	Target        string       `json:"target"`
	Targets       []Target     `json:"targets"`
	Diagnostics   []Diagnostic `json:"diagnostics"`
	Summary       Summary      `json:"summary"`
}

// Target describes a single reachable name, including all its declarations.
type Target struct {
	Name          string    `json:"name"`
	Description   string    `json:"description"`
	Dependencies  []string  `json:"dependencies"`
	IsPatternRule bool      `json:"is_pattern_rule"`
	Recipe        []string  `json:"recipe"`
	Safety        []Finding `json:"safety"`
}

// Finding describes one rule match after context adjustments.
type Finding struct {
	RuleID      string `json:"rule_id"`
	Severity    string `json:"severity"`
	MatchedLine string `json:"matched_line"`
	Description string `json:"description"`
	Suggestion  string `json:"suggestion"`
}

// Diagnostic describes an analysis limitation. An empty target means file-wide.
type Diagnostic struct {
	Code    string `json:"code"`
	Target  string `json:"target"`
	Message string `json:"message"`
}

// Summary counts unique targets, logical recipe commands and rule matches.
type Summary struct {
	TargetCount     int    `json:"target_count"`
	CommandCount    int    `json:"command_count"`
	WarningCount    int    `json:"warning_count"`
	CriticalCount   int    `json:"critical_count"`
	HighestSeverity string `json:"highest_severity"`
}

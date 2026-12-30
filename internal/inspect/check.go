package inspect

import (
	"errors"

	"github.com/rshelekhov/lazymake/internal/makefile"
)

// CheckReport is the versioned whole-file report. It contains only matches
// and limitations, never the dependency graph or unrelated recipe text.
type CheckReport struct {
	SchemaVersion int            `json:"schema_version"`
	Makefile      string         `json:"makefile"`
	FailOn        string         `json:"fail_on"`
	Passed        bool           `json:"passed"`
	Findings      []CheckFinding `json:"findings"`
	Diagnostics   []Diagnostic   `json:"diagnostics"`
	Summary       CheckSummary   `json:"summary"`
}

// CheckFinding identifies the declaration and position of a rule match.
type CheckFinding struct {
	Target string `json:"target"`
	Line   int    `json:"line"`
	Finding
}

// CheckSummary includes matches at all severities, regardless of the threshold.
type CheckSummary struct {
	Summary
	FindingCount int `json:"finding_count"`
	InfoCount    int `json:"info_count"`
}

// ThresholdCount counts matches that fail the selected policy.
func (r CheckReport) ThresholdCount() int {
	switch r.FailOn {
	case "critical":
		return r.Summary.CriticalCount
	case "warning":
		return r.Summary.WarningCount + r.Summary.CriticalCount
	default:
		return 0
	}
}

// ValidateFailOn checks the policy before the CLI opens the input.
func ValidateFailOn(failOn string) error {
	switch failOn {
	case "critical", "warning", "none":
		return nil
	default:
		return errors.New("--fail-on must be critical, warning or none")
	}
}

// Check inspects declarations in source order without following prerequisites.
func Check(path string, source makefile.Inspection, failOn string) (CheckReport, error) {
	if err := ValidateFailOn(failOn); err != nil {
		return CheckReport{}, err
	}
	a, err := newAnalysis()
	if err != nil {
		return CheckReport{}, err
	}
	if err := a.reserveDeclarations(source.Declarations); err != nil {
		return CheckReport{}, err
	}

	a.fileDiagnostics(source)
	report := CheckReport{
		SchemaVersion: 1, Makefile: path, FailOn: failOn, Findings: []CheckFinding{},
	}
	seen := make(map[string]int)
	for _, rule := range source.Declarations {
		for _, name := range rule.Names {
			seen[name]++
			if seen[name] == 2 {
				a.note("repeated_target", name, "Multiple declarations. All recipes were checked, including possible overrides.")
			}
		}
		for _, cmd := range rule.Commands {
			for _, name := range rule.Names {
				a.checkCommand(name, cmd.Text, func(f Finding) {
					report.Findings = append(report.Findings, CheckFinding{Target: name, Line: cmd.Line, Finding: f})
				})
			}
		}
		if a.err != nil {
			return CheckReport{}, a.err
		}
	}
	a.TargetCount = len(seen)
	report.Diagnostics = a.Diagnostics
	report.Summary = CheckSummary{
		Summary: a.Summary, FindingCount: len(report.Findings),
		InfoCount: len(report.Findings) - a.WarningCount - a.CriticalCount,
	}
	report.Passed = report.ThresholdCount() == 0
	return report, nil
}

// Bound the expanded work before matching. One shared recipe can be much
// larger than the input when charged once per owner. No edges are expanded.
func (r *analysis) reserveDeclarations(rules []makefile.Declaration) error {
	for _, rule := range rules {
		size := 0
		for _, cmd := range rule.Commands {
			size += len(cmd.Text)
		}
		for _, name := range rule.Names {
			if err := r.reserveRecipe(name, len(rule.Commands), size); err != nil {
				return err
			}
		}
	}
	return nil
}

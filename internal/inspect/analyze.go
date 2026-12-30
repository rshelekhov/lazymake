package inspect

import (
	"errors"
	"fmt"
	"strings"

	"github.com/rshelekhov/lazymake/internal/graph"
	"github.com/rshelekhov/lazymake/internal/makefile"
	"github.com/rshelekhov/lazymake/internal/safety"
)

// Charge expanded references, not just unique strings. A single line can
// share the same prerequisites, description and recipe across many names.
const (
	maxEdges       = 100000
	maxCommands    = 20000
	maxDiagnostics = 4096
	maxTextBytes   = 8 << 20
)

type analysis struct {
	Report
	edges, commands, textBytes int
	err                        error
}

func (r *analysis) reserve(rules []makefile.Target) error {
	for _, rule := range rules {
		r.edges += len(rule.Dependencies)
		r.commands += len(rule.Recipe)
		if r.edges > maxEdges || r.commands > maxCommands {
			return errors.New("expanded prerequisite or recipe limit exceeded")
		}
		r.textBytes += len(rule.Name) + len(rule.Description)
		for _, dep := range rule.Dependencies {
			r.textBytes += len(dep)
		}
		for _, cmd := range rule.Recipe {
			r.textBytes += len(rule.Name) + len(cmd)
		}
		if r.textBytes > maxTextBytes {
			return errors.New("expanded Makefile text limit exceeded")
		}
	}
	return nil
}

// Analyze explains a declared target using only the selected source and
// built-in rules. Project settings must never suppress findings.
func Analyze(path, root string, source makefile.Inspection) (Report, error) {
	root = makefile.CanonicalName(root)
	rules := make(map[string][]makefile.Target)
	var patterns []string
	for _, rule := range source.Targets {
		rules[rule.Name] = append(rules[rule.Name], rule)
		if rule.IsPatternRule && len(rule.Recipe) > 0 {
			patterns = append(patterns, rule.Name)
		}
	}
	if len(rules[root]) == 0 {
		return Report{}, fmt.Errorf("unknown target %q in %s", root, path)
	}
	checker, err := safety.NewChecker(nil)
	if err != nil {
		return Report{}, err
	}

	// A multi-target declaration can share a large prerequisite list. Only
	// materialize merged edges for names actually reached from the root.
	deps := make(map[string][]string)
	dynamic := make(map[string][]string)
	var report analysis
	order, cycles, err := graph.DependencyOrder(root, func(name string) ([]string, bool, error) {
		declarations, ok := rules[name]
		if !ok {
			return nil, false, nil
		}
		if err := report.reserve(declarations); err != nil {
			return nil, false, err
		}
		deps[name], dynamic[name] = prerequisites(declarations)
		return deps[name], true, nil
	})
	if err != nil {
		return Report{}, err
	}
	report.Report = Report{
		SchemaVersion: 1, Makefile: path, Target: root,
		Targets:     make([]Target, 0, len(order)),
		Diagnostics: []Diagnostic{},
		Summary:     Summary{TargetCount: len(order), HighestSeverity: "none"},
	}
	report.fileDiagnostics(source)
	for _, cycle := range cycles {
		report.note("cycle", cycle[0], "Dependency cycle: "+strings.Join(cycle, " -> "))
	}
	patternBudget := maxTextBytes
	for _, name := range order {
		target := report.collectTarget(rules[name], deps[name])
		report.checkDependencies(target, dynamic[name], rules)
		if len(target.Recipe) == 0 && !target.IsPatternRule && mayUsePattern(name, patterns, &patternBudget) {
			report.note("implicit_rule", name, "No explicit recipe found. A pattern rule may supply one. Implicit rules were not resolved.")
		}
		report.checkCommands(&target, checker)
		if report.err != nil {
			return Report{}, report.err
		}
		report.Targets = append(report.Targets, target)
	}
	return report.Report, nil
}

// This is an advisory check only. If comparing every pattern becomes too
// expensive, conservatively warn instead of claiming no pattern can match.
func mayUsePattern(name string, patterns []string, budget *int) bool {
	for _, pattern := range patterns {
		*budget -= len(pattern) + len(name)
		if *budget < 0 {
			return true
		}
		prefix, suffix, _ := strings.Cut(pattern, "%")
		candidate := name
		if !strings.Contains(pattern, "/") {
			candidate = name[strings.LastIndexByte(name, '/')+1:]
		}
		if len(candidate) > len(prefix)+len(suffix) && strings.HasPrefix(candidate, prefix) && strings.HasSuffix(candidate, suffix) {
			return true
		}
	}
	return false
}

func (r *analysis) checkDependencies(t Target, dynamic []string, rules map[string][]makefile.Target) {
	for _, dep := range dynamic {
		if r.err != nil {
			return
		}
		r.note("dynamic_dependency", t.Name, fmt.Sprintf("Cannot resolve prerequisite '%s' statically.", dep))
	}
	for _, dep := range t.Dependencies {
		if r.err != nil {
			return
		}
		if _, declared := rules[dep]; !declared {
			r.note("unresolved_dependency", t.Name, fmt.Sprintf("Dependency '%s' has no declared rule. It may be a file or external input.", dep))
		}
	}
}

func prerequisites(rules []makefile.Target) (literal, dynamic []string) {
	literal = []string{}
	seen := make(map[string]bool)
	for _, rule := range rules {
		for _, dep := range rule.Dependencies {
			if seen[dep] {
				continue
			}
			seen[dep] = true
			if strings.ContainsAny(dep, "$%") {
				dynamic = append(dynamic, dep)
			} else {
				literal = append(literal, dep)
			}
		}
	}
	return literal, dynamic
}

func (r *analysis) collectTarget(rules []makefile.Target, deps []string) Target {
	t := Target{
		Name: rules[0].Name, IsPatternRule: rules[0].IsPatternRule,
		Dependencies: deps, Recipe: []string{}, Safety: []Finding{},
	}
	if len(rules) > 1 {
		r.note("repeated_target", t.Name, "Multiple declarations. All prerequisites and recipes are shown, including possible overrides.")
	}
	for _, rule := range rules {
		if t.Description == "" {
			t.Description = rule.Description
		}
		t.Recipe = append(t.Recipe, rule.Recipe...)
	}
	r.Summary.CommandCount += len(t.Recipe)
	return t
}

func (r *analysis) checkCommands(t *Target, checker *safety.Checker) {
	hasVariable := false
	for _, cmd := range t.Recipe {
		if r.err != nil {
			return
		}
		hasVariable = hasVariable || strings.Contains(cmd, "$")
		// CheckTarget reports the first match per rule. Check commands
		// individually so an earlier match cannot hide a higher severity.
		// Join continuations only for matching, keeping the original for display.
		result := checker.CheckTarget(makefile.Target{
			Name: t.Name, Recipe: []string{strings.ReplaceAll(cmd, "\\\n", "")},
		})
		if result == nil {
			continue
		}
		for _, match := range result.Matches {
			r.textBytes += len(t.Name) + len(cmd) + len(match.Rule.ID) + len(match.Rule.Description) + len(match.Rule.Suggestion)
			if r.textBytes > maxTextBytes {
				r.err = errors.New("safety report text limit exceeded")
				return
			}
			t.Safety = append(t.Safety, Finding{
				RuleID: match.Rule.ID, Severity: strings.ToLower(match.Severity.String()),
				MatchedLine: cmd, Description: match.Rule.Description, Suggestion: match.Rule.Suggestion,
			})
			r.Summary.count(match.Severity)
		}
	}
	if hasVariable {
		r.note("unresolved_variable", t.Name, "Recipe contains unexpanded variables or expressions. Safety matches may be incomplete.")
	}
}

func (s *Summary) count(severity safety.Severity) {
	switch severity {
	case safety.SeverityCritical:
		s.CriticalCount++
		s.HighestSeverity = "critical"
	case safety.SeverityWarning:
		s.WarningCount++
		if s.CriticalCount == 0 {
			s.HighestSeverity = "warning"
		}
	case safety.SeverityInfo:
		if s.HighestSeverity == "none" {
			s.HighestSeverity = "info"
		}
	}
}

func (r *analysis) note(code, target, message string) {
	if r.err != nil {
		return
	}
	r.textBytes += len(target) + len(message)
	if len(r.Diagnostics) >= maxDiagnostics || r.textBytes > maxTextBytes {
		r.err = errors.New("diagnostic report limit exceeded")
		return
	}
	r.Diagnostics = append(r.Diagnostics, Diagnostic{Code: code, Target: target, Message: message})
}

func (r *analysis) fileDiagnostics(source makefile.Inspection) {
	if source.HasIncludes {
		r.note("include", "", "Included files were not read. They may declare additional rules.")
	}
	if source.HasConditionals {
		r.note("conditional", "", "Conditions were not evaluated. Rules from multiple branches may appear together.")
	}
	if source.HasDynamicRules {
		r.note("dynamic_rule", "", "Computed target names and generated rules were not expanded.")
	}
	if source.HasExtraPrereqs {
		r.note("extra_prereqs", "", ".EXTRA_PREREQS may add dependencies. Its value was not evaluated.")
	}
}

package cli

import (
	"bufio"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/rshelekhov/lazymake/internal/inspect"
)

func writeExplanation(out io.Writer, report inspect.Report) error {
	// bufio retains the first write error and returns it on Flush.
	w := bufio.NewWriter(out)
	targets := make(map[string]inspect.Target, len(report.Targets))
	for _, target := range report.Targets {
		targets[target.Name] = target
	}
	_, _ = fmt.Fprint(w, terminalText(report.Target))
	if desc := targets[report.Target].Description; desc != "" {
		_, _ = fmt.Fprintf(w, " — %s", terminalText(desc))
	}
	_, _ = fmt.Fprintf(w, "\n  File  %s", terminalText(report.Makefile))

	_, _ = fmt.Fprint(w, "\n\nDependencies\n")
	writeDependencyTree(w, report.Target, targets)
	_, _ = fmt.Fprint(w, "\nRecipes\n")
	for _, t := range report.Targets {
		_, _ = fmt.Fprintf(w, "  %s\n", terminalText(t.Name))
		if len(t.Recipe) == 0 {
			_, _ = fmt.Fprintln(w, "    (no recipe)")
		}
		for _, command := range t.Recipe {
			writeCommand(w, command, "    ")
		}
	}

	infoCount := writeFindings(w, report)
	if len(report.Diagnostics) > 0 {
		_, _ = fmt.Fprint(w, "\nDiagnostics\n")
		for _, d := range report.Diagnostics {
			label := d.Code
			if d.Target != "" {
				label += " [" + terminalText(d.Target) + "]"
			}
			_, _ = fmt.Fprintf(w, "  %s  %s\n", label, terminalText(d.Message))
		}
	}

	s := report.Summary
	_, _ = fmt.Fprintf(w, "\nSummary\n  %s · %s · %s · %d critical",
		countLabel(s.TargetCount, "target"), countLabel(s.CommandCount, "command"),
		countLabel(s.WarningCount, "warning"), s.CriticalCount)
	if infoCount > 0 {
		_, _ = fmt.Fprintf(w, " · %d info", infoCount)
	}
	_, _ = fmt.Fprintln(w)
	if n := len(report.Diagnostics); n > 0 {
		_, _ = fmt.Fprintf(w, "  %s\n", countLabel(n, "analysis limitation"))
	}
	return w.Flush()
}

func countLabel(count int, label string) string {
	if count != 1 {
		label += "s"
	}
	return fmt.Sprintf("%d %s", count, label)
}

func writeCommand(w *bufio.Writer, command, prefix string) {
	for line := range strings.SplitSeq(command, "\n") {
		_, _ = fmt.Fprintln(w, prefix+terminalText(line))
		prefix = "    "
	}
}

func writeFindings(w *bufio.Writer, report inspect.Report) int {
	_, _ = fmt.Fprint(w, "\nSafety\n")
	if report.Summary.HighestSeverity == "none" {
		_, _ = fmt.Fprintln(w, "  No matching safety rules")
		return 0
	}
	first := true
	infoCount := 0
	for _, t := range report.Targets {
		for _, finding := range t.Safety {
			if finding.Severity == "info" {
				infoCount++
			}
			if !first {
				_, _ = fmt.Fprintln(w)
			}
			first = false
			_, _ = fmt.Fprintf(w, "  %-8s %s\n  Target   %s\n",
				strings.ToUpper(finding.Severity), finding.RuleID, terminalText(t.Name))
			command := finding.MatchedLine
			if len(command) > 320 {
				// Full text is already present in Recipes.
				end := 320
				for end > 0 && !utf8.RuneStart(command[end]) {
					end--
				}
				command = command[:end] + "… (see Recipes)"
			}
			writeCommand(w, command, "  Command  ")
			_, _ = fmt.Fprintf(w, "  %s\n  %s\n", finding.Description, finding.Suggestion)
		}
	}
	return infoCount
}

// Expand each target once. Bound indentation on deep chains so a small input
// cannot produce quadratic amounts of whitespace.
func writeDependencyTree(w *bufio.Writer, root string, targets map[string]inspect.Target) {
	type branch struct {
		name, prefix string
		next         int
	}
	stack := []branch{{name: root, prefix: "  "}}
	shown := map[string]bool{root: true}
	active := map[string]bool{root: true}
	_, _ = fmt.Fprintf(w, "  %s\n", terminalText(root))
	for len(stack) > 0 {
		parent := &stack[len(stack)-1]
		deps := targets[parent.name].Dependencies
		if parent.next == len(deps) {
			delete(active, parent.name)
			stack = stack[:len(stack)-1]
			continue
		}
		name := deps[parent.next]
		parent.next++
		edge, extension := "├── ", "│   "
		if parent.next == len(deps) {
			edge, extension = "└── ", "    "
		}
		prefix := parent.prefix
		if len(stack) > 16 {
			prefix = fmt.Sprintf("  … [%d] ", len(stack))
			extension = ""
		}
		_, _ = fmt.Fprint(w, prefix+edge+terminalText(name))
		_, declared := targets[name]
		switch {
		case !declared:
			_, _ = fmt.Fprintln(w, " (file or external)")
		case active[name]:
			_, _ = fmt.Fprintln(w, " (cycle)")
		case shown[name]:
			_, _ = fmt.Fprintln(w, " (already shown)")
		default:
			_, _ = fmt.Fprintln(w)
			shown[name] = true
			active[name] = true
			stack = append(stack, branch{name: name, prefix: prefix + extension})
		}
	}
}

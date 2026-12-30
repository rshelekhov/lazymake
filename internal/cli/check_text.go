package cli

import (
	"bufio"
	"fmt"
	"io"
	"strings"

	"github.com/rshelekhov/lazymake/internal/inspect"
)

func writeCheck(out io.Writer, report inspect.CheckReport) error {
	w := bufio.NewWriter(out)
	_, _ = fmt.Fprintln(w, terminalText(report.Makefile))
	if len(report.Findings) == 0 {
		_, _ = fmt.Fprint(w, "\nNo matching safety rules.\n")
	}
	for _, f := range report.Findings {
		_, _ = fmt.Fprintf(w, "\n  %-8s  %s\n  %s · line %d\n",
			strings.ToUpper(f.Severity), f.RuleID, terminalText(f.Target), f.Line)
		writeCommand(w, commandPreview(f.MatchedLine, "--json"), "    ")
		_, _ = fmt.Fprintf(w, "    %s\n    %s\n", f.Description, f.Suggestion)
	}
	writeDiagnostics(w, "Diagnostics — incomplete static analysis", report.Diagnostics)
	writeSummary(w, report.Summary.Summary, report.Summary.InfoCount, len(report.Diagnostics))
	switch {
	case report.Passed:
		_, _ = fmt.Fprint(w, "\nCheck passed\n")
	case report.FailOn == "critical":
		_, _ = fmt.Fprintf(w, "\nCheck failed — %s\n", countLabel(report.ThresholdCount(), "critical finding"))
	default:
		_, _ = fmt.Fprintf(w, "\nCheck failed — %s at or above warning\n", countLabel(report.ThresholdCount(), "finding"))
	}
	return w.Flush()
}

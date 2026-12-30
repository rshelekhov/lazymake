package cli

import (
	"bufio"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/rshelekhov/lazymake/internal/inspect"
)

func writeDiagnostics(w *bufio.Writer, title string, diagnostics []inspect.Diagnostic) {
	if len(diagnostics) == 0 {
		return
	}
	_, _ = fmt.Fprintf(w, "\n%s\n", title)
	for _, d := range diagnostics {
		label := d.Code
		if d.Target != "" {
			label += " [" + terminalText(d.Target) + "]"
		}
		_, _ = fmt.Fprintf(w, "  %s  %s\n", label, terminalText(d.Message))
	}
}

func writeSummary(w *bufio.Writer, s inspect.Summary, infoCount, limitations int) {
	_, _ = fmt.Fprintf(w, "\nSummary\n  %s · %s · %s · %d critical",
		countLabel(s.TargetCount, "target"), countLabel(s.CommandCount, "command"),
		countLabel(s.WarningCount, "warning"), s.CriticalCount)
	if infoCount > 0 {
		_, _ = fmt.Fprintf(w, " · %d info", infoCount)
	}
	_, _ = fmt.Fprintln(w)
	if limitations > 0 {
		_, _ = fmt.Fprintf(w, "  %s\n", countLabel(limitations, "analysis limitation"))
	}
}

func countLabel(count int, label string) string {
	if count != 1 {
		label += "s"
	}
	return fmt.Sprintf("%d %s", count, label)
}

func commandPreview(command, fullText string) string {
	const limit = 320
	if len(command) <= limit {
		return command
	}
	end := limit
	for end > 0 && !utf8.RuneStart(command[end]) {
		end--
	}
	return command[:end] + "… (see " + fullText + ")"
}

func writeCommand(w *bufio.Writer, command, prefix string) {
	for line := range strings.SplitSeq(command, "\n") {
		_, _ = fmt.Fprintln(w, prefix+terminalText(line))
		prefix = "    "
	}
}

package cli

import (
	"errors"
	"io"
	"unicode/utf8"

	"github.com/rshelekhov/lazymake/internal/inspect"
	"github.com/rshelekhov/lazymake/internal/makefile"
	"github.com/spf13/cobra"
)

// NewExplainCommand inspects a target without starting the TUI or invoking make.
func NewExplainCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "explain <target>",
		Short: "Inspect dependencies, recipes and safety warnings without running make",
		Long: "Statically inspect one declared target and its prerequisites using built-in safety rules.\n" +
			"Recipes can contain secrets. Variables and includes are not expanded.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path, source, err := readInspectionInput(cmd, makefile.InspectReader)
			if err != nil {
				return errors.New(terminalText(err.Error()))
			}
			report, err := inspect.Analyze(path, args[0], source)
			if err != nil {
				return errors.New(terminalText(err.Error()))
			}
			defer catchBrokenPipe()()
			if asJSON {
				return writeExplanationJSON(cmd.OutOrStdout(), report)
			}
			return writeExplanation(cmd.OutOrStdout(), report)
		},
	}
	cmd.SetFlagErrorFunc(FlagError)
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output versioned JSON with recipes, findings and diagnostics")
	return cmd
}

func writeExplanationJSON(w io.Writer, report inspect.Report) error {
	if !utf8.ValidString(report.Makefile) || !utf8.ValidString(report.Target) {
		return errInvalidUTF8
	}
	for _, t := range report.Targets {
		if !validTargetText(t.Name, t.Description, t.Dependencies) {
			return errInvalidUTF8
		}
		// matched_line is copied from recipe. Rule metadata is built in.
		for _, line := range t.Recipe {
			if !utf8.ValidString(line) {
				return errInvalidUTF8
			}
		}
	}
	for _, d := range report.Diagnostics {
		if !utf8.ValidString(d.Message) || !utf8.ValidString(d.Target) {
			return errInvalidUTF8
		}
	}
	return writeJSON(w, report)
}

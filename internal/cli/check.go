package cli

import (
	"errors"
	"io"
	"unicode/utf8"

	"github.com/rshelekhov/lazymake/internal/inspect"
	"github.com/rshelekhov/lazymake/internal/makefile"
	"github.com/spf13/cobra"
)

var errCheckFailed = errors.New("check threshold reached")

// NewCheckCommand checks all declared recipes without invoking make.
func NewCheckCommand() *cobra.Command {
	var asJSON bool
	var failOn string
	cmd := &cobra.Command{
		Use:   "check",
		Short: "Check Makefile recipes against all built-in safety rules",
		Long: "Statically check one Makefile without running make or following includes.\n" +
			"Safety configuration is ignored. Matched commands may contain secrets.\n" +
			"Exit codes: 0 passed, 1 error, 2 finding at or above the threshold.",
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := inspect.ValidateFailOn(failOn); err != nil {
				return err
			}
			path, source, err := readInspectionInput(cmd, makefile.InspectReader)
			if err != nil {
				return errors.New(terminalText(err.Error()))
			}
			report, err := inspect.Check(path, source, failOn)
			if err != nil {
				return errors.New(terminalText(err.Error()))
			}
			write := writeCheck
			if asJSON {
				write = writeCheckJSON
			}
			if err := write(cmd.OutOrStdout(), report); err != nil {
				return err
			}
			if !report.Passed {
				// The completed report is the only output for exit code 2.
				cmd.SilenceErrors = true
				return errCheckFailed
			}
			return nil
		},
	}
	cmd.SetFlagErrorFunc(FlagError)
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output versioned JSON with findings and diagnostics")
	cmd.Flags().StringVar(&failOn, "fail-on", "critical", "Fail on critical, warning (includes critical), or none (report only)")
	return cmd
}

func writeCheckJSON(w io.Writer, report inspect.CheckReport) error {
	if !utf8.ValidString(report.Makefile) || !validDiagnosticText(report.Diagnostics) {
		return errInvalidUTF8
	}
	for _, f := range report.Findings {
		if !utf8.ValidString(f.Target) || !utf8.ValidString(f.MatchedLine) {
			return errInvalidUTF8
		}
	}
	return writeJSON(w, report)
}

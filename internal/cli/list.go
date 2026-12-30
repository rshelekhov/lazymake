package cli

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/rshelekhov/lazymake/internal/makefile"
	"github.com/spf13/cobra"
)

// NewListCommand lists targets without starting the TUI or invoking make.
func NewListCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List Makefile targets and descriptions without running make",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			path, targets, err := readInspectionInput(cmd, makefile.ParseReader)
			if err != nil {
				return errors.New(terminalText(err.Error()))
			}
			defer catchBrokenPipe()()
			if asJSON {
				if !utf8.ValidString(path) {
					return errInvalidUTF8
				}
				for _, t := range targets {
					if !validTargetText(t.Name, t.Description, t.Dependencies) {
						return errInvalidUTF8
					}
				}
				return writeJSON(cmd.OutOrStdout(), newListOutput(path, targets))
			}
			return writeTextList(cmd.OutOrStdout(), targets)
		},
	}
	cmd.SetFlagErrorFunc(FlagError)
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output versioned JSON with dependencies and pattern rules")
	return cmd
}

// Keep the public schema independent of parser fields such as Recipe.
type listOutput struct {
	SchemaVersion int          `json:"schema_version"`
	Makefile      string       `json:"makefile"`
	Targets       []listTarget `json:"targets"`
}

type listTarget struct {
	Name          string   `json:"name"`
	Description   string   `json:"description"`
	Dependencies  []string `json:"dependencies"`
	IsPatternRule bool     `json:"is_pattern_rule"`
}

func newListOutput(path string, targets []makefile.Target) listOutput {
	out := listOutput{
		SchemaVersion: 1,
		Makefile:      path,
		Targets:       make([]listTarget, len(targets)),
	}
	for i, target := range targets {
		deps := target.Dependencies
		if deps == nil {
			deps = []string{}
		}
		out.Targets[i] = listTarget{
			Name:          target.Name,
			Description:   target.Description,
			Dependencies:  deps,
			IsPatternRule: target.IsPatternRule,
		}
	}
	return out
}

func writeTextList(w io.Writer, targets []makefile.Target) error {
	for _, target := range targets {
		line := target.Name
		if target.Description != "" {
			line += "  " + target.Description
		}
		if _, err := fmt.Fprintln(w, terminalText(line)); err != nil {
			return err
		}
	}
	return nil
}

// Paths and Makefile text can contain terminal controls or invalid UTF-8.
func terminalText(s string) string {
	if !utf8.ValidString(s) || strings.IndexFunc(s, terminalControl) >= 0 {
		return strconv.Quote(s)
	}
	return s
}

func terminalControl(r rune) bool {
	return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) || r == '\u2028' || r == '\u2029'
}

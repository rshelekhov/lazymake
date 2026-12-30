package main

import (
	"errors"
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/rshelekhov/lazymake/config"
	"github.com/rshelekhov/lazymake/internal/cli"
	"github.com/rshelekhov/lazymake/internal/presets"
	"github.com/rshelekhov/lazymake/internal/tui"
	"github.com/rshelekhov/lazymake/internal/workspace"
	"github.com/rshelekhov/lazymake/version"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var rootCmd = &cobra.Command{
	Use:               "lazymake",
	Version:           version.Version,
	Short:             "Inspect and run Makefile targets",
	Long:              "Run lazymake without a subcommand to open the interactive target browser.",
	Args:              cobra.NoArgs,
	SilenceUsage:      true,
	CompletionOptions: cobra.CompletionOptions{DisableDefaultCmd: true},
	PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
		if file := cmd.Flag("file"); file != nil && file.Changed && file.Value.String() == "" {
			return errors.New("--file requires a non-empty path")
		}
		return nil
	},
	RunE: runTUI,
}

func init() {
	rootCmd.SetFlagErrorFunc(cli.FlagError)
	rootCmd.PersistentFlags().StringP("file", "f", "", "Path to Makefile (default: config or GNUmakefile, makefile, Makefile)")
	rootCmd.Flags().Bool("dry-run", false, "Preview commands via 'make -n' without executing them")
	rootCmd.AddCommand(cli.NewListCommand(), cli.NewExplainCommand(), cli.NewCheckCommand())

	if err := viper.BindPFlag("makefile", rootCmd.PersistentFlags().Lookup("file")); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "Error binding makefile flag: %v\n", err)
		os.Exit(1)
	}

	if err := viper.BindPFlag("dry_run", rootCmd.Flags().Lookup("dry-run")); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "Error binding dry-run flag: %v\n", err)
		os.Exit(1)
	}
}

func runTUI(_ *cobra.Command, _ []string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	// Initialize workspace manager
	workspaceMgr, err := workspace.Load()
	if err != nil {
		// Graceful degradation: continue with empty workspace manager
		workspaceMgr = workspace.NewEmpty()
	}

	// Initialize saved presets manager (issue #35). Failures here
	// degrade gracefully: an empty manager means "no presets yet",
	// the rest of the TUI works as before.
	presetsMgr, err := presets.Load()
	if err != nil {
		presetsMgr = presets.NewEmpty()
	}

	m := tui.NewModel(cfg)
	m.WorkspaceManager = workspaceMgr
	m.Presets = presetsMgr

	p := tea.NewProgram(m, tea.WithAltScreen())

	if _, err := p.Run(); err != nil {
		return err
	}

	return nil
}

func main() {
	if err := cli.Execute(rootCmd); err != nil {
		os.Exit(cli.ExitCode(err))
	}
}

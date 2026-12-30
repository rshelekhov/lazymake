package cli

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"unicode/utf8"

	"github.com/spf13/cobra"
)

// FlagError also protects diagnostics produced before Cobra has identified
// the inspection subcommand.
func FlagError(_ *cobra.Command, err error) error {
	return errors.New(terminalText(err.Error()))
}

// Execute preserves Cobra's standard help formatting while propagating
// writes that its help callback cannot return to RunE.
func Execute(root *cobra.Command) error {
	help := root.HelpFunc()
	var helpErr error
	root.SetHelpFunc(func(cmd *cobra.Command, args []string) {
		defer catchBrokenPipe()()
		out := cmd.OutOrStdout()
		w := bufio.NewWriter(out)
		cmd.SetOut(w)
		defer cmd.SetOut(out)
		help(cmd, args)
		helpErr = w.Flush()
	})
	if err := root.Execute(); err != nil {
		return err
	}
	if helpErr != nil {
		root.PrintErrln(root.ErrPrefix(), helpErr)
	}
	return helpErr
}

// An EPIPE on stdout should be handled like any other failed write.
func catchBrokenPipe() func() {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGPIPE)
	return func() { signal.Stop(ch) }
}

var errInvalidUTF8 = errors.New("cannot encode invalid UTF-8 in JSON")

// encoding/json silently replaces invalid bytes with U+FFFD. In particular,
// different graph keys would then be indistinguishable after decoding.
func validTargetText(name, description string, dependencies []string) bool {
	if !utf8.ValidString(name) || !utf8.ValidString(description) {
		return false
	}
	for _, dep := range dependencies {
		if !utf8.ValidString(dep) {
			return false
		}
	}
	return true
}

func writeJSON(w io.Writer, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	// encoding/json already escapes ASCII C0 controls. Escape DEL, C1 and
	// bidi controls as JSON too, preserving the original values on decode.
	var escaped bytes.Buffer
	for {
		i := bytes.IndexFunc(data, terminalControl)
		if i < 0 {
			break
		}
		escaped.Write(data[:i])
		r, n := utf8.DecodeRune(data[i:])
		_, _ = fmt.Fprintf(&escaped, "\\u%04x", r)
		data = data[i+n:]
	}
	if escaped.Len() > 0 {
		escaped.Write(data)
		data = escaped.Bytes()
	}
	_, err = w.Write(append(data, '\n'))
	return err
}

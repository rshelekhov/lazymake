// Package termguard suppresses Bubble Tea v1's color query for static inspection.
package termguard

import "os"

// Bubble Tea v1 calls lipgloss.HasDarkBackground during package initialization.
// On a TTY this writes an OSC sequence to stdout before Cobra can run. Keep
// this package dependent only on os so it initializes before termenv.
func init() {
	for i := 1; i < len(os.Args); i++ {
		switch os.Args[i] {
		case "-f", "--file":
			i++ // A TUI invocation can point to a file named after a command.
		case "list", "explain":
			_ = os.Setenv("TERM", "dumb")
			return
		}
	}
}

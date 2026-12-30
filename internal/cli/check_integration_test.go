package cli

import (
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/rshelekhov/lazymake/internal/inspect"
)

func TestCheckCLI(t *testing.T) {
	bin := buildCLIBinary(t)
	run := bin.run
	t.Run("clean JSON on a terminal", func(t *testing.T) {
		testJSONOnTTY(t, string(bin), "check")
	})
	t.Setenv("PATH", t.TempDir())

	t.Run("conditional comment keeps subsequent recipe", func(t *testing.T) {
		dir := t.TempDir()
		writeFixture(t, dir, "Makefile", "deploy:\nifdef DEV\nendif# DEV\n\tterraform destroy\n")
		var got inspect.CheckReport
		raw := run(t, dir, 2, "check", "--json")
		if err := json.Unmarshal([]byte(raw), &got); err != nil || len(got.Findings) != 1 ||
			got.Findings[0].Line != 4 || got.Findings[0].Target != "deploy" || got.Findings[0].Severity != "critical" {
			t.Fatalf("expected a critical finding after endif: %q, %v", raw, err)
		}
	})

	t.Run("global safety cannot hide or expand a matched command", func(t *testing.T) {
		dir := t.TempDir()
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("USERPROFILE", home)
		t.Setenv("TOKEN", "ENVIRONMENT_SECRET")
		writeFixture(t, home, configName, "makefile: selected.mk\nsafety:\n  enabled: false\n  exclude_targets: [deploy]\n  enabled_rules: [helm-delete]\n")
		writeFixture(t, dir, "selected.mk", "deploy: ; terraform destroy $(TOKEN)\n")
		var got inspect.CheckReport
		raw := run(t, dir, 2, "check", "--json")
		if err := json.Unmarshal([]byte(raw), &got); err != nil || got.Makefile != "selected.mk" ||
			len(got.Findings) != 1 || got.Findings[0].MatchedLine != "terraform destroy $(TOKEN)" ||
			strings.Contains(raw, "ENVIRONMENT_SECRET") {
			t.Fatalf("unexpected global config or variable handling: %q, %v", raw, err)
		}
	})

	t.Run("golden output without make or a terminal", func(t *testing.T) {
		dir := t.TempDir()
		writeFixture(t, dir, "Makefile", "build: ; echo PRIVATE\ndeploy: build\n\tkubectl apply -f production.yaml\n")
		const wantText = `Makefile

  WARNING   deployment-commands
  deploy · line 3
    kubectl apply -f production.yaml
    Deploys or applies infrastructure changes. May affect running systems.
    Review changes with plan/diff first. Verify target environment. Consider using staging before production.

Summary
  2 targets · 2 commands · 1 warning · 0 critical

Check passed
`
		const wantJSON = `{"schema_version":1,"makefile":"Makefile","fail_on":"critical","passed":true,"findings":[` +
			`{"target":"deploy","line":3,"rule_id":"deployment-commands","severity":"warning",` +
			`"matched_line":"kubectl apply -f production.yaml","description":"Deploys or applies infrastructure changes. May affect running systems.",` +
			`"suggestion":"Review changes with plan/diff first. Verify target environment. Consider using staging before production."}],` +
			`"diagnostics":[],"summary":{"target_count":2,"command_count":2,"warning_count":1,"critical_count":0,` +
			`"highest_severity":"warning","finding_count":1,"info_count":0}}` + "\n"
		if text := run(t, dir, 0, "check"); text != wantText {
			t.Fatalf("unexpected text:\n%s", text)
		}
		for range 3 {
			if raw := run(t, dir, 0, "check", "--json"); raw != wantJSON {
				t.Fatalf("unexpected JSON:\n%s", raw)
			}
		}
		if text := run(t, dir, 2, "check", "--fail-on", "warning"); !strings.Contains(text, "Check failed — 1 finding at or above warning") {
			t.Fatalf("unexpected status: %q", text)
		}
	})

	t.Run("empty file and incomplete analysis", func(t *testing.T) {
		dir := t.TempDir()
		writeFixture(t, dir, "Makefile", "")
		want := "Makefile\n\nNo matching safety rules.\n\nSummary\n  0 targets · 0 commands · 0 warnings · 0 critical\n\nCheck passed\n"
		if got := run(t, dir, 0, "check"); got != want {
			t.Fatalf("unexpected output: %q", got)
		}
		raw := run(t, dir, 0, "check", "--json")
		if !strings.Contains(raw, `"findings":[],"diagnostics":[]`) || !strings.Contains(raw, `"highest_severity":"none"`) {
			t.Fatalf("unexpected empty report: %q", raw)
		}
		writeFixture(t, dir, "Makefile", "include another.mk\nbuild: input.c ; echo $(TOKEN)\n")
		text := run(t, dir, 0, "check", "--fail-on=warning")
		for _, part := range []string{"incomplete static analysis", "include", "unresolved_variable [build]", "2 analysis limitations", "Check passed"} {
			if !strings.Contains(text, part) {
				t.Errorf("missing %q in %q", part, text)
			}
		}
		if strings.Contains(text, "TOKEN") || strings.Contains(text, "input.c") {
			t.Errorf("unmatched input leaked: %q", text)
		}
	})

	t.Run("full JSON with policy exit codes and file precedence", func(t *testing.T) {
		dir := t.TempDir()
		writeFixture(t, dir, configName, "makefile: [")
		writeFixture(t, dir, "other file.mk", "deploy: ; terraform destroy\n\tgit reset --hard\nclean: ; docker system prune")
		for _, tt := range []struct {
			policy string
			code   int
			args   []string
		}{
			{"critical", 2, []string{"-f", "other file.mk", "check", "--json"}},
			{"critical", 2, []string{"check", "--json", "--file=other file.mk", "--fail-on", "critical"}},
			{"warning", 2, []string{"check", "-f", "other file.mk", "--json", "--fail-on=warning"}},
			{"none", 0, []string{"check", "--json", "-f", "other file.mk", "--fail-on", "none"}},
		} {
			raw := run(t, dir, tt.code, tt.args...)
			var got inspect.CheckReport
			if err := json.Unmarshal([]byte(raw), &got); err != nil || !strings.HasSuffix(raw, "\n") || strings.Count(raw, "\n") != 1 ||
				got.SchemaVersion != 1 || got.Makefile != "other file.mk" || got.FailOn != tt.policy || got.Passed != (tt.code == 0) ||
				got.Summary.HighestSeverity != "critical" || got.Summary.InfoCount != 1 || got.Summary.CriticalCount != 1 ||
				got.Summary.WarningCount != 1 || len(got.Findings) != 3 || got.Summary.FindingCount != 3 {
				t.Fatalf("args %v: unexpected JSON: %q, %v", tt.args, raw, err)
			}
		}
		text := run(t, dir, 2, "check", "-f", "other file.mk")
		if !strings.Contains(text, "Check failed — 1 critical finding") || !strings.Contains(text, "1 info") {
			t.Fatalf("missing status or counts: %q", text)
		}
	})

	t.Run("help and single error on stderr", func(t *testing.T) {
		dir := t.TempDir()
		help := run(t, dir, 0, "check", "--help")
		for _, part := range []string{"check [flags]", "--file", "--fail-on", "--json", "critical", "warning", "none"} {
			if !strings.Contains(help, part) || strings.Contains(help, "--dry-run") {
				t.Errorf("unexpected help: %q", help)
			}
		}
		for _, policy := range []string{"none", "critical", "warning"} {
			run(t, dir, 1, "check", "--json", "--fail-on", policy, "-f", "missing.mk")
		}
		writeFixture(t, dir, "Makefile", "all: ; terraform destroy\n")
		for _, args := range [][]string{
			{"check", "target"}, {"check", "--json", "--", "bad\x1b\n"},
			{"check", "--fail-on", "info"}, {"check", "--fail-on="}, {"check", "--fail-on", "NONE"},
			{"check", "--fail-on"}, {"check", "--dry-run"}, {"check", "--file="}, {"check", "-f", "."},
			{"check", "--json", "-f", "bad\x1b\n"}, {"check", "--bad\x1b\n"}, {"check", "--fail-on", "bad\x1b\n"},
		} {
			if msg := run(t, dir, 1, args...); strings.ContainsAny(msg, "\x1b\r") || strings.Contains(msg, "Usage") {
				t.Fatalf("unexpected diagnostic: %q", msg)
			}
		}
		for _, bad := range []string{".RECIPEPREFIX := $(UNKNOWN)", strings.Repeat("x", 70000), "a b:\n" + strings.Repeat("\techo ok\n", 10001)} {
			writeFixture(t, dir, "Makefile", "all: ; terraform destroy\n"+bad)
			run(t, dir, 1, "check", "--json", "--fail-on", "none")
		}
	})

	t.Run("untrusted text and full JSON commands", func(t *testing.T) {
		dir := t.TempDir()
		name := "цель🚀\x1b[31m\u202e"
		command := "terraform destroy \x1b]52;c;x\a\u009b\u2028" + strings.Repeat("界", 300)
		writeFixture(t, dir, "Makefile", name+": ; "+command+"\n"+name+":\n")
		text := run(t, dir, 2, "check")
		if !utf8.ValidString(text) || strings.ContainsAny(text, "\x1b\a\u202e\u009b\u2028\ufffd") ||
			!strings.Contains(text, "цель🚀") || !strings.Contains(text, "… (see --json)") || strings.Contains(text, strings.Repeat("界", 300)) {
			t.Fatalf("unsafe preview: %q", text)
		}
		raw := run(t, dir, 2, "check", "--json")
		var got inspect.CheckReport
		if err := json.Unmarshal([]byte(raw), &got); err != nil || strings.ContainsAny(raw, "\x1b\a\u202e\u009b\u2028") ||
			len(got.Findings) != 1 || got.Findings[0].Target != name || got.Findings[0].MatchedLine != command ||
			len(got.Diagnostics) != 1 || got.Diagnostics[0].Target != name {
			t.Fatalf("unexpected JSON: %q, %v", raw, err)
		}
		for _, input := range []string{"bad\xff: ; terraform destroy", "deploy: ; terraform destroy \xff", "bad\xff: ; echo $(UNRESOLVED)"} {
			writeFixture(t, dir, "Makefile", input)
			if msg := run(t, dir, 1, "check", "--json"); !strings.Contains(msg, "UTF-8") {
				t.Fatalf("expected UTF-8 diagnostic: %q", msg)
			}
			if text := run(t, dir, 0, "check", "--fail-on", "none"); !strings.Contains(text, `\xff`) {
				t.Fatalf("expected escaped bytes: %q", text)
			}
		}
	})
}

type shortOutput struct{}

func (shortOutput) Write(p []byte) (int, error) { return len(p) - 1, nil }

func TestCheckWriteFailureTakesPriority(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	writeFixture(t, dir, "Makefile", "deploy: ; terraform destroy\n")
	writeFixture(t, dir, configName, "makefile: Makefile\n")
	for _, tt := range []struct {
		out  io.Writer
		want error
	}{
		{failedOutput{io.ErrClosedPipe}, io.ErrClosedPipe},
		{shortOutput{}, io.ErrShortWrite},
	} {
		for _, args := range [][]string{{}, {"--json"}} {
			cmd := NewCheckCommand()
			cmd.SetArgs(args)
			cmd.SetOut(tt.out)
			cmd.SilenceErrors = true
			if err := cmd.Execute(); !errors.Is(err, tt.want) || ExitCode(err) != 1 {
				t.Errorf("expected %v, got %v", tt.want, err)
			}
		}
	}
}

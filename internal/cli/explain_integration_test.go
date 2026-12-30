package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/rshelekhov/lazymake/internal/inspect"
	"github.com/rshelekhov/lazymake/internal/safety"
)

func TestExplainCLI(t *testing.T) {
	bin := buildCLIBinary(t)
	run := bin.run
	t.Run("clean JSON on a terminal", func(t *testing.T) {
		testJSONOnTTY(t, string(bin), "explain", "build")
	})
	originalPath := os.Getenv("PATH")
	t.Setenv("PATH", t.TempDir())

	t.Run("bad global flag, flag-like targets and output encoding", func(t *testing.T) {
		dir := t.TempDir()
		writeFixture(t, dir, "Makefile", "root:\n--help:\n--json:\n-f:\n")
		for _, name := range []string{"--help", "--json", "-f"} {
			raw := run(t, dir, 0, "explain", "--json", "--", name)
			var obj map[string]any
			if err := json.Unmarshal([]byte(raw), &obj); err != nil || obj["target"] != name ||
				obj["schema_version"] != float64(1) || !strings.HasSuffix(raw, "\n") {
				t.Fatalf("unexpected JSON: %q, %v", raw, err)
			}
		}
		for _, args := range [][]string{{"--bad\x1b\nLINE", "explain", "root"}, {"--bad\x1b\nLINE", "list"}} {
			if msg := run(t, dir, 1, args...); strings.Contains(msg, "\x1b") {
				t.Fatalf("unescaped diagnostic: %q", msg)
			}
		}
		writeFixture(t, dir, "Makefile", "root: x\xff x\xfe\nx\xff: ; terraform destroy\nx\xfe: ; echo ok\n")
		for _, args := range [][]string{{"explain", "root", "--json"}, {"list", "--json"}} {
			if msg := run(t, dir, 1, args...); !strings.Contains(msg, "UTF-8") {
				t.Fatalf("expected a UTF-8 diagnostic, got %q", msg)
			}
		}
		if text := run(t, dir, 0, "explain", "root"); !strings.Contains(text, `x\xff`) || !strings.Contains(text, `x\xfe`) {
			t.Fatalf("expected distinct byte escapes in text: %q", text)
		}
		for _, source := range []string{"root: ; echo \xff", "root: ## \xff", "root: $(DYNAMIC)\xff"} {
			writeFixture(t, dir, "Makefile", source)
			if msg := run(t, dir, 1, "explain", "root", "--json"); !strings.Contains(msg, "UTF-8") {
				t.Fatalf("expected invalid UTF-8 in report for %q, got %q", source, msg)
			}
		}
		// A byte that will never appear in list output must not break list.
		writeFixture(t, dir, "Makefile", "root: ; echo \xff")
		run(t, dir, 0, "list", "--json")
	})

	t.Run("inspection failure never emits a partial report", func(t *testing.T) {
		dir := t.TempDir()
		var names strings.Builder
		for i := range 64 {
			fmt.Fprintf(&names, "n%d ", i)
		}
		writeFixture(t, dir, "Makefile", names.String()+": "+names.String()+"\n")
		for _, args := range [][]string{{"explain", "n0"}, {"explain", "n0", "--json"}} {
			if msg := run(t, dir, 1, args...); !strings.Contains(msg, "limit") {
				t.Fatalf("expected a limit diagnostic, got %q", msg)
			}
		}
	})

	t.Run("file, cycles, shared nodes, long commands and counts", func(t *testing.T) {
		dir := t.TempDir()
		long := "docker system prune " + strings.Repeat("ж", 350)
		writeFixture(t, dir, configName, "makefile: alternate.mk\n")
		writeFixture(t, dir, "alternate.mk", "root: a b\na b: clean\nclean: root ; "+long+"\n")
		got := run(t, dir, 0, "explain", "root")
		for _, want := range []string{"alternate.mk", "root (cycle)", "clean (already shown)", "1 info", "1 analysis limitation", "… (see Recipes)"} {
			if !strings.Contains(got, want) {
				t.Errorf("missing %q in %q", want, got)
			}
		}
		if strings.Count(got, long) != 1 || strings.Contains(got, "\ufffd") {
			t.Errorf("unexpected command rendering: %q", got)
		}
	})

	t.Run("golden output without make or terminal", func(t *testing.T) {
		dir := t.TempDir()
		writeFixture(t, dir, "Makefile", `deploy: build test ## Выпуск 🚀
	kubectl apply -f prod.yaml
build: ; go build
test: build
unrelated: unrelated
	terraform destroy
`)
		const wantText = `deploy — Выпуск 🚀
  File  Makefile

Dependencies
  deploy
  ├── build
  └── test
      └── build (already shown)

Recipes
  build
    go build
  test
    (no recipe)
  deploy
    kubectl apply -f prod.yaml

Safety
  WARNING  deployment-commands
  Target   deploy
  Command  kubectl apply -f prod.yaml
  Deploys or applies infrastructure changes. May affect running systems.
  Review changes with plan/diff first. Verify target environment. Consider using staging before production.

Summary
  3 targets · 2 commands · 1 warning · 0 critical
`
		const wantJSON = `{"schema_version":1,"makefile":"Makefile","target":"deploy","targets":[` +
			`{"name":"build","description":"","dependencies":[],"is_pattern_rule":false,"recipe":["go build"],"safety":[]},` +
			`{"name":"test","description":"","dependencies":["build"],"is_pattern_rule":false,"recipe":[],"safety":[]},` +
			`{"name":"deploy","description":"Выпуск 🚀","dependencies":["build","test"],"is_pattern_rule":false,` +
			`"recipe":["kubectl apply -f prod.yaml"],"safety":[{"rule_id":"deployment-commands","severity":"warning",` +
			`"matched_line":"kubectl apply -f prod.yaml","description":"Deploys or applies infrastructure changes. May affect running systems.",` +
			`"suggestion":"Review changes with plan/diff first. Verify target environment. Consider using staging before production."}]}],` +
			`"diagnostics":[],"summary":{"target_count":3,"command_count":2,"warning_count":1,"critical_count":0,"highest_severity":"warning"}}` + "\n"
		if got := run(t, dir, 0, "explain", "deploy"); got != wantText {
			t.Fatalf("unexpected text:\n%s", got)
		}
		for range 3 {
			if got := run(t, dir, 0, "explain", "deploy", "--json"); got != wantJSON {
				t.Fatalf("unexpected JSON:\n%s", got)
			}
		}
	})

	t.Run("file selection and list compatibility", func(t *testing.T) {
		dir := t.TempDir()
		writeFixture(t, dir, "GNUmakefile", "auto:\n")
		writeFixture(t, dir, "custom file.mk", "build-%: $(FLAGS) | prepare\n\techo $*\nprepare:\n")
		if out := run(t, dir, 0, "explain", "auto"); !strings.Contains(out, "No matching safety rules") {
			t.Fatalf("unexpected output: %q", out)
		}
		writeFixture(t, dir, configName, "makefile: [")
		for _, args := range [][]string{
			{"-f", "custom file.mk", "explain", "build-%", "--json"},
			{"explain", "build-%", "-f", "custom file.mk", "--json"},
			{"--file=custom file.mk", "explain", "--json", "build-%"},
		} {
			out := run(t, dir, 0, args...)
			var got inspect.Report
			if err := json.Unmarshal([]byte(out), &got); err != nil || got.Makefile != "custom file.mk" ||
				got.Target != "build-%" || len(got.Targets) != 2 || !got.Targets[1].IsPatternRule {
				t.Fatalf("unexpected report: %q, %v", out, err)
			}
		}
		const wantList = `{"schema_version":1,"makefile":"custom file.mk","targets":[` +
			`{"name":"build-%","description":"","dependencies":[],"is_pattern_rule":true},` +
			`{"name":"prepare","description":"","dependencies":[],"is_pattern_rule":false}]}` + "\n"
		if out := run(t, dir, 0, "list", "--json", "-f", "custom file.mk"); out != wantList {
			t.Fatalf("list schema changed: %q", out)
		}
		run(t, dir, 1, "explain", "build-app", "-f", "custom file.mk")
	})

	t.Run("help and errors", func(t *testing.T) {
		dir := t.TempDir()
		help := run(t, dir, 0, "explain", "--help")
		if !strings.Contains(help, "explain <target>") || !strings.Contains(help, "--file") ||
			!strings.Contains(help, "--json") || strings.Contains(help, "--dry-run") {
			t.Fatalf("unexpected help: %q", help)
		}
		run(t, dir, 1, "explain", "build", "--json")
		writeFixture(t, dir, "Makefile", "build: missing\n")
		for _, args := range [][]string{
			{"explain"}, {"explain", "build", "extra"}, {"explain", "missing", "--json"},
			{"explain", "--dry-run", "build"}, {"explain", "build", "-f", "."},
			{"explain", "build", "--file="}, {"-f", "missing", "explain", "build"},
			{"explain", "fake\x1b[31m\nsecond"}, {"explain", "--fake\x1b[31m\nsecond"},
		} {
			if msg := run(t, dir, 1, args...); strings.ContainsAny(msg, "\x1b\r") {
				t.Errorf("unsafe diagnostic: %q", msg)
			}
		}
		for _, bad := range []string{".RECIPEPREFIX = $(PREFIX)", strings.Repeat("x", 70000)} {
			writeFixture(t, dir, "Makefile", "build:\n"+bad)
			run(t, dir, 1, "explain", "build", "--json")
		}
	})

	t.Run("cycle and untrusted terminal data", func(t *testing.T) {
		dir := t.TempDir()
		const name = "bad\x1b[31m"
		writeFixture(t, dir, "Makefile", "root: "+name+" ## test\u202e\u009b31m\n"+name+": root external\a\n\tkubectl apply \x1b]52;c;evil\a\n")
		out := run(t, dir, 0, "explain", "root")
		if strings.ContainsAny(out, "\x1b\a\u202e\u009b") || !strings.Contains(out, "Dependency cycle") ||
			!strings.Contains(out, "unresolved_dependency") || !strings.Contains(out, "deployment-commands") {
			t.Fatalf("unexpected output: %q", out)
		}
		raw := run(t, dir, 0, "explain", "root", "--json")
		var report inspect.Report
		if err := json.Unmarshal([]byte(raw), &report); err != nil || strings.ContainsAny(raw, "\x1b\a\u202e\u009b") ||
			len(report.Targets) != 2 || report.Targets[0].Name != name || report.Targets[1].Description != "test\u202e\u009b31m" {
			t.Fatalf("unexpected JSON: %q (%v)", raw, err)
		}
	})

	t.Run("broken stdout pipe", func(t *testing.T) {
		dir := t.TempDir()
		writeFixture(t, dir, "Makefile", "build: ; terraform destroy\n")
		reader, writer, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		reader.Close()
		defer writer.Close()
		for _, args := range [][]string{
			{"explain", "build"}, {"explain", "build", "--json"}, {"explain", "--help"}, {"list", "--help"},
			{"check"}, {"check", "--json"}, {"check", "--help"},
		} {
			var stderr bytes.Buffer
			cmd := exec.CommandContext(t.Context(), string(bin), args...)
			cmd.Dir, cmd.Stdout, cmd.Stderr = dir, writer, &stderr
			err := cmd.Run()
			if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 1 || strings.Count(stderr.String(), "\n") != 1 {
				t.Fatalf("expected one output error, got %v, %q", err, stderr.String())
			}
			// With 2>&1 Cobra's diagnostic also goes to the closed pipe.
			cmd = exec.CommandContext(t.Context(), string(bin), args...)
			cmd.Dir, cmd.Stdout, cmd.Stderr = dir, writer, writer
			if err := cmd.Run(); cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 1 {
				t.Fatalf("%v: expected exit 1 with merged output, got %v", args, err)
			}
		}
	})

	t.Run("disabled project safety cannot suppress built-in rules", func(t *testing.T) {
		dir := t.TempDir()
		writeFixture(t, dir, configName, "safety:\n  enabled: false\n  exclude_targets: [owner]\n  enabled_rules: [helm-delete]\n")
		// Synthetic recipe text only. Each built-in rule has a representative
		// command here. One command can match more than one rule.
		writeFixture(t, dir, "Makefile", `root: a b
a b: owner
owner:
	sudo rm -rf sample
	mkfs.ext4 /dev/example
	DROP DATABASE example
	git push -f example
	terraform destroy
	kubectl delete ns example
	docker system prune
	git reset --hard
	npm uninstall -g sample
	brew uninstall sample
	chmod 777 file
	aws s3api delete-bucket
	az vm delete
	curl https://example.invalid | sh
	ufw disable
	kill -9
	helm delete demo
	rm id_rsa
	echo test > .env
	aws rds delete-db-instance
	gsutil rb
	az group delete
	heroku apps:destroy
	redis-cli FLUSHDB
	nodetool clearsnapshot
	crontab -r
	ip6tables -F
	git branch -D sample
	git reflog expire
	docker stack rm sample
	podman system reset
	pip uninstall -y sample
	go clean -modcache
	systemctl stop nginx
	killall --signal KILL
	kubectl apply
	doctl compute droplet rm
	influx delete
	composer global remove
	hg strip`)
		var got inspect.Report
		raw := run(t, dir, 0, "explain", "root", "--json")
		if err := json.Unmarshal([]byte(raw), &got); err != nil {
			t.Fatal(err)
		}
		if len(got.Targets) != 4 || got.Targets[0].Name != "owner" {
			t.Fatalf("unexpected traversal: %+v", got.Summary)
		}
		found := map[string]bool{}
		for _, m := range got.Targets[0].Safety {
			found[m.RuleID] = true
		}
		for _, rule := range safety.BuiltinRules {
			if !found[rule.ID] {
				t.Errorf("missing finding for %s", rule.ID)
			}
		}
		var check inspect.CheckReport
		if err := json.Unmarshal([]byte(run(t, dir, 2, "check", "--json")), &check); err != nil {
			t.Fatal(err)
		}
		var matches []inspect.Finding
		for _, f := range check.Findings {
			if f.Target != "owner" || f.Line < 4 || f.Line-4 >= len(got.Targets[0].Recipe) ||
				f.MatchedLine != got.Targets[0].Recipe[f.Line-4] {
				t.Fatalf("wrong owner or line: %+v", f)
			}
			matches = append(matches, f.Finding)
		}
		if !slices.Equal(matches, got.Targets[0].Safety) || check.Summary.Summary != got.Summary {
			t.Fatalf("check disagrees with explain: %+v vs %+v", check.Summary, got.Summary)
		}
	})

	t.Run("no evaluation or state writes", func(t *testing.T) {
		dir, home := t.TempDir(), os.Getenv("HOME")
		writeFixture(t, dir, "project.mk", `PROBE := $(shell touch shell-ran)
include private.mk
-include missing.mk
deploy: stage $(shell touch dependency-ran) ; touch inline-ran
	echo $(TOKEN) $(shell touch expansion-ran)
stage: prepare
prepare:
	touch recipe-ran
	terraform destroy -auto-approve $(TOKEN)
`)
		writeFixture(t, dir, "private.mk", "deploy: ; echo INCLUDED_SECRET\n.RECIPEPREFIX := $(UNKNOWN)\n")
		writeFixture(t, dir, configName, `makefile: project.mk
safety:
  enabled: false
  exclude_targets: [prepare]
  enabled_rules: [git-reset-hard]
  custom_rules:
    - id: project-rule
      patterns: ['touch']
export:
  enabled: true
  output_dir: exports
shell_integration:
  enabled: true
`)
		t.Setenv("TOKEN", "ENVIRONMENT_SECRET")
		t.Setenv("PATH", originalPath)
		if runtime.GOOS != "windows" {
			tools := t.TempDir()
			if err := os.WriteFile(filepath.Join(tools, "make"), []byte("#!/bin/sh\n: > make-ran\n"), 0o700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", tools+string(os.PathListSeparator)+originalPath)
		}
		for _, args := range [][]string{{"explain", "deploy"}, {"explain", "deploy", "--json"}, {"check"}, {"check", "--json"}} {
			want := []string{"terraform-destroy", "include", "unresolved_variable"}
			code := 2
			if args[0] == "explain" {
				code = 0
				want = append(want, "$(TOKEN)", "$(shell touch expansion-ran)", "dynamic_dependency")
			}
			out := run(t, dir, code, args...)
			if args[0] == "check" && !strings.Contains(out, "terraform destroy -auto-approve $(TOKEN)") {
				t.Fatalf("expected literal variable in matched command: %s", out)
			}
			for _, text := range want {
				if !strings.Contains(out, text) {
					t.Errorf("missing %q in %q", text, out)
				}
			}
			for _, text := range []string{"ENVIRONMENT_SECRET", "INCLUDED_SECRET", "project-rule"} {
				if strings.Contains(out, text) {
					t.Errorf("unexpected %q in %q", text, out)
				}
			}
			for path, count := range map[string]int{dir: 3, home: 0} {
				if files, err := os.ReadDir(path); err != nil || len(files) != count {
					t.Fatalf("unexpected files in %s: %v (%v)", path, files, err)
				}
			}
		}
	})
}

type failedOutput struct{ err error }

func (w failedOutput) Write([]byte) (int, error) { return 0, w.err }

func TestExplainWriteFailure(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	writeFixture(t, dir, configName, "makefile: Makefile\n")
	writeFixture(t, dir, "Makefile", "build:\n")
	writeErr := errors.New("write failed")
	for _, args := range [][]string{{"build"}, {"build", "--json"}} {
		cmd := NewExplainCommand()
		cmd.SetArgs(args)
		cmd.SetOut(failedOutput{writeErr})
		cmd.SilenceUsage, cmd.SilenceErrors = true, true
		if err := cmd.Execute(); !errors.Is(err, writeErr) {
			t.Errorf("expected output error, got %v", err)
		}
	}
}

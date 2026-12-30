package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

func writeFixture(t *testing.T, dir, name, contents string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
}

type cliBinary string

func buildCLIBinary(t *testing.T, buildFlags ...string) cliBinary {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "lazymake.exe")
	args := append([]string{"build", "-o", bin}, buildFlags...)
	build := exec.Command("go", append(args, "../../cmd/lazymake")...)
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building lazymake: %v\n%s", err, out)
	}

	// No terminal, user config or tools on PATH unless a test supplies them.
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("XDG_CACHE_HOME", home)
	return cliBinary(bin)
}

func (bin cliBinary) run(t *testing.T, dir string, wantCode int, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, string(bin), args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != wantCode {
		t.Fatalf("%v: want exit %d, got %v\nstdout: %s\nstderr: %s", args, wantCode, err, stdout.String(), stderr.String())
	}
	if wantCode == 0 || wantCode == 2 {
		if stderr.Len() != 0 {
			t.Fatalf("unexpected stderr: %q", stderr.String())
		}
		return stdout.String()
	}
	if stdout.Len() != 0 || stderr.Len() == 0 || strings.Count(stderr.String(), "\n") != 1 {
		t.Fatalf("expected a single diagnostic, got stdout %q, stderr %q", stdout.String(), stderr.String())
	}
	return stderr.String()
}

func TestVersionCLI(t *testing.T) {
	bin := buildCLIBinary(t, "-ldflags", "-X github.com/rshelekhov/lazymake/version.Version=1.2.3-test")
	const want = "lazymake version 1.2.3-test\n"
	t.Run("clean output on a terminal", func(t *testing.T) {
		got := runOnTTY(t, string(bin), "--version")
		if strings.ReplaceAll(string(got), "\r\n", "\n") != want {
			t.Fatalf("unexpected terminal output: %q", got)
		}
	})
	dir := t.TempDir()
	writeFixture(t, dir, configName, "invalid: [")
	t.Setenv("PATH", t.TempDir())
	for _, flag := range []string{"--version", "-v"} {
		if got := bin.run(t, dir, 0, flag); got != want {
			t.Errorf("%s: got %q, want %q", flag, got, want)
		}
	}
}

func TestListCLI(t *testing.T) {
	bin := buildCLIBinary(t)
	run := bin.run
	home := os.Getenv("HOME")
	t.Run("clean JSON on a terminal", func(t *testing.T) {
		testJSONOnTTY(t, string(bin), "list")
	})
	originalPath := os.Getenv("PATH")
	t.Setenv("PATH", t.TempDir())

	t.Run("static targets without make", func(t *testing.T) {
		dir := t.TempDir()
		writeFixture(t, dir, "Makefile", `.PHONY: test clean
# Привет "Go" \ <CI> & 🛠
test clean: generate build $(EXTRA) | tools
	@echo secret
## Ignored
build-%: %.go ## Build for a platform
generate:
`)
		got := run(t, dir, 0, "list", "--json")
		if again := run(t, dir, 0, "list", "--json"); again != got {
			t.Fatalf("output changed between runs: %q vs %q", got, again)
		}
		var result listOutput
		if err := json.Unmarshal([]byte(got), &result); err != nil {
			t.Fatalf("invalid stdout: %v\n%q", err, got)
		}
		want := listOutput{SchemaVersion: 1, Makefile: "Makefile", Targets: []listTarget{
			{Name: "test", Description: `Привет "Go" \ <CI> & 🛠`, Dependencies: []string{"generate", "build"}},
			{Name: "clean", Description: `Привет "Go" \ <CI> & 🛠`, Dependencies: []string{"generate", "build"}},
			{Name: "build-%", Description: "Build for a platform", Dependencies: []string{}, IsPatternRule: true},
			{Name: "generate", Dependencies: []string{}},
		}}
		if !reflect.DeepEqual(result, want) {
			t.Fatalf("unexpected targets: %s", got)
		}
	})

	t.Run("recipe contents stay out of public fields", func(t *testing.T) {
		dir := t.TempDir()
		writeFixture(t, dir, "Makefile", `build: foo\#bar ; @echo PRIVATE_INLINE
first:
	@echo \
PRIVATE_HEADER: PRIVATE_VALUE
second: ; @echo \
PRIVATE_COMMAND: PRIVATE_ARGUMENT
.RECIPEPREFIX := >
third:
>@echo PRIVATE_NAME: PRIVATE_SECRET # PRIVATE_COMMENT
.RECIPEPREFIX =
fourth:
	@echo PRIVATE_TAB: PRIVATE_TOKEN
`)
		const wantText = "build\nfirst\nsecond\nthird\nfourth\n"
		if got := run(t, dir, 0, "list"); got != wantText {
			t.Fatalf("unexpected text: %q", got)
		}
		raw := run(t, dir, 0, "list", "--json")
		var got listOutput
		if err := json.Unmarshal([]byte(raw), &got); err != nil {
			t.Fatal(err)
		}
		want := []listTarget{
			{Name: "build", Dependencies: []string{"foo#bar"}},
			{Name: "first", Dependencies: []string{}},
			{Name: "second", Dependencies: []string{}},
			{Name: "third", Dependencies: []string{}},
			{Name: "fourth", Dependencies: []string{}},
		}
		if !reflect.DeepEqual(got.Targets, want) || strings.Contains(raw, "PRIVATE") {
			t.Fatalf("unexpected public fields: %s", raw)
		}
		writeFixture(t, dir, "Makefile", "before:\n.RECIPEPREFIX := $(PREFIX)\nbuild:\n>@echo PRIVATE: data\n")
		for _, args := range [][]string{{"list"}, {"list", "--json"}} {
			if msg := run(t, dir, 1, args...); strings.Contains(msg, "PRIVATE") {
				t.Fatalf("unexpected recipe in diagnostic: %q", msg)
			}
		}
	})

	t.Run("config and file precedence", func(t *testing.T) {
		dir := t.TempDir()
		writeFixture(t, dir, "GNUmakefile", "auto:\n")
		writeFixture(t, dir, "global.mk", "global:\n")
		writeFixture(t, dir, "project.mk", "project:\n")
		writeFixture(t, dir, "custom file.mk", "custom: # Custom file\n")
		if got := run(t, dir, 0, "list"); got != "auto\n" {
			t.Fatalf("auto discovery: %q", got)
		}
		global := t.TempDir()
		t.Setenv("HOME", global)
		t.Setenv("USERPROFILE", global)
		writeFixture(t, global, ".lazymake.yaml", "makefile: global.mk\n")
		if got := run(t, dir, 0, "list"); got != "global\n" {
			t.Fatalf("global config: %q", got)
		}
		writeFixture(t, dir, ".lazymake.yaml", "makefile: project.mk\n")
		if got := run(t, dir, 0, "list"); got != "project\n" {
			t.Fatalf("project config: %q", got)
		}
		for _, args := range [][]string{
			{"list", "--json", "-f", "custom file.mk"},
			{"-f", "custom file.mk", "list", "--json"},
			{"list", "--file=custom file.mk", "--json"},
		} {
			got := run(t, dir, 0, args...)
			const want = `{"schema_version":1,"makefile":"custom file.mk","targets":[{"name":"custom","description":"Custom file","dependencies":[],"is_pattern_rule":false}]}` + "\n"
			if got != want {
				t.Fatalf("%v: got %q, want %q", args, got, want)
			}
		}
	})

	t.Run("help empty and errors", func(t *testing.T) {
		dir := t.TempDir()
		help := run(t, dir, 0, "list", "--help")
		if !strings.Contains(help, "--json") || !strings.Contains(help, "--file") || strings.Contains(help, "--dry-run") {
			t.Fatalf("unexpected help: %s", help)
		}
		run(t, dir, 1, "list", "--json")
		writeFixture(t, dir, "Makefile", "")
		if got := run(t, dir, 0, "list", "--json"); got != `{"schema_version":1,"makefile":"Makefile","targets":[]}`+"\n" {
			t.Fatalf("empty Makefile: %q", got)
		}
		if msg := run(t, dir, 1, "list", "--json", "-f", "missing.mk"); !strings.Contains(msg, "missing.mk") {
			t.Fatalf("error missing path: %q", msg)
		}
		run(t, dir, 1, "list", "--json", "-f", ".")
		run(t, dir, 1, "list", "--json", "extra")
		run(t, dir, 1, "list", "--json", "--unknown")
		writeFixture(t, dir, "Makefile", "valid:\n"+strings.Repeat("x", 70*1024))
		run(t, dir, 1, "list", "--json")
	})

	t.Run("no evaluation or state writes", func(t *testing.T) {
		dir := t.TempDir()
		writeFixture(t, dir, "Makefile", `PROBE := $(shell touch shell-ran)
## Build
build: ; touch inline-ran # private
	touch recipe-ran
`)
		writeFixture(t, dir, ".lazymake.yaml", "export:\n  enabled: true\n  output_dir: exports\nshell_integration:\n  enabled: true\n")
		t.Setenv("PATH", originalPath)
		check := func() {
			t.Helper()
			got := run(t, dir, 0, "list", "--json")
			if got != `{"schema_version":1,"makefile":"Makefile","targets":[{"name":"build","description":"Build","dependencies":[],"is_pattern_rule":false}]}`+"\n" {
				t.Fatalf("unexpected JSON: %q", got)
			}
			if got := run(t, dir, 0, "list"); got != "build  Build\n" {
				t.Fatalf("unexpected list: %q", got)
			}
			for path, count := range map[string]int{dir: 2, home: 0} {
				if entries, err := os.ReadDir(path); err != nil || len(entries) != count {
					t.Fatalf("unexpected files in %s: %v (%v)", path, entries, err)
				}
			}
		}
		check()
		// Catch even a quiet make invocation that never evaluates the fixture.
		if runtime.GOOS != "windows" {
			tools := t.TempDir()
			if err := os.WriteFile(filepath.Join(tools, "make"), []byte("#!/bin/sh\n: > make-ran\n"), 0o700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", tools)
			check()
		}
	})
}

func testJSONOnTTY(t *testing.T, bin string, args ...string) {
	t.Helper()
	if out := runOnTTY(t, bin, append(args, "--json")...); !json.Valid(out) {
		t.Fatalf("expected only JSON on a terminal, got %q", out)
	}
}

// Pipes alone cannot expose terminal queries emitted during package initialization.
func runOnTTY(t *testing.T, bin string, args ...string) []byte {
	t.Helper()
	script, err := exec.LookPath("script")
	if err != nil {
		t.Skip("script is unavailable")
	}
	dir := t.TempDir()
	writeFixture(t, dir, "Makefile", "build:\n")
	t.Setenv("CI", "")
	t.Setenv("TERM", "xterm-256color")
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		argv := append([]string{"-q", os.DevNull, bin, "-f", "Makefile"}, args...)
		cmd = exec.CommandContext(ctx, script, argv...)
	case "linux":
		t.Setenv("SHELL", "/bin/sh")
		t.Setenv("LAZYMAKE_TEST_BIN", bin)
		t.Setenv("LAZYMAKE_TEST_ARGS", strings.Join(args, " "))
		cmd = exec.CommandContext(ctx, script, "-qec", `exec "$LAZYMAKE_TEST_BIN" -f Makefile $LAZYMAKE_TEST_ARGS`, os.DevNull)
	default:
		t.Skip("unsupported script syntax")
	}
	cmd.Dir = dir
	// Keep stdin open so script does not echo an EOF character into the output.
	if _, err := cmd.StdinPipe(); err != nil {
		t.Fatal(err)
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("command failed on a terminal: %v, output %q", err, out)
	}
	return out
}

func TestListInputs(t *testing.T) {
	run := buildCLIBinary(t).run
	t.Setenv("PATH", t.TempDir())

	t.Run("explicit file bypasses config and cannot be empty", func(t *testing.T) {
		dir := t.TempDir()
		writeFixture(t, dir, "Makefile", "auto:\n")
		writeFixture(t, dir, ".lazymake.yaml", "makefile: configured.mk\n")
		writeFixture(t, dir, "configured.mk", "configured:\n")
		for _, args := range [][]string{
			{"--file="}, {"-f", ""},
			{"list", "--json", "-f", ""}, {"-f", "", "list", "--json"},
			{"--file=", "list", "--json"}, {"list", "--json", "--file="},
		} {
			if msg := run(t, dir, 1, args...); !strings.Contains(msg, "--file") {
				t.Fatalf("unexpected error: %q", msg)
			}
		}
		writeFixture(t, dir, ".lazymake.yaml", "makefile: [")
		run(t, dir, 1, "list", "--json")
		if got := run(t, dir, 0, "list", "-f", "Makefile"); got != "auto\n" {
			t.Fatalf("explicit file: %q", got)
		}
		writeFixture(t, dir, ".lazymake.yaml", "makefile: \"\"\n")
		if got := run(t, dir, 0, "list"); got != "auto\n" {
			t.Fatalf("empty config setting: %q", got)
		}
	})

	t.Run("config is bounded and paths cannot inject diagnostics", func(t *testing.T) {
		dir := t.TempDir()
		writeFixture(t, dir, "Makefile", "auto:\n")
		writeFixture(t, dir, configName, strings.Repeat("x:\n", 256))
		for _, args := range [][]string{{"list"}, {"explain", "auto"}, {"check", "--json"}} {
			if msg := run(t, dir, 1, args...); !strings.Contains(msg, "invalid .lazymake.yaml") {
				t.Errorf("wrong error for %v: %q", args, msg)
			}
			run(t, dir, 0, append(args, "-f", "Makefile")...)
		}
		writeFixture(t, dir, ".lazymake.yaml", "#"+strings.Repeat("x", maxConfigBytes))
		run(t, dir, 1, "list")
		writeFixture(t, dir, ".lazymake.yaml", `makefile: "fake\x1b[31mRED\nFAKE-ERROR\a\r"`)
		for _, args := range [][]string{{"list"}, {"list", "--json"}, {"list", "--json", "-f", "missing\x1b[31m\nsecond"},
			{"explain", "auto"}, {"explain", "auto", "--json", "-f", "missing\x1b[31m\nsecond"}} {
			msg := run(t, dir, 1, args...)
			if strings.ContainsAny(msg, "\x1b\a\r") {
				t.Fatalf("unsafe diagnostic %q", msg)
			}
		}
	})

	t.Run("outside paths require explicit selection", func(t *testing.T) {
		parent := t.TempDir()
		dir := filepath.Join(parent, "repo")
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		outside := filepath.Join(parent, "outside.mk")
		writeFixture(t, parent, "outside.mk", "token: PRIVATE_MARKER # PRIVATE_MARKER\n")
		for _, path := range []string{"../outside.mk", outside} {
			writeFixture(t, dir, ".lazymake.yaml", "makefile: "+path+"\n")
			for _, args := range [][]string{{"list"}, {"list", "--json"}} {
				if msg := run(t, dir, 1, args...); strings.Contains(msg, "PRIVATE_MARKER") {
					t.Fatalf("file contents leaked: %q", msg)
				}
			}
			if got := run(t, dir, 0, "list", "--json", "-f", path); !strings.Contains(got, "PRIVATE_MARKER") {
				t.Fatalf("explicit selection failed: %s", got)
			}
		}
	})

	t.Run("project symlinks", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("symlinks may require elevated privileges")
		}
		parent := t.TempDir()
		dir := filepath.Join(parent, "repo")
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		writeFixture(t, parent, "outside", "token: PRIVATE_MARKER\n")
		writeFixture(t, dir, "internal.mk", "inside:\n")
		link := func(name, dest string) {
			t.Helper()
			if err := os.Symlink(dest, filepath.Join(dir, name)); err != nil {
				t.Fatal(err)
			}
		}
		link("Makefile", "internal.mk")
		link("GNUmakefile", "absent.mk")
		if got := run(t, dir, 0, "list"); got != "inside\n" {
			t.Fatalf("internal link or fallback failed: %q", got)
		}
		if err := os.Remove(filepath.Join(dir, "GNUmakefile")); err != nil {
			t.Fatal(err)
		}
		link("GNUmakefile", "../outside")
		link("up", "..")
		alias := filepath.Join(parent, "alias")
		if err := os.Symlink(dir, alias); err != nil {
			t.Fatal(err)
		}
		externalLink := filepath.Join(parent, "outside-link")
		if err := os.Symlink("outside", externalLink); err != nil {
			t.Fatal(err)
		}
		for _, args := range [][]string{
			{"list", "--json"}, {"list", "-f", "GNUmakefile"},
			{"list", "--json", "-f", filepath.Join(dir, "GNUmakefile")},
			{"list", "--json", "-f", "up/outside"},
			{"explain", "token", "--json"}, {"explain", "token", "-f", "GNUmakefile"},
			{"-f", "up/outside", "explain", "token"},
			{"explain", "token", "-f", "../repo/GNUmakefile"},
			{"list", "-f", "../repo/up/outside"},
			{"explain", "token", "-f", filepath.Join(alias, "GNUmakefile")},
			{"list", "-f", filepath.Join(alias, "up", "outside")},
			{"explain", "token", "-f", externalLink},
			{"check", "--json"}, {"check", "-f", "GNUmakefile"},
			{"-f", "up/outside", "check"}, {"check", "-f", externalLink},
			{"list", "-f", externalLink},
		} {
			if msg := run(t, dir, 1, args...); strings.Contains(msg, "PRIVATE_MARKER") {
				t.Fatalf("file contents leaked: %q", msg)
			}
		}
		link(configName, "../outside")
		if msg := run(t, dir, 1, "list"); !strings.Contains(msg, configName) {
			t.Fatalf("expected rejection of external configuration: %q", msg)
		}
	})
}

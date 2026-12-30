package inspect

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/rshelekhov/lazymake/internal/makefile"
)

func analyzeFixture(t *testing.T, root, contents string) Report {
	t.Helper()
	source, err := makefile.InspectReader(strings.NewReader(contents))
	if err != nil {
		t.Fatal(err)
	}
	got, err := Analyze("./Makefile", root, source)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestAnalyzeReachableRisks(t *testing.T) {
	got := analyzeFixture(t, "deploy", `deploy: build test ## Deploy
	kubectl apply -f production.yaml
build test: prepare
prepare: | clean
	terraform destroy -auto-approve
clean: ; docker system prune -a
unrelated: unrelated $(DEPS)
	git push -f
`)
	want := Summary{TargetCount: 5, CommandCount: 3, WarningCount: 1, CriticalCount: 1, HighestSeverity: "critical"}
	if got.Summary != want || len(got.Diagnostics) != 0 || len(got.Targets) != 5 {
		t.Fatalf("unexpected report: %+v", got)
	}
	for i, name := range []string{"clean", "prepare", "build", "test", "deploy"} {
		if got.Targets[i].Name != name {
			t.Fatalf("target %d = %q, want %q", i, got.Targets[i].Name, name)
		}
	}
	for _, tt := range []struct {
		index          int
		rule, severity string
	}{
		{0, "docker-system-prune", "info"},
		{1, "terraform-destroy", "critical"},
		{4, "deployment-commands", "warning"},
	} {
		target := got.Targets[tt.index]
		if len(target.Safety) != 1 {
			t.Fatalf("expected one match for %+v", target)
		}
		m := target.Safety[0]
		if m.Severity != tt.severity || m.RuleID != tt.rule || m.Description == "" ||
			m.Suggestion == "" || m.MatchedLine != target.Recipe[0] {
			t.Errorf("%s: unexpected match %+v", target.Name, m)
		}
	}
}

func TestRepeatedDeclarations(t *testing.T) {
	got := analyzeFixture(t, "start", `start: first
first other: a ; terraform destroy -i
first: b a ## More
	terraform \
	destroy -auto-approve
a:
b:
unrelated:
unrelated:
`)
	if len(got.Targets) != 4 || len(got.Diagnostics) != 1 ||
		got.Diagnostics[0].Code != "repeated_target" || got.Diagnostics[0].Target != "first" {
		t.Fatalf("unexpected report: %+v", got)
	}
	first := got.Targets[2]
	if first.Name != "first" || first.Description != "More" ||
		!slices.Equal(first.Dependencies, []string{"a", "b"}) ||
		!slices.Equal(first.Recipe, []string{"terraform destroy -i", "terraform \\\ndestroy -auto-approve"}) {
		t.Fatalf("lost declaration details: %+v", first)
	}
	if len(first.Safety) != 2 || first.Safety[1].MatchedLine != first.Recipe[1] ||
		got.Summary.WarningCount != 1 || got.Summary.CriticalCount != 1 || got.Summary.HighestSeverity != "critical" {
		t.Fatalf("expected both contexts: %+v", got)
	}
}

func TestIncompleteAnalysis(t *testing.T) {
	got := analyzeFixture(t, "build-%", `include optional.mk
-include missing.mk
$(eval $(GENERATED))
ifdef DEBUG
build-%: src/input.c generated foo$(X) $(EXTRA) %.o | out/stamp.txt
	$(CC) $< -o $@
endif
out/stamp.txt: ; touch $@
other: unknown
`)
	if len(got.Targets) != 2 || got.Targets[0].Name != "out/stamp.txt" || !got.Targets[1].IsPatternRule ||
		!slices.Equal(got.Targets[1].Dependencies, []string{"src/input.c", "generated", "out/stamp.txt"}) {
		t.Fatalf("unexpected targets: %+v", got.Targets)
	}
	var codes []string
	for _, d := range got.Diagnostics {
		codes = append(codes, d.Code+"/"+d.Target)
	}
	want := []string{"include/", "conditional/", "dynamic_rule/", "unresolved_variable/out/stamp.txt",
		"dynamic_dependency/build-%", "dynamic_dependency/build-%", "dynamic_dependency/build-%",
		"unresolved_dependency/build-%", "unresolved_dependency/build-%", "unresolved_variable/build-%"}
	if !slices.Equal(codes, want) || !strings.Contains(got.Diagnostics[4].Message, "foo$(X)") {
		t.Errorf("unexpected diagnostics: %+v", got.Diagnostics)
	}
}

func TestAnalyzeCycles(t *testing.T) {
	for _, tt := range []struct{ input, path string }{
		{"root: a\na: b\nb: a\n", "a -> b -> a"},
		{"root: root\n", "root -> root"},
	} {
		got := analyzeFixture(t, "root", tt.input+"\tterraform destroy\n")
		if len(got.Diagnostics) != 1 || got.Diagnostics[0].Code != "cycle" ||
			!strings.Contains(got.Diagnostics[0].Message, tt.path) || got.Summary.CriticalCount != 1 {
			t.Errorf("cycle %s: %+v", tt.path, got)
		}
	}
}

func TestAnalyzeHighestSeverity(t *testing.T) {
	for _, tt := range []struct{ name, command, highest string }{
		{"lint", "go vet ./...", "none"},
		{"clean", "docker system prune", "info"},
		{"test", "terraform destroy", "warning"},
		{"clean", "influx bucket delete -i ID", "critical"},
	} {
		got := analyzeFixture(t, tt.name, tt.name+": ; "+tt.command)
		if got.Summary.HighestSeverity != tt.highest {
			t.Errorf("%s: %+v", tt.command, got.Summary)
		}
	}
}

func TestReachableCriticalCommands(t *testing.T) {
	for _, input := range []string{
		"root: stage\nstage:\n.stamp stage: risk\nrisk: ; terraform destroy",
		"root: stage\nstage:\nstage\\\n : risk\nrisk: ; terraform destroy",
		"root: stage\nstage:\nx stage&: ; terraform destroy",
		"root: stage\nstage:\n./stage: ; terraform destroy",
		"\ufeffstage: ; terraform destroy\nroot: stage\nstage:",
		"root: stage\nstage stage: ; terraform destroy",
		"override .RECIPEPREFIX := >\n.RECIPEPREFIX := +\nroot: stage\nstage: prep\nprep:\n>terraform destroy",
		"root: stage\nstage:\n\tgrep -i ok file && \\\n\tterraform destroy -auto-approve",
		"root: stage\nstage: ; echo --interactive && terraform destroy",
		"root: stage\nstage:\nstage: risk file=ok\nrisk: ; terraform destroy",
		"root: stage\u00a0\nstage\u00a0: ; terraform destroy",
		"root: stage\\ \nstage\\ : ; terraform destroy",
	} {
		got := analyzeFixture(t, "./root", input)
		if got.Target != "root" || got.Summary.HighestSeverity != "critical" ||
			got.Summary.CriticalCount != 1 || got.Summary.CommandCount != 1 {
			t.Errorf("lost or duplicated risk in %q: %+v", input, got)
		}
	}
}

func TestMissingAnalysisWarnings(t *testing.T) {
	for _, tt := range []struct{ input, code string }{
		{"X := $(eval stage: risk)", "dynamic_rule"},
		{"X := ${eval stage: risk}", "dynamic_rule"},
		{"stage: .EXTRA_PREREQS = risk", "extra_prereqs"},
		{"stage:.EXTRA_PREREQS=risk", "extra_prereqs"},
		{"%.o: ; terraform destroy", "implicit_rule"},
		{"include\\\n hidden.mk", "include"},
	} {
		got := analyzeFixture(t, "root", "root: stage app.o\nstage:\napp.o:\nrisk: ; terraform destroy\n"+tt.input+"\n")
		if len(got.Diagnostics) != 1 || got.Diagnostics[0].Code != tt.code {
			t.Errorf("expected %s for %q, got %+v", tt.code, tt.input, got.Diagnostics)
		}
	}
}

func TestAnalysisLimits(t *testing.T) {
	for _, tt := range []struct{ name, input, reason string }{
		{"cycles", "root: n0\n" + names("n", 64) + ": " + names("n", 64), "cycle"},
		{"missing", "root: " + names("n", 80) + "\n" + names("n", 80) + ": " + names("m", 80), "diagnostic"},
		{"edges", "root: " + names("n", 350) + "\n" + names("n", 350) + ": " + names("m", 350), "prerequisite"},
		{"commands", "root: " + names("n", 150) + "\n" + names("n", 150) + ":\n" + strings.Repeat("\techo ok\n", 150), "recipe"},
		{"shared text", "root: " + names("n", 200) + "\n" + names("n", 200) + ": ## " + strings.Repeat("x", 50000), "text"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			src, err := makefile.InspectReader(strings.NewReader(tt.input))
			if err != nil {
				t.Fatal(err)
			}
			report, err := Analyze("Makefile", "root", src)
			if err == nil || !strings.Contains(err.Error(), tt.reason) || report.SchemaVersion != 0 {
				t.Fatalf("expected %s limit without a partial report, got %v", tt.reason, err)
			}
		})
	}
}

func names(prefix string, count int) string {
	var b strings.Builder
	for i := range count {
		fmt.Fprintf(&b, "%s%d ", prefix, i)
	}
	return b.String()
}

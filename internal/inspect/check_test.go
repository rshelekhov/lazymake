package inspect

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/rshelekhov/lazymake/internal/makefile"
)

func checkSource(t *testing.T, input string) makefile.Inspection {
	t.Helper()
	src, err := makefile.InspectReader(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	return src
}

func TestCheckSourceOrderAndLocations(t *testing.T) {
	const input = `.PHONY: all
all: a b
a b: shared
shared: ; git reset --hard
# No path from all to the remaining recipes
%.out: %.in ; terraform apply -destroy
deploy test deploy &: src
	terraform \
	destroy

# another command
	git reset --hard
shared: ; git reset --hard
.RECIPEPREFIX := >
clean other &:: \
 deps ; docker system prune
>influx bucket \
>delete -i ID
.hidden:
>terraform destroy`
	src := checkSource(t, "\ufeff"+strings.ReplaceAll(input, "\n", "\r\n"))
	got, err := Check("./Makefile", src, "critical")
	if err != nil {
		t.Fatal(err)
	}
	var matches []string
	for _, f := range got.Findings {
		matches = append(matches, fmt.Sprintf("%d %s %s %s", f.Line, f.Target, f.RuleID, f.Severity))
	}
	want := []string{
		"4 shared git-reset-hard warning",
		"6 %.out terraform-destroy critical",
		"6 %.out deployment-commands warning",
		"8 deploy terraform-destroy critical",
		"8 test terraform-destroy warning",
		"12 deploy git-reset-hard warning",
		"12 test git-reset-hard warning",
		"13 shared git-reset-hard warning",
		"15 clean docker-system-prune info",
		"15 other docker-system-prune warning",
		"17 clean influxdb-delete critical",
		"17 other influxdb-delete critical",
		"20 .hidden terraform-destroy critical",
	}
	if !slices.Equal(matches, want) {
		t.Fatalf("findings in source order:\n%s", strings.Join(matches, "\n"))
	}
	if got.Passed || got.Summary.TargetCount != 10 || got.Summary.CommandCount != 12 ||
		got.Summary.FindingCount != 13 || got.Summary.InfoCount != 1 || got.Summary.WarningCount != 7 ||
		got.Summary.CriticalCount != 5 || got.Summary.HighestSeverity != "critical" {
		t.Fatalf("wrong counts: %+v", got.Summary)
	}
	if got.Findings[3].MatchedLine != "terraform \\\ndestroy" || got.Findings[10].MatchedLine != "influx bucket \\\ndelete -i ID" {
		t.Fatalf("lost original continuation: %+v", got.Findings)
	}
	if len(got.Diagnostics) != 1 || got.Diagnostics[0].Code != "repeated_target" || got.Diagnostics[0].Target != "shared" {
		t.Fatalf("unexpected diagnostics: %+v", got.Diagnostics)
	}
}

func TestCheckDiagnostics(t *testing.T) {
	const input = `include base.mk
-include other.mk
sinclude last.mk
ifdef DEBUG
$(eval $(GENERATED))
else
.EXTRA_PREREQS = extra
endif
build: build main.go src/input foo$(EXT) | bin
	$(CC) $< -o $@
build:
	echo $(TOKEN)
build:
	echo $(OTHER)
`
	got, err := Check("Makefile", checkSource(t, input), "warning")
	if err != nil {
		t.Fatal(err)
	}
	var codes []string
	for _, d := range got.Diagnostics {
		codes = append(codes, d.Code+"/"+d.Target)
	}
	want := []string{"include/", "conditional/", "dynamic_rule/", "extra_prereqs/", "unresolved_variable/build", "repeated_target/build"}
	if !got.Passed || len(got.Findings) != 0 || !slices.Equal(codes, want) || got.Summary.CommandCount != 3 {
		t.Fatalf("unexpected report: %+v", got)
	}
}

func TestCheckHiddenFileDeclarations(t *testing.T) {
	for _, rules := range []string{
		".cache/a: dep\n.cache/a: ; terraform destroy\n",
		".cache/a: ; terraform destroy\n.cache/a: dep\n",
	} {
		src := checkSource(t, ".PHONY: all\nall: .cache/a .cache/b\n.cache/b: dep\n"+rules)
		got, err := Check("Makefile", src, "critical")
		if err != nil || got.Passed || got.Summary.TargetCount != 3 || got.Summary.CommandCount != 1 ||
			len(got.Findings) != 1 || got.Findings[0].Target != ".cache/a" ||
			len(got.Diagnostics) != 1 || got.Diagnostics[0].Code != "repeated_target" || got.Diagnostics[0].Target != ".cache/a" {
			t.Fatalf("lost hidden file declaration: %+v, %v", got, err)
		}
	}
}

func TestCheckConditionalCommentBoundary(t *testing.T) {
	for _, gap := range []string{"", " ", "\t"} {
		input := "deploy:\nifdef DEV\n\techo dev\nelse" + gap + "# other\n\tgit reset --hard\nendif" + gap + "# DEV\n\tterraform destroy\n"
		got, err := Check("Makefile", checkSource(t, input), "critical")
		if err != nil || got.Passed || got.Summary.CommandCount != 3 ||
			len(got.Diagnostics) != 1 || got.Diagnostics[0].Code != "conditional" ||
			len(got.Findings) != 2 || got.Findings[0].Line != 5 || got.Findings[1].Line != 7 ||
			got.Findings[1].Target != "deploy" || got.Findings[1].RuleID != "terraform-destroy" {
			t.Fatalf("gap %q: %+v, %v", gap, got, err)
		}
	}
}

func TestCheckThresholds(t *testing.T) {
	for _, tt := range []struct {
		input, highest           string
		info, warnings, critical int
	}{
		{"", "none", 0, 0, 0},
		{"build: ; go build", "none", 0, 0, 0},
		{"clean: ; docker system prune", "info", 1, 0, 0},
		{"deploy: ; terraform destroy -i", "warning", 0, 1, 0},
		{"delete-test: ; doctl compute droplet rm", "critical", 0, 0, 1},
		{"deploy: ; git reset --hard && terraform destroy\nclean: ; docker system prune", "critical", 1, 1, 1},
	} {
		src := checkSource(t, tt.input)
		for policy, failures := range map[string]int{"none": 0, "warning": tt.warnings + tt.critical, "critical": tt.critical} {
			r, err := Check("Makefile", src, policy)
			if err != nil {
				t.Fatal(err)
			}
			s := r.Summary
			if r.FailOn != policy || r.Passed != (failures == 0) || r.ThresholdCount() != failures ||
				s.HighestSeverity != tt.highest || s.InfoCount != tt.info || s.WarningCount != tt.warnings ||
				s.CriticalCount != tt.critical || s.FindingCount != tt.info+tt.warnings+tt.critical ||
				len(r.Findings) != s.FindingCount || r.Findings == nil || r.Diagnostics == nil {
				t.Errorf("input %q, policy %s: %+v", tt.input, policy, r)
			}
		}
	}
}

func TestCheckLimits(t *testing.T) {
	for _, tt := range []struct{ name, input, reason string }{
		{"commands", names("n", 500) + ":\n" + strings.Repeat("\techo ok\n", 41), "recipe"},
		{"shared text", names("n", 200) + ": ; " + strings.Repeat("x", 50000), "text"},
		{"long owner", strings.Repeat("a", 50000) + ":\n" + strings.Repeat("\ttrue\n", 200), "text"},
		{"diagnostics", names("n", maxDiagnostics+1) + ":\n" + names("n", maxDiagnostics+1) + ":\n", "diagnostic"},
		{"match expansion", strings.Repeat("a", 50000) + ":\n" + strings.Repeat("\tinflux delete\n", 90), "safety report"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Check("Makefile", checkSource(t, tt.input), "none")
			if err == nil || !strings.Contains(err.Error(), tt.reason) || got.SchemaVersion != 0 {
				t.Fatalf("expected %s limit and no partial report, got %v", tt.reason, err)
			}
		})
	}
}

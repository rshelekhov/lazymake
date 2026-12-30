package makefile

import (
	"slices"
	"strings"
	"testing"
)

func TestInspectionKeepsSourceDetails(t *testing.T) {
	const input = `build other: a $(call f,1 2) src/main.go \
  %.c | tools ; @echo \
	first
# A comment between commands

	terraform \
	destroy
.RECIPEPREFIX := >
custom:
>echo \
>more
`
	got, err := InspectReader(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Targets) != 3 {
		t.Fatalf("unexpected targets: %+v", got)
	}
	for _, target := range got.Targets[:2] {
		if !slices.Equal(target.Dependencies, []string{"a", "$(call f,1 2)", "src/main.go", "%.c", "tools"}) ||
			!slices.Equal(target.Recipe, []string{"@echo \\\nfirst", "terraform \\\ndestroy"}) {
			t.Errorf("missing source details: %+v", target)
		}
	}
	if len(got.Declarations) != 2 || !slices.Equal(got.Declarations[0].Names, []string{"build", "other"}) ||
		!slices.Equal(got.Declarations[0].Commands, []Command{{1, "@echo \\\nfirst"}, {6, "terraform \\\ndestroy"}}) ||
		!slices.Equal(got.Declarations[1].Commands, []Command{{10, "echo \\\nmore"}}) {
		t.Fatalf("unexpected command locations: %+v", got.Declarations)
	}
	if !slices.Equal(got.Targets[2].Recipe, []string{"echo \\\nmore"}) {
		t.Errorf("custom prefix: %+v", got.Targets[2])
	}

	legacy, err := ParseReader(strings.NewReader(input))
	if err != nil || len(legacy) != 3 || !slices.Equal(legacy[0].Dependencies, []string{"a"}) ||
		!slices.Equal(legacy[0].Recipe, []string{"@echo \\", "first"}) {
		t.Fatalf("list/TUI parsing changed: %+v, %v", legacy, err)
	}
}

func TestInspectionDotRuleLimits(t *testing.T) {
	input := ".PHONY: x\n" + strings.Repeat("x:\n", maxDeclarations)
	src, err := InspectReader(strings.NewReader(input))
	if err != nil || len(src.Declarations) != maxDeclarations {
		t.Fatalf("metadata consumed a declaration: %d, %v", len(src.Declarations), err)
	}
	input += ".hidden: ; terraform destroy\n"
	if _, err := InspectReader(strings.NewReader(input)); err == nil || !strings.Contains(err.Error(), "declaration limit") {
		t.Fatalf("expected a limit for an additional recipe owner, got %v", err)
	}
	graph, err := InspectTargetsReader(strings.NewReader(input))
	if err != nil || len(graph.Targets) != maxDeclarations || graph.Declarations != nil {
		t.Fatalf("graph-only inspection changed: %d, %v", len(graph.Targets), err)
	}
}

func TestInspectionSpecialTargetsAndHiddenFiles(t *testing.T) {
	const input = ".PHONY: all\n.SUFFIXES:\n.cache/a .PHONY .stamp normal .stamp:\n.PHONY .other: ; echo ok\n"
	src, err := InspectReader(strings.NewReader(input))
	if err != nil || len(src.Declarations) != 2 ||
		!slices.Equal(src.Declarations[0].Names, []string{".cache/a", ".stamp", "normal"}) ||
		!slices.Equal(src.Declarations[1].Names, []string{".PHONY", ".other"}) {
		t.Fatalf("unexpected declarations: %+v, %v", src.Declarations, err)
	}
	graph, err := InspectTargetsReader(strings.NewReader(input))
	if err != nil || len(graph.Targets) != 1 || graph.Targets[0].Name != "normal" {
		t.Fatalf("unexpected graph: %+v, %v", graph.Targets, err)
	}

	atLimit := strings.Repeat(".cache/a:\n", maxDeclarations) + ".PHONY: all\n"
	if _, err := InspectReader(strings.NewReader(atLimit)); err != nil {
		t.Fatal(err)
	}
	for _, extra := range []string{".stamp:\n", "normal:\n", "\techo ok\n"} {
		if _, err := InspectReader(strings.NewReader(atLimit + extra)); err == nil || !strings.Contains(err.Error(), "declaration limit") {
			t.Errorf("expected a declaration limit for %q, got %v", extra, err)
		}
	}
}

func TestInspectionStopsAtRemainingBudget(t *testing.T) {
	p := parser{inspection: &Inspection{}, keepDeclarations: true, prefix: "\t", fields: maxSourceFields - 1}
	if err := p.parseLine("root: first"); err != nil {
		t.Fatal(err)
	}
	if err := p.parseLine("\tcommand"); err == nil || len(p.recipe) != 0 || len(p.declaration.Commands) != 0 {
		t.Fatalf("stored a command past the field limit: %+v, %v", p.declaration, err)
	}
	if err := p.parseLine("next: second third"); err == nil || len(p.targets) != 1 || p.fields != maxSourceFields {
		t.Fatalf("stored prerequisites past the field limit: %d fields, %v", p.fields, err)
	}
	p = parser{inspection: &Inspection{}, keepDeclarations: true, prefix: "\t", declared: maxDeclarations - 1}
	if err := p.parseLine(".stamp: ; true"); err != nil {
		t.Fatal(err)
	}
	if err := p.parseLine("a b c:"); err == nil || len(p.targets) != 0 || len(p.declaration.Names) != 0 {
		t.Fatalf("stored names past the declaration limit: %+v, %v", p.declaration.Names, err)
	}
}

func TestInspectionDirectives(t *testing.T) {
	for _, directive := range []string{"include a.mk", "-include b.mk", "sinclude $(MORE)"} {
		source, err := InspectReader(strings.NewReader(directive + "\nbuild:\n"))
		if err != nil || !source.HasIncludes {
			t.Errorf("%s: %+v, %v", directive, source, err)
		}
	}
	source, err := InspectReader(strings.NewReader(`# include private.mk
define BODY
include body.mk
ifdef X
$(eval $(BODY))
endif
endef
include: ; echo include
build:
	include recipe.mk
	ifeq (a,b)
`))
	if err != nil || source.HasIncludes || source.HasConditionals || source.HasDynamicRules {
		t.Fatalf("false directive diagnostic: %+v, %v", source, err)
	}
}

func TestRuleNamesAndPrefixes(t *testing.T) {
	for _, tt := range []struct {
		name, input string
	}{
		{"dot first", ".stamp stage: risk\n\tcommand"},
		{"dot last", "stage .stamp: risk\n\tcommand"},
		{"same name", "stage stage: risk\n\tcommand"},
		{"BOM and relative", "\ufeff./stage: ./risk\n\tcommand"},
		{"continued header", "stage\\\n : risk\n\tcommand"},
		{"override", "override .RECIPEPREFIX := >\n.RECIPEPREFIX := +\nstage: risk\n>command"},
		{"ignored undefine", "override .RECIPEPREFIX := >\nundefine .RECIPEPREFIX\nstage: risk\n>command"},
		{"override again", "override .RECIPEPREFIX := +\noverride .RECIPEPREFIX := >\nstage: risk\n>command"},
		{"override reset", "override .RECIPEPREFIX := +\noverride undefine .RECIPEPREFIX\nstage: risk\n\tcommand"},
		{"prefix before rule", "\t.RECIPEPREFIX := s\nstage: risk\nscommand"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			src, err := InspectReader(strings.NewReader(tt.input))
			if err != nil {
				t.Fatal(err)
			}
			legacy, err := ParseReader(strings.NewReader(tt.input))
			if err != nil {
				t.Fatal(err)
			}
			for _, got := range [][]Target{src.Targets, legacy} {
				if len(got) != 1 || got[0].Name != "stage" ||
					!slices.Equal(got[0].Dependencies, []string{"risk"}) ||
					!slices.Equal(got[0].Recipe, []string{"command"}) {
					t.Fatalf("unexpected declaration: %+v", got)
				}
			}
		})
	}
}

func TestGroupedRulesAndEscapedNames(t *testing.T) {
	for _, sep := range []string{" &:", "&:", " &::", "&::"} {
		input := "a b" + sep + " build\\ target ; echo ok\nbuild\\ target: ; echo run\n"
		src, err := InspectReader(strings.NewReader(input))
		if err != nil || len(src.Targets) != 3 || src.Targets[0].Name != "a" ||
			src.Targets[1].Name != "b" || src.Targets[2].Name != "build target" ||
			!slices.Equal(src.Targets[0].Dependencies, []string{"build target"}) {
			t.Fatalf("%q: %+v, %v", sep, src, err)
		}
	}
}

func TestDirectiveBoundaries(t *testing.T) {
	for _, directive := range []string{"include", "-include", "sinclude"} {
		for _, line := range []string{directive + "\\\n more.mk", "\t" + directive + " more.mk"} {
			src, err := InspectReader(strings.NewReader(line + "\nroot:\n"))
			if err != nil || !src.HasIncludes {
				t.Errorf("missing include for %q: %+v, %v", line, src, err)
			}
		}
	}
	for _, line := range []string{"include  := foo", "include ?= foo", "include   = foo", "ifdef := x", "X := 1 # $(eval ignored)", "include  : ; echo hi"} {
		src, err := InspectReader(strings.NewReader(line + "\nroot:\n"))
		if err != nil || src.HasIncludes || src.HasConditionals || src.HasDynamicRules {
			t.Errorf("false diagnostic for %q: %+v, %v", line, src, err)
		}
	}
	input := "root:\nifeq\\\n (a,b)\n\techo ok\nelse\n\tterraform destroy\nendif\n"
	src, err := InspectReader(strings.NewReader(input))
	if err != nil || !src.HasConditionals || len(src.Targets) != 1 ||
		!slices.Equal(src.Targets[0].Recipe, []string{"echo ok", "terraform destroy"}) {
		t.Fatalf("lost branch: %+v, %v", src, err)
	}
}

func TestDescriptionsAndRecipeBoundaries(t *testing.T) {
	input := ".RECIPEPREFIX := >\nfirst: ; echo hi\n# note\n\n>echo PRIVATE: data\nsecond:\n## note\ninclude extras.mk\nthird:\n"
	src, err := InspectReader(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := ParseReader(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	for _, got := range [][]Target{src.Targets, legacy} {
		if len(got) != 3 || got[1].Description != "" || got[2].Description != "" {
			t.Fatalf("recipe or comment leaked across rules: %+v", got)
		}
	}
}

func TestInspectionInputLimits(t *testing.T) {
	for _, tt := range []struct{ input, reason string }{
		{strings.Repeat("x:\n", maxDeclarations+1), "declaration limit"},
		{"root: x \\\n" + strings.Repeat("x x x x x x x x x x \\\n", maxSourceFields/10), "prerequisite limit"},
		{strings.Repeat("#"+strings.Repeat("a", 1022)+"\n", maxInspectionBytes/1024) + "x", "MiB inspection limit"},
	} {
		if _, err := InspectReader(strings.NewReader(tt.input)); err == nil || !strings.Contains(err.Error(), tt.reason) {
			t.Errorf("expected %q, got %v", tt.reason, err)
		}
	}
}

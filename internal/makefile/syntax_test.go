package makefile

import (
	"slices"
	"strings"
	"testing"
)

func TestRuleBoundaries(t *testing.T) {
	tests := []struct {
		name, input, description string
		deps, recipe             []string
	}{
		{
			name:        "escaped hash before inline recipe",
			input:       "## Publish\nbuild: foo\\#bar ; @echo PRIVATE # hidden\n",
			description: "Publish", deps: []string{"foo#bar"}, recipe: []string{"@echo PRIVATE # hidden"},
		},
		{
			name:        "semicolon inside Make function",
			input:       "build: $(subst ;,_,file) other # description\n\t@echo more\n",
			description: "description", deps: []string{"other"}, recipe: []string{"@echo more"},
		},
		{
			name:  "nested references before inline recipe",
			input: "build: $(call f,$(subst ;,x,a)) ${X:=Y} real | dir ; @echo first\n\t@echo second\n",
			deps:  []string{"real"}, recipe: []string{"@echo first", "@echo second"},
		},
		{
			name:   "continued tab recipe",
			input:  "build:\n\t@echo \\\nAuthorization: PRIVATE\n",
			recipe: []string{"@echo \\", "Authorization: PRIVATE"},
		},
		{
			name:  "continued inline recipe",
			input: "build: dep ; @echo \\\n\tfirst \\\nAuthorization: PRIVATE\n",
			deps:  []string{"dep"}, recipe: []string{"@echo \\", "first \\", "Authorization: PRIVATE"},
		},
		{
			name:  "continued prerequisites before inline recipe",
			input: "build: first \\\n second ; @echo PRIVATE\n",
			deps:  []string{"first", "second"}, recipe: []string{"@echo PRIVATE"},
		},
		{
			name:        "literal prefix",
			input:       ".RECIPEPREFIX := >\nbuild: ## Build\n>@echo TOKEN: PRIVATE # hidden\n",
			description: "Build", recipe: []string{"@echo TOKEN: PRIVATE # hidden"},
		},
		{
			name:        "target-specific value is not a recipe",
			input:       "build: export TOKEN = PRIVATE; suffix # hidden\nbuild: dep # visible\n\t@echo done\n",
			description: "visible", deps: []string{"dep"}, recipe: []string{"@echo done"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseReader(strings.NewReader(tt.input))
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != 1 || got[0].Name != "build" || got[0].Description != tt.description ||
				!slices.Equal(got[0].Dependencies, tt.deps) || !slices.Equal(got[0].Recipe, tt.recipe) {
				t.Fatalf("unexpected parse: %+v", got)
			}
		})
	}
}

func TestAssignmentOperatorsInRuleText(t *testing.T) {
	for _, op := range []string{":=", "+=", "?=", "=", "!="} {
		t.Run(op, func(t *testing.T) {
			assignment := "FOO" + op + "value"
			input := assignment + ":extra\n## Previous\nbuild: dep ## Set " + assignment + "\ntest: ; @echo " + assignment + "\n"
			got, err := ParseReader(strings.NewReader(input))
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != 2 || got[0].Name != "build" || got[0].Description != "Set "+assignment ||
				got[1].Name != "test" || got[1].Description != "" || !slices.Equal(got[1].Recipe, []string{"@echo " + assignment}) {
				t.Fatalf("unexpected parse: %+v", got)
			}
		})
	}
}

func TestDefineModifiersAndEndComments(t *testing.T) {
	for _, directive := range []string{"define X", "override define X", "export define X :=", "override  define\tX"} {
		input := directive + "\nghost: text\n\tendef\ndefine INNER\nhidden: text\nendef # INNER\nendef # X\nbuild:\n"
		got, err := ParseReader(strings.NewReader(input))
		if err != nil || len(got) != 1 || got[0].Name != "build" {
			t.Errorf("%s: got %+v, %v", directive, got, err)
		}
	}
}

func TestRecipePrefixChanges(t *testing.T) {
	input := ".RECIPEPREFIX := >\nbuild:\n>@echo TOKEN: value\nundefine .RECIPEPREFIX\ntest:\n\t@echo OTHER: data\n"
	got, err := ParseReader(strings.NewReader(input))
	if err != nil || len(got) != 2 || !slices.Equal(got[0].Recipe, []string{"@echo TOKEN: value"}) ||
		!slices.Equal(got[1].Recipe, []string{"@echo OTHER: data"}) {
		t.Fatalf("unexpected recipes: %+v, %v", got, err)
	}

	for _, prefix := range []string{
		"ifeq (a,a)\n.RECIPEPREFIX := >\nelse\n.RECIPEPREFIX := <\nendif",
		"define .RECIPEPREFIX\n>\nendef",
		".RECIPEPREFIX = $(PREFIX)",
	} {
		got, err := ParseReader(strings.NewReader("before:\n" + prefix + "\nbuild:\n>@echo TOKEN: value\n"))
		if err == nil || got != nil {
			t.Errorf("ambiguous prefix %q: got %+v, %v", prefix, got, err)
		}
	}
}

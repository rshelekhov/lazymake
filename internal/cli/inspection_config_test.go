package cli

import (
	"fmt"
	"strings"
	"testing"
)

func TestInspectionConfigPath(t *testing.T) {
	for _, tt := range []struct {
		input, want string
	}{
		{"", ""},
		{"# empty\n", ""},
		{"null", ""},
		{"makefile: null\n", ""},
		{"makefile: 'dir/a b.mk'\nsafety: {enabled: false}\n", "dir/a b.mk"},
		{"path: &p custom.mk\nmakefile: *p\n", "custom.mk"},
		{"!!binary bWFrZWZpbGU=: custom.mk\n", "custom.mk"},
		{"key: &name makefile\n*name : custom.mk\n", "custom.mk"},
		{"defaults: &d {makefile: base.mk}\n<<: *d\n", "base.mk"},
		{"<<: [{makefile: first.mk}, {makefile: last.mk}]\n", "first.mk"},
		{"<<: {makefile: base.mk}\nmakefile: own.mk\n", "own.mk"},
		{"<<: {makefile: base.mk}\nmakefile: null\n", ""},
		{"'<<': {makefile: ignored.mk}\n", ""},
	} {
		if got, err := inspectionConfigPath([]byte(tt.input)); err != nil || got != tt.want {
			t.Errorf("%q: got %q, %v, want %q", tt.input, got, err, tt.want)
		}
	}
	for _, bad := range []string{
		"makefile: [", "makefile: [a, b]", "makefile: {a: b}", "makefile: a\nmakefile: b",
		"other: a\nother: b", "<<: {x: 1, x: 2}", "&self {<<: *self}", "bad: &m {x: 1}\nmakefile: *m",
		"!!binary bWFrZWZpbGU=: one.mk\nmakefile: two.mk",
	} {
		if _, err := inspectionConfigPath([]byte(bad)); err != errInvalidConfig {
			t.Errorf("expected invalid config for %q, got %v", bad, err)
		}
	}
}

func TestInspectionConfigKeyBudget(t *testing.T) {
	var distinct strings.Builder
	for i := range 8192 {
		fmt.Fprintf(&distinct, "other%d: x\n", i)
	}
	distinct.WriteString("makefile: last.mk\n")
	if got, err := inspectionConfigPath([]byte(distinct.String())); err != nil || got != "last.mk" {
		t.Fatalf("large mapping: got %q, %v", got, err)
	}
	allocations := func(n int) float64 {
		input := []byte(strings.Repeat("x:\n", n))
		return testing.AllocsPerRun(3, func() {
			if _, err := inspectionConfigPath(input); err != errInvalidConfig {
				t.Fatalf("expected duplicate key error, got %v", err)
			}
		})
	}
	if small, large := allocations(64), allocations(256); large > 6*small {
		t.Errorf("duplicate key allocations grew too fast: %.0f to %.0f", small, large)
	}
}

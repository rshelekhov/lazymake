package graph

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

type testDeps map[string][]string

func (d testDeps) lookup(name string) ([]string, bool, error) {
	children, ok := d[name]
	return children, ok, nil
}

func TestDependencyOrderCycleBudget(t *testing.T) {
	long := strings.Repeat("x", maxPathBytes/2)
	deps := testDeps{long: {long}}
	order, cycles, err := DependencyOrder(long, deps.lookup)
	if err == nil || order != nil || cycles != nil {
		t.Fatal("expected failure before returning an oversized cycle path")
	}
}

func TestDependencyOrder(t *testing.T) {
	deps := testDeps{
		"root":  {"build", "test", "file"},
		"build": {"generate"}, "test": {"generate"}, "generate": {},
		"x": {"y"}, "y": {"z"}, "z": {"y", "z", "root"},
	}
	for _, tt := range []struct {
		root   string
		want   []string
		cycles [][]string
	}{
		{"root", []string{"generate", "build", "test", "root"}, nil},
		{"file", nil, nil},
		{"x", []string{"generate", "build", "test", "root", "z", "y", "x"}, [][]string{{"y", "z", "y"}, {"z", "z"}}},
	} {
		order, cycles, err := DependencyOrder(tt.root, deps.lookup)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(order, tt.want) || !reflect.DeepEqual(cycles, tt.cycles) {
			t.Errorf("%s: order %v, cycles %v", tt.root, order, cycles)
		}
	}
}

// A traversal that expands every path here would visit over 2^50 leaves.
func TestDependencyOrderSharedLayers(t *testing.T) {
	deps := testDeps{"root": {"a0", "b0"}}
	for i := range 50 {
		children := []string{fmt.Sprintf("a%d", i+1), fmt.Sprintf("b%d", i+1)}
		deps[fmt.Sprintf("a%d", i)] = children
		deps[fmt.Sprintf("b%d", i)] = children
	}
	order, cycles, err := DependencyOrder("root", deps.lookup)
	if err != nil {
		t.Fatal(err)
	}
	if len(order) != len(deps) || len(cycles) != 0 {
		t.Fatalf("got %d entries and %d cycles", len(order), len(cycles))
	}
}

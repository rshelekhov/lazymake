package tui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/rshelekhov/lazymake/internal/makefile"
)

func TestEnterConfirmsRemoteDeletion(t *testing.T) {
	tests := []struct{ target, recipe string }{
		{"ops", "influx bucket delete --id 0123456789abcdef"},
		{"ops", "influx bucket delete -i 0123456789abcdef"},
		{"delete-bucket", "influx bucket delete --name metrics"},
		{"purge", "influx delete --bucket metrics --start 2026-01-01T00:00:00Z --stop 2026-01-02T00:00:00Z"},
		{"ops", "doctl compute droplet rm 12345 --force"},
		{"delete-droplet", "doctl --context prod compute droplet delete 12345 --force"},
	}

	for _, tt := range tests {
		t.Run(tt.recipe, func(t *testing.T) {
			targets := []makefile.Target{{Name: tt.target, Recipe: []string{tt.recipe}}}
			m := makeParamsTestModel(t)
			m.List = newListWithTargets(convertAndEnrichWithSafety(targets, nil))
			m.State = StateList

			updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
			got := updated.(Model)
			if got.State != StateConfirmDangerous || got.PendingTarget == nil || got.PendingTarget.Name != tt.target {
				t.Fatalf("expected confirmation for %q, got state %v, pending %v", tt.target, got.State, got.PendingTarget)
			}
			if cmd != nil || len(got.History.Entries) != 0 {
				t.Fatal("Enter should wait for confirmation before starting or recording a run")
			}
		})
	}
}

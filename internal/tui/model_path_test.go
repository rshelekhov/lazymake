package tui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/rshelekhov/lazymake/config"
	"github.com/rshelekhov/lazymake/internal/history"
	"github.com/rshelekhov/lazymake/internal/presets"
)

func TestAutoDiscoveryPreservesExistingHistoryAndPresets(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", home)
	t.Setenv("LocalAppData", home)
	t.Setenv("PATH", t.TempDir())
	t.Chdir(t.TempDir())
	if err := os.WriteFile("Makefile", []byte("build:\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Previous TUI versions used the first name accepted by Stat, even
	// when the directory entry was spelled differently on disk.
	name := "Makefile"
	if _, err := os.Stat("makefile"); err == nil {
		name = "makefile"
	}
	key, err := filepath.Abs(name)
	if err != nil {
		t.Fatal(err)
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(cache, "lazymake")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	hist := history.History{Entries: map[string][]history.Entry{
		key: {{Name: "build", UseCount: 2}},
	}}
	saved := presets.NewEmpty()
	saved.Upsert(key, "build", presets.Preset{Name: "existing"})
	for file, data := range map[string]any{"history.json": hist, "presets.json": saved} {
		raw, err := json.Marshal(data)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, file), raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	m := NewModel(&config.Config{})
	if m.Err != nil {
		t.Fatal(m.Err)
	}
	if m.MakefilePath != key || len(m.RecentTargets) != 1 || m.RecentTargets[0].Name != "build" {
		t.Fatalf("path %q, recent %+v, want build under %q", m.MakefilePath, m.RecentTargets, key)
	}
	m.Presets, err = presets.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !m.Presets.Exists(m.MakefilePath, "build", "existing") {
		t.Fatal("auto-discovery lost the saved preset")
	}
}

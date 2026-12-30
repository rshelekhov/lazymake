//go:build unix

package cli

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestListSpecialFiles(t *testing.T) {
	run := buildCLIBinary(t).run
	t.Setenv("PATH", t.TempDir())
	for _, name := range []string{"Makefile", configName} {
		for _, dest := range []string{"fifo", "link", "/dev/stdin", os.DevNull} {
			t.Run(name+"/"+dest, func(t *testing.T) {
				dir := t.TempDir()
				writeFixture(t, dir, "safe.mk", "safe:\n")
				if name == configName {
					// Ignoring an invalid configuration would now succeed.
					writeFixture(t, dir, "Makefile", "safe:\n")
				}
				path := filepath.Join(dir, name)
				switch dest {
				case "fifo":
					if err := syscall.Mkfifo(path, 0o600); err != nil {
						t.Fatal(err)
					}
				case "link":
					if err := syscall.Mkfifo(filepath.Join(dir, "pipe"), 0o600); err != nil {
						t.Fatal(err)
					}
					if err := os.Symlink("pipe", path); err != nil {
						t.Fatal(err)
					}
				default:
					if err := os.Symlink(dest, path); err != nil {
						t.Fatal(err)
					}
				}
				for _, args := range [][]string{{"list", "--json"}, {"explain", "safe", "--json"}, {"check", "--json"}} {
					msg := run(t, dir, 1, args...)
					if name == configName && !strings.Contains(msg, configName) {
						t.Errorf("%v: expected error for %s, got %q", args, configName, msg)
					}
				}
				if name == "Makefile" {
					run(t, dir, 1, "list", "-f", name)
				}
				if got := run(t, dir, 0, "-f", "safe.mk", "list"); got != "safe\n" {
					t.Fatalf("explicit selection: %q", got)
				}
			})
		}
	}

	t.Run("searchable directory without listing permission", func(t *testing.T) {
		dir := t.TempDir()
		writeFixture(t, dir, "Makefile", "build:\n")
		if err := os.Chmod(dir, 0o111); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
		if _, err := os.ReadDir(dir); err == nil {
			t.Skip("process can still read directory entries")
		}
		if got := run(t, dir, 0, "list"); got != "build\n" {
			t.Fatalf("search-only lookup failed: %q", got)
		}
	})
}

func TestInspectionPathComponents(t *testing.T) {
	run := buildCLIBinary(t).run
	t.Setenv("PATH", t.TempDir())
	parent := t.TempDir()
	dir := filepath.Join(parent, "repo")
	if err := os.MkdirAll(filepath.Join(dir, "sub", "nested"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, dir, "Makefile", "safe: ; true\n")
	writeFixture(t, dir, "sub/Makefile", "deploy: ; terraform destroy\n")
	writeFixture(t, parent, "external.mk", "external: ; terraform destroy PRIVATE_MARKER\n")
	if err := syscall.Mkfifo(filepath.Join(parent, "pipe"), 0o600); err != nil {
		t.Fatal(err)
	}
	for link, dest := range map[string]string{
		"repo/link":       "sub/nested",
		"repo/sub/up":     "../..",
		"alias":           dir,
		"relative-sub":    "repo/sub",
		"absolute-sub":    filepath.Join(dir, "sub"),
		"repo/sub/inside": "Makefile",
	} {
		if err := os.Symlink(dest, filepath.Join(parent, link)); err != nil {
			t.Fatal(err)
		}
	}
	// Join would remove the link/.. pair before the process sees it.
	for _, path := range []string{"link/../Makefile", dir + "/link/../Makefile",
		"../repo/link/../Makefile", "../alias/link/../Makefile", "sub/inside"} {
		if got := run(t, dir, 0, "list", "-f", path); got != "deploy\n" {
			t.Errorf("%s: selected %q", path, got)
		}
		run(t, dir, 0, "explain", "deploy", "-f", path)
		if got := run(t, dir, 2, "check", "--json", "-f", path); !strings.Contains(got, "terraform-destroy") {
			t.Errorf("%s: missed critical command", path)
		}
	}
	for _, path := range []string{dir + "/missing/../Makefile", dir + "/Makefile/", "../pipe/Makefile",
		"sub/up/external.mk", "../alias/sub/up/external.mk", "../relative-sub/up/external.mk", "../absolute-sub/up/external.mk"} {
		for _, args := range [][]string{{"list"}, {"explain", "external"}, {"check", "--json"}} {
			msg := run(t, dir, 1, append(args, "-f", path)...)
			if strings.Contains(msg, "PRIVATE_MARKER") || strings.Contains(msg, "unknown target") {
				t.Fatalf("expected file selection error for %s, got %q", path, msg)
			}
		}
	}
	for _, path := range []string{"../external.mk", filepath.Join(parent, "external.mk")} {
		run(t, dir, 2, "check", "--json", "-f", path)
	}
}

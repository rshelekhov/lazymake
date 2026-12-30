//go:build unix

package cli

import (
	"os"
	"path/filepath"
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
				run(t, dir, 1, "list", "--json")
				run(t, dir, 1, "explain", "safe", "--json")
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

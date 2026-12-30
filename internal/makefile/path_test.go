package makefile

import (
	"os"
	"testing"
)

func TestResolvePath(t *testing.T) {
	t.Chdir(t.TempDir())
	if _, err := ResolvePath(""); err == nil {
		t.Fatal("expected an error in an empty directory")
	}

	const explicit = "./custom.mk"
	if got, err := ResolvePath(explicit); err != nil || got != explicit {
		t.Fatalf("explicit path = %q, %v, want %q", got, err, explicit)
	}

	for _, names := range [][]string{
		{"Makefile"},
		{"makefile", "Makefile"},
		{"GNUmakefile", "makefile", "Makefile"},
	} {
		t.Run(names[0], func(t *testing.T) {
			t.Chdir(t.TempDir())
			// Create the preferred spelling first on case-insensitive filesystems.
			for _, name := range names {
				if err := os.WriteFile(name, nil, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if got, err := ResolvePath(""); err != nil || DiskName(got) != names[0] {
				t.Fatalf("ResolvePath() = %q, %v, want %q", got, err, names[0])
			}
		})
	}
}

func TestFindUsesFilesystemLookup(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("MAKEFILE", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	_, lookupErr := os.Stat("makefile")
	path, err := ResolvePath("")
	if os.IsNotExist(lookupErr) {
		if err == nil {
			t.Fatalf("found %q on a case-sensitive filesystem", path)
		}
		return
	}
	if err != nil || path != "makefile" || DiskName(path) != "MAKEFILE" {
		t.Fatalf("lookup = %q, %v, disk name = %q", path, err, DiskName(path))
	}
}

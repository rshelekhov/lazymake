package makefile

import (
	"errors"
	"os"
	"strings"
)

// ResolvePath preserves the TUI's lookup spelling. Absolute paths derived
// from it are also the keys in existing history and preset files.
func ResolvePath(path string) (string, error) {
	if path != "" {
		return path, nil
	}
	return Find(os.Stat)
}

// Find checks candidates in GNU make order. The caller supplies the file
// lookup so headless discovery can stay inside an os.Root.
func Find(stat func(string) (os.FileInfo, error)) (string, error) {
	for _, name := range []string{"GNUmakefile", "makefile", "Makefile"} {
		info, err := stat(name)
		switch {
		case errors.Is(err, os.ErrNotExist):
			continue
		case err != nil:
			return "", err
		case !info.IsDir():
			return name, nil
		}
	}
	return "", errors.New("no Makefile specified and none found in current directory")
}

// DiskName recovers the spelling of an auto-detected name for display.
// A directory can be searchable even when its entries cannot be listed.
func DiskName(name string) string {
	dir, err := os.Open(".")
	if err != nil {
		return name
	}
	defer dir.Close()

	spelling := name
	for {
		names, err := dir.Readdirnames(128)
		for _, entry := range names {
			if entry == name {
				return name
			}
			if strings.EqualFold(entry, name) {
				spelling = entry
			}
		}
		if err != nil {
			return spelling
		}
	}
}

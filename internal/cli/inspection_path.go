package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const pathSep = string(filepath.Separator)

func openNamedFile(root *os.Root, path string, explicit bool) (*os.File, error) {
	if filepath.IsLocal(path) {
		return openProjectFile(root, path)
	}
	// Strip only the directory prefix. Cleaning the tail would remove
	// link/.. or missing/.. before the filesystem can resolve it.
	if filepath.IsAbs(path) {
		cwd, err := os.Getwd()
		if err != nil {
			return nil, err
		}
		if local, ok := strings.CutPrefix(path, strings.TrimSuffix(cwd, pathSep)+pathSep); ok {
			return openProjectFile(root, strings.TrimLeft(local, pathSep))
		}
	}
	if !explicit {
		return nil, fmt.Errorf("configured Makefile %q is outside the working directory", path)
	}
	return openExplicitPath(root, path)
}

// Only a volume root or leading parent directories can select an external
// tree. Once we descend, each directory (including an alias of a project
// subdirectory) confines the next lookup. On reaching the project itself,
// use its root for the whole remaining path, including any relative links.
func openExplicitPath(project *os.Root, path string) (*os.File, error) {
	base, rest := inspectionBase(path)
	if base == "" {
		return nil, fmt.Errorf("cannot safely open %q", path)
	}
	cwd, err := os.Stat(".")
	if err != nil {
		return nil, err
	}
	dir, err := os.OpenRoot(base)
	if err != nil {
		return nil, err
	}
	defer func() { _ = dir.Close() }()
	for {
		info, err := dir.Stat(".")
		if err != nil {
			return nil, err
		}
		if os.SameFile(cwd, info) {
			return openProjectFile(project, rest)
		}
		part, tail, more := strings.Cut(rest, pathSep)
		if !more {
			return openRegular(dir, part, true)
		}
		// The trailing /. requires a directory even if a FIFO is substituted.
		next, err := dir.OpenRoot(part + pathSep + ".")
		if err != nil {
			// An absolute symlink to the working directory is safe to
			// rebase onto the already open project descriptor.
			prefix := path[:len(path)-len(tail)]
			if alias, statErr := os.Stat(prefix); statErr == nil && os.SameFile(cwd, alias) {
				return openProjectFile(project, strings.TrimLeft(tail, pathSep))
			}
			return nil, err
		}
		_ = dir.Close()
		dir = next
		rest = strings.TrimLeft(tail, pathSep)
	}
}

func inspectionBase(path string) (base, rest string) {
	if filepath.IsAbs(path) {
		volume := filepath.VolumeName(path)
		return volume + pathSep, strings.TrimLeft(path[len(volume):], pathSep)
	}
	rest = path
	for {
		part, tail, more := strings.Cut(rest, pathSep)
		if !more || (part != ".." && part != "." && part != "") {
			return path[:len(path)-len(rest)], rest
		}
		rest = tail
	}
}

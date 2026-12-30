package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/rshelekhov/lazymake/internal/makefile"
	"github.com/spf13/cobra"
	"go.yaml.in/yaml/v3"
)

const (
	configName     = ".lazymake.yaml"
	maxConfigBytes = 1 << 20
)

// readInspectionInput keeps the selected file open through parsing. Reopening its
// pathname after validation would let a replaced symlink bypass the root.
func readInspectionInput[T any](cmd *cobra.Command, parse func(io.Reader) (T, error)) (string, T, error) {
	file, path, err := openInspectionInput(cmd)
	if err != nil {
		var zero T
		return "", zero, err
	}
	defer file.Close()
	result, err := parse(file)
	return path, result, err
}

func openInspectionInput(cmd *cobra.Command) (*os.File, string, error) {
	flag := cmd.Flags().Lookup("file")
	explicit := flag != nil && flag.Changed
	var path string
	if explicit {
		path = flag.Value.String()
	}

	root, err := os.OpenRoot(".")
	if err == nil {
		defer root.Close()
	} else if !errors.Is(err, os.ErrPermission) {
		return nil, "", err
	}

	if !explicit {
		path, err = configuredPath(root)
		if err != nil {
			return nil, "", err
		}
	}

	if path == "" {
		return discoverMakefile(root)
	}

	local, err := inspectionPath(path, explicit)
	if err != nil {
		return nil, "", err
	}
	if explicit && !filepath.IsLocal(local) {
		// Even an external selection must name the actual file. Never
		// follow a substituted final symlink outside the project root.
		file, err := openRegular(nil, path, true)
		return file, path, err
	}
	file, err := openProjectFile(root, local)
	return file, path, err
}

// A caller can spell the same project as ../project or use an alias of
// the working directory (for example /tmp vs /private/tmp on macOS).
// Rebase at that directory, without resolving the untrusted leaf or any
// symlinks below it. The actual open is still performed through os.Root.
func inspectionPath(path string, explicit bool) (string, error) {
	if filepath.IsLocal(path) {
		return path, nil
	}
	if !explicit && !filepath.IsAbs(path) {
		return path, nil
	}
	base, err := os.Getwd()
	if err != nil {
		return "", err
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if rel, err := filepath.Rel(base, absolute); err == nil && filepath.IsLocal(rel) {
		return rel, nil
	}
	if !explicit {
		return path, nil
	}
	cwd, err := os.Stat(".")
	if err != nil {
		return "", err
	}
	for dir := filepath.Dir(absolute); ; dir = filepath.Dir(dir) {
		info, err := os.Stat(dir)
		if err == nil && os.SameFile(cwd, info) {
			return filepath.Rel(dir, absolute)
		}
		if dir == filepath.Dir(dir) {
			return path, nil
		}
	}
}

func discoverMakefile(root *os.Root) (*os.File, string, error) {
	stat := os.Lstat
	if root != nil {
		stat = root.Stat
	}
	path, err := makefile.Find(stat)
	if err != nil {
		return nil, "", err
	}
	file, err := openProjectFile(root, path)
	if err != nil {
		return nil, "", err
	}
	return file, makefile.DiskName(path), nil
}

func openProjectFile(root *os.Root, path string) (*os.File, error) {
	if root != nil {
		return openRegular(root, path, false)
	}
	// Search-only directories cannot be opened as an os.Root on some
	// systems. Only a direct child with symlink following disabled is safe.
	path = strings.TrimPrefix(path, "."+string(filepath.Separator))
	if noFollow == 0 || !filepath.IsLocal(path) || filepath.Base(path) != path {
		return nil, fmt.Errorf("cannot safely open %q in this directory", path)
	}
	return openRegular(nil, path, true)
}

func openRegular(root *os.Root, path string, rejectSymlink bool) (*os.File, error) {
	stat, open := os.Stat, os.OpenFile
	flags := os.O_RDONLY | nonBlock
	if root != nil {
		stat, open = root.Stat, root.OpenFile
	} else if rejectSymlink {
		// Still reject symlinks on platforms without O_NOFOLLOW.
		stat = os.Lstat
		flags |= noFollow
	}
	info, err := stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%q is not a regular file", path)
	}

	// A FIFO substituted after Stat must not block Open. Check the actual
	// descriptor before reading any bytes.
	file, err := open(path, flags, 0)
	if err != nil {
		return nil, err
	}
	actual, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, err
	}
	if !actual.Mode().IsRegular() || !os.SameFile(info, actual) {
		_ = file.Close()
		return nil, fmt.Errorf("%q changed while opening", path)
	}
	return file, nil
}

// Only the makefile setting is needed for inspection. Never let Viper
// rediscover or reopen untrusted configuration by filename.
func configuredPath(root *os.Root) (string, error) {
	file, err := openProjectFile(root, configName)
	if errors.Is(err, os.ErrNotExist) {
		home, homeErr := os.UserHomeDir()
		if homeErr != nil {
			return "", nil
		}
		file, err = openRegular(nil, filepath.Join(home, configName), false)
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
	}
	if err != nil {
		return "", err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxConfigBytes+1))
	if err != nil {
		return "", err
	}
	if len(data) > maxConfigBytes {
		return "", errors.New(".lazymake.yaml exceeds 1 MiB")
	}
	var cfg struct {
		Makefile string `yaml:"makefile"`
	}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return "", errors.New("invalid .lazymake.yaml")
	}
	return cfg.Makefile, nil
}

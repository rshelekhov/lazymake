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

// readListInput keeps the selected file open through parsing. Reopening its
// pathname after validation would let a replaced symlink bypass the root.
func readListInput(cmd *cobra.Command) (string, []makefile.Target, error) {
	file, path, err := openListInput(cmd)
	if err != nil {
		return "", nil, err
	}
	defer file.Close()
	targets, err := makefile.ParseReader(file)
	return path, targets, err
}

func openListInput(cmd *cobra.Command) (*os.File, string, error) {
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

	// An explicit path outside the working directory is a user choice.
	// Keep local paths (including absolute ones) confined even with -f.
	local := path
	if filepath.IsAbs(path) {
		cwd, err := os.Getwd()
		if err != nil {
			return nil, "", err
		}
		if rel, err := filepath.Rel(cwd, path); err == nil {
			local = rel
		}
	}
	if explicit && !filepath.IsLocal(local) {
		file, err := openRegular(nil, path, 0)
		return file, path, err
	}
	file, err := openProjectFile(root, local)
	return file, path, err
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
		return openRegular(root, path, 0)
	}
	// Search-only directories cannot be opened as an os.Root on some
	// systems. Only a direct child with symlink following disabled is safe.
	path = strings.TrimPrefix(path, "."+string(filepath.Separator))
	if noFollow == 0 || !filepath.IsLocal(path) || filepath.Base(path) != path {
		return nil, fmt.Errorf("cannot safely open %q in this directory", path)
	}
	return openRegular(nil, path, noFollow)
}

func openRegular(root *os.Root, path string, flags int) (*os.File, error) {
	stat, open := os.Stat, os.OpenFile
	if root != nil {
		stat, open = root.Stat, root.OpenFile
	} else if flags != 0 {
		stat = os.Lstat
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
	file, err := open(path, os.O_RDONLY|nonBlock|flags, 0)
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
		file, err = openRegular(nil, filepath.Join(home, configName), 0)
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

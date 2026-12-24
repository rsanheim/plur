package cli

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/BurntSushi/toml"
	"github.com/rsanheim/plur/internal/framework"
	"github.com/rsanheim/plur/internal/watch"
	"github.com/xo/ox"
)

func init() {
	ox.RegisterConfigFormat(ox.TOMLT, func(data []byte) (ox.Config, error) {
		var values map[string]any
		err := toml.Unmarshal(data, &values)
		return ox.MapConfig(values), err
	}, "toml")
}

// ConfigFile is a config file that plur read.
type ConfigFile struct {
	Path        string   // absolute
	Keys        []string // dotted, in file order
	UnknownKeys []string // the keys that plur ignores
}

// loadConfig reads the tables that no flag reads, [job.*] and [[watch]], and
// gives ox the files for the flag values. A later file wins; it replaces a
// whole table, not single jobs or watches.
func (inv *Invocation) loadConfig(root *ox.Command, home string) error {
	paths, err := configPaths(home)
	if err != nil {
		return err
	}
	flagKeys := configKeys(root)
	for _, path := range paths {
		var tables struct {
			Job   map[string]framework.Job `toml:"job"`
			Watch []watch.WatchMapping     `toml:"watch"`
		}
		md, err := toml.DecodeFile(path, &tables)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return &ConfigError{fmt.Errorf("%s: %w", path, err)}
		}
		if md.IsDefined("job") {
			inv.Jobs = tables.Job
		}
		if md.IsDefined("watch") {
			inv.WatchMappings = tables.Watch
		}

		abs, err := filepath.Abs(path)
		if err != nil {
			return &ConfigError{err}
		}
		file := ConfigFile{Path: abs}
		for _, key := range md.Keys() {
			file.Keys = append(file.Keys, key.String())
		}
		for _, key := range md.Undecoded() {
			if name := key.String(); !slices.Contains(flagKeys, name) && !slices.Contains(file.UnknownKeys, name) {
				file.UnknownKeys = append(file.UnknownKeys, name)
			}
		}
		inv.ConfigFiles = append(inv.ConfigFiles, file)
	}
	return ox.Apply(root, ox.ConfigFiles(paths...))
}

// configPaths lists the places for a config file, relative to the directory
// that -C selected.
func configPaths(home string) ([]string, error) {
	var paths []string
	if home != "" {
		paths = append(paths, filepath.Join(home, ".plur.toml"))
	}
	paths = append(paths, ".plur.toml")
	if path := os.Getenv("PLUR_CONFIG_FILE"); path != "" {
		if _, err := os.Stat(path); err != nil {
			//nolint:staticcheck // printed to the user as it is
			return nil, fmt.Errorf("Config file specified in PLUR_CONFIG_FILE does not exist or is not readable: %s", path)
		}
		paths = append(paths, path)
	}
	return paths, nil
}

// configKeys lists the keys that set a flag.
func configKeys(root *ox.Command) []string {
	var keys []string
	for _, cmd := range allCommands(root) {
		for _, g := range cmd.Flags.Flags {
			if !g.NoConfig {
				keys = append(keys, cmp.Or(g.Keys[""], g.Name))
			}
		}
	}
	return keys
}

package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/rsanheim/plur/internal/framework"
	"github.com/rsanheim/plur/internal/watch"
	"github.com/xo/ox"
)

// ConfigFile is a config file that plur read.
type ConfigFile struct {
	Path        string   // absolute
	Keys        []string // dotted, in file order
	UnknownKeys []string // the keys that plur ignores
}

// loadConfig reads the tables that no flag reads, [job.*] and [[watch]], and
// tells ox which files hold the flag values. A later file wins; it replaces a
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
		root.ConfigFiles = append(root.ConfigFiles, path)
		registerTOML(path)
	}
	return nil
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

// registerTOML makes ox read path as TOML, whatever its extension, with the
// decoder that plur already uses.
// ox gap: ox picks the format of a config file by its extension.
func registerTOML(path string) {
	decode := func(data []byte) (ox.Config, error) {
		var values map[string]any
		_, err := toml.NewDecoder(bytes.NewReader(data)).Decode(&values)
		return ox.MapConfig(values), err
	}
	ext := strings.TrimPrefix(filepath.Ext(path), ".")
	ox.RegisterConfigFormat(ox.TOMLT, decode, "toml", ext)
	ox.RegisterConfigFormat(ox.JSONT, decode, ext) // replaces ox's own format for .json
}

// configKeys lists the keys that set a flag.
func configKeys(root *ox.Command) []string {
	var keys []string
	for _, g := range allFlags(root) {
		if !g.NoConfig {
			keys = append(keys, g.Keys[""])
		}
	}
	return keys
}

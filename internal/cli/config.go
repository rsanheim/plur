package cli

import (
	"cmp"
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
// gives ox the files for the flag values. A later file wins; it replaces a
// whole table, not single jobs or watches.
func (inv *Invocation) loadConfig(root *ox.Command, home string) error {
	paths, err := configPaths(home)
	if err != nil {
		return err
	}
	flagKeys := configKeys(root)
	contents, exts := memoryFS{}, []string{"toml"}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return &ConfigError{err}
		}
		var tables struct {
			Job   map[string]framework.Job `toml:"job"`
			Watch []watch.WatchMapping     `toml:"watch"`
		}
		md, err := toml.Decode(string(data), &tables)
		if err != nil {
			return &ConfigError{fmt.Errorf("%s: %w", path, err)}
		}
		if md.IsDefined("job") {
			if tables.Job == nil { // the decoder skips any other type without an error
				return &ConfigError{fmt.Errorf(`%s: "job" must be a table, such as [job.rspec]`, path)}
			}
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
		contents[memoryName(path)] = data
		exts = append(exts, strings.TrimPrefix(filepath.Ext(path), "."))
	}
	root.ConfigFS = contents
	registerTOML(exts)
	return nil
}

// memoryFS holds the files that plur has read, so that ox does not read them
// again. A pipe, as in PLUR_CONFIG_FILE=<(command), can be read only once.
type memoryFS map[string][]byte

// memoryName returns the name that ox looks path up by. See ox.ConfigFS.
func memoryName(path string) string {
	return strings.TrimLeft(filepath.ToSlash(filepath.Clean(path)), "/")
}

func (m memoryFS) ReadFile(name string) ([]byte, error) {
	if data, ok := m[name]; ok {
		return data, nil
	}
	return nil, &fs.PathError{Op: "read", Path: name, Err: fs.ErrNotExist}
}

// Open is here for the fs.FS interface; ox calls ReadFile.
func (m memoryFS) Open(name string) (fs.File, error) {
	return nil, &fs.PathError{Op: "open", Path: name, Err: errors.ErrUnsupported}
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

// registerTOML makes ox read the extensions as TOML, with the decoder that plur
// already uses. ox picks the format of a file by its extension, and plur reads
// PLUR_CONFIG_FILE as TOML whatever its name. So this replaces the JSON format
// of ox, the only other one, and .json has one decoder.
func registerTOML(exts []string) {
	ox.RegisterConfigFormat(ox.JSONT, func(data []byte) (ox.Config, error) {
		var values map[string]any
		_, err := toml.Decode(string(data), &values)
		return ox.MapConfig(values), err
	}, exts...)
}

// configKeys lists the keys that set a flag.
func configKeys(root *ox.Command) []string {
	var keys []string
	for _, g := range allFlags(root) {
		if !g.NoConfig {
			keys = append(keys, cmp.Or(g.Keys[""], g.Name))
		}
	}
	return keys
}

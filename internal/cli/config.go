package cli

import (
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/BurntSushi/toml"
	"github.com/rsanheim/plur/internal/logger"
	"github.com/rsanheim/plur/internal/runtime"
	"github.com/xo/ox"
)

// LoadConfig reads files after -C has taken effect. File settings become ox
// defaults so Fill still gives command-line flags and environment variables priority.
func LoadConfig(cmd *ox.Command) (*runtime.CLIInput, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	paths := []string{filepath.Join(home, ".plur.toml"), ".plur.toml"}
	extra := os.Getenv("PLUR_CONFIG_FILE")
	if extra != "" {
		paths = append(paths, extra)
	}

	input := new(runtime.CLIInput)
	for _, path := range paths {
		abs, err := filepath.Abs(path)
		if err != nil {
			return nil, err
		}
		if err := loadConfigFile(abs, cmd, input); err != nil {
			if path == extra && (errors.Is(err, os.ErrNotExist) || errors.Is(err, os.ErrPermission)) {
				return nil, fmt.Errorf("config file specified in PLUR_CONFIG_FILE does not exist or is not readable: %w", err)
			}
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return nil, fmt.Errorf("%s: Configuration error: %w", abs, err)
		}
		input.ConfigFiles = append(input.ConfigFiles, abs)
		slog.Debug("loaded config", "file", abs)
	}
	return input, nil
}

func loadConfigFile(path string, cmd *ox.Command, input *runtime.CLIInput) error {
	var fields map[string]toml.Primitive
	md, err := toml.DecodeFile(path, &fields)
	if err != nil {
		return err
	}

	// [job.*] and [[watch]] are data, not flags. Each file replaces only the
	// sections it defines. A [watch.run] table instead holds command options.
	if jobs, ok := fields["job"]; ok {
		input.Jobs = nil
		if err := md.PrimitiveDecode(jobs, &input.Jobs); err != nil {
			return err
		}
		delete(fields, "job")
	}
	if rules, ok := fields["watch"]; ok && md.Type("watch") != "" && md.Type("watch") != "Hash" {
		input.WatchMappings = nil
		if err := md.PrimitiveDecode(rules, &input.WatchMappings); err != nil {
			return err
		}
		delete(fields, "watch")
	}

	values := map[string]any{}
	for key, field := range fields {
		var value any
		if err := md.PrimitiveDecode(field, &value); err != nil {
			return err
		}
		values[key] = value
	}
	flattenSettings(values)
	_, noColor := os.LookupEnv("NO_COLOR")
	for f := range cmd.WalkFlags(true, true) {
		if f.NoConfig || f.Special != "" || f.Type == ox.HookT || (f.Name == "color" && noColor) {
			continue
		}
		// Command-specific settings take priority within a file.
		key := f.Keys[""]
		if v, ok := values[key]; key != "" && ok {
			f.Def = v
		} else if v, ok := values[f.Name]; ok {
			f.Def = v
		}
	}
	if logger.IsDebugEnabled() {
		logUnknownKeys(path, cmd, md, fields, values)
	}
	return nil
}

// [watch.run] timeout and watch-run-timeout name the same setting.
func flattenSettings(values map[string]any) {
	for key, value := range values {
		if table, ok := value.(map[string]any); ok {
			flattenSettings(table)
			delete(values, key)
			for child, v := range table {
				values[key+"-"+child] = v
			}
		}
	}
}

func logUnknownKeys(path string, cmd *ox.Command, md toml.MetaData, fields map[string]toml.Primitive, values map[string]any) {
	for cmd.Parent != nil {
		cmd = cmd.Parent
	}
	for _, f := range declaredFlags(cmd) {
		delete(values, f.Name)
		delete(values, f.Keys[""])
	}
	unknown := slices.Sorted(maps.Keys(values))
	for _, key := range md.Undecoded() {
		if _, option := fields[key[0]]; !option {
			unknown = append(unknown, key.String())
		}
	}
	if len(unknown) > 0 {
		slog.Debug("unknown config keys", "file", path, "keys", unknown)
	}
}

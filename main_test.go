package main

import (
	"fmt"
	"os"
	"testing"

	"github.com/rsanheim/plur/internal/runner"
	"github.com/rsanheim/plur/internal/watch"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/xo/ox"
)

func TestValidateUniqueWatchNames(t *testing.T) {
	t.Run("allows unnamed and unique named watches", func(t *testing.T) {
		err := validateUniqueWatchNames([]watch.WatchMapping{
			{Name: "lib-to-spec", Source: "lib/**/*.rb"},
			{Name: "", Source: "README.md"},
			{Name: "spec-files", Source: "spec/**/*_spec.rb"},
		}, []string{".plur.toml"})

		require.NoError(t, err)
	})

	t.Run("rejects duplicate named watches", func(t *testing.T) {
		err := validateUniqueWatchNames([]watch.WatchMapping{
			{Name: "lint", Source: "config/**/*.yml"},
			{Name: "lint", Source: "README.md"},
		}, []string{".plur.toml"})

		require.Error(t, err)
		assert.Contains(t, err.Error(), "duplicate watch name")
		assert.Contains(t, err.Error(), `"lint"`)
	})
}

func isolateCLI(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PLUR_HOME", t.TempDir())
	t.Setenv("PLUR_CONFIG_FILE", "")
	for _, key := range []string{"PLUR_WORKERS", "PARALLEL_TEST_PROCESSORS", "PLUR_RSPEC_SPLIT", "PLUR_DEBUG", "PLUR_DEV_PROFILE", "PLUR_COLOR", "PLUR_FORMATTER"} {
		t.Setenv(key, "")
		require.NoError(t, os.Unsetenv(key))
	}
}

func TestCommands(t *testing.T) {
	for _, args := range [][]string{
		{}, {"spec"}, {"doctor"}, {"rails"}, {"rake"}, {"rails:init"}, {"config", "init"}, {"self-update"},
		{"watch"}, {"watch", "run"}, {"watch", "install"}, {"watch", "find", "example.rb"},
	} {
		t.Run(fmt.Sprint(args), func(t *testing.T) {
			isolateCLI(t)
			var p PlurCLI
			c, err := p.parse(args)
			require.NoError(t, err)
			require.NotNil(t, c.Exec.Exec)
			assert.Equal(t, args[:len(args)-len(c.Args)], c.Exec.Path())
			assert.Equal(t, runner.DefaultWorkerCount, p.globalConfig.WorkerCount)
			assert.Equal(t, os.Getenv("PLUR_HOME"), p.globalConfig.ConfigPaths.PlurHome)
			assert.DirExists(t, p.globalConfig.ConfigPaths.RuntimeDir)
			assert.Contains(t, p.runtimeConfig.Jobs, "rspec")
		})
	}
}

func TestWorkers(t *testing.T) {
	for _, tt := range []struct {
		name, config, parallel, workers string
		args                            []string
		want                            int
	}{
		{"default", "", "", "", nil, runner.DefaultWorkerCount},
		{"config", "6", "", "", nil, 6},
		{"fallback", "6", "7", "", nil, 7},
		{"env", "6", "7", "8", []string{"doctor"}, 8},
		{"cli", "6", "7", "8", []string{"spec", "-n=3"}, 3},
		{"invalid config", "0", "", "", nil, 0},
		{"invalid env", "", "-2", "", nil, 0},
		{"invalid cli", "", "", "", []string{"-n0"}, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			isolateCLI(t)
			if tt.config != "" {
				require.NoError(t, os.WriteFile(".plur.toml", []byte("workers = "+tt.config), 0600))
			}
			if tt.parallel != "" {
				t.Setenv("PARALLEL_TEST_PROCESSORS", tt.parallel)
			}
			if tt.workers != "" {
				t.Setenv("PLUR_WORKERS", tt.workers)
			}
			var p PlurCLI
			_, err := p.parse(tt.args)
			if tt.want == 0 {
				require.ErrorContains(t, err, "workers must be at least 1")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, p.globalConfig.WorkerCount)
		})
	}
}

func TestSpecFlags(t *testing.T) {
	isolateCLI(t)
	for _, args := range [][]string{
		{"--dry-run", "--tag", "slow"}, {"spec", "--tag", "slow", "--dry-run"},
		{"--tag", "slow", "spec", "--dry-run"},
	} {
		var p PlurCLI
		_, err := p.parse(args)
		require.NoError(t, err)
		assert.True(t, p.DryRun)
		assert.Equal(t, []string{"slow"}, p.Spec.Tags)
		assert.False(t, p.globalConfig.RspecSplit)
	}
	var tags PlurCLI
	_, err := tags.parse([]string{"--tag", "-n4", "--", "--tag", "--literal"})
	require.NoError(t, err)
	assert.Equal(t, []string{"-n4"}, tags.Spec.Tags)
	assert.Equal(t, []string{"--tag", "--literal"}, tags.passthroughArgs)

	t.Setenv("PLUR_RSPEC_SPLIT", "1")
	var p PlurCLI
	c, err := p.parse([]string{"a.rb", "--tag", "foo,bar", "b.rb", "--tag", "baz", "--", "--dry-run", "-n4"})
	require.NoError(t, err)
	assert.Equal(t, []string{"foo", "bar", "baz"}, p.Spec.Tags)
	assert.Equal(t, []string{"a.rb", "b.rb"}, c.Args)
	assert.Equal(t, []string{"--dry-run", "-n4"}, p.passthroughArgs)
	assert.False(t, p.DryRun)
	assert.True(t, p.globalConfig.RspecSplit)
}

func TestInvalidFlags(t *testing.T) {
	isolateCLI(t)
	for _, args := range [][]string{
		{"--tag", "--dry-run"}, {"spec", "--tag", "fast", "--tag", "--dry-run"},
		{"--exclude-pattern", "--dry-run"}, {"--use", "--dry-run"},
		{"--tag", "--dryrun"}, {"spec", "--tag=--literal"}, {"--tag", "fast,--foo"},
		{"--tag", "--auto"}, {"--tag", "--tag"}, {"--tag", "--no-first-is-1"}, {"--use", "-n"}, {"watch", "--ignore", "--timeout"},
		{"--color", "purple"}, {"-f", "bad"},
	} {
		var p PlurCLI
		_, err := p.parse(args)
		require.ErrorIs(t, err, ox.ErrInvalidValue, args)
	}
	for _, args := range [][]string{
		{"--tag"}, {"--tag", "slow", "doctor"}, {"watch", "--timeout", "1", "find", "a.rb"},
		{"watch", "find"}, {"doctor", "--", "--seed"}, {"rails:init", "--", "--trace"},
	} {
		var p PlurCLI
		_, err := p.parse(args)
		require.Error(t, err, args)
	}
}

func TestDryRunIsASwitch(t *testing.T) {
	isolateCLI(t)
	for _, value := range []string{"", "true", "false", "0", "1", "-1", "foo"} {
		var p PlurCLI
		_, err := p.parse([]string{"spec", "--dry-run=" + value})
		require.ErrorIs(t, err, ox.ErrUnexpectedArgument)
	}
	require.NoError(t, os.WriteFile(".plur.toml", []byte("dry-run = false"), 0600))
	var p PlurCLI
	_, err := p.parse([]string{"--dry-run", "rails", "-n=2", "--debug=false", "--", "--dry-run=false"})
	require.NoError(t, err)
	assert.True(t, p.DryRun)
	assert.False(t, p.Debug)
	assert.Equal(t, 2, p.Workers)
	assert.Equal(t, []string{"--dry-run=false"}, p.passthroughArgs)
}

func TestSelfUpdateCheckFromConfig(t *testing.T) {
	isolateCLI(t)
	require.NoError(t, os.WriteFile(".plur.toml", []byte("[self-update]\ncheck = true"), 0600))
	var p PlurCLI
	c, err := p.parse([]string{"self-update"})
	require.NoError(t, err)
	require.Contains(t, c.Vars, "check")
	value, err := c.Vars["check"].Get()
	require.NoError(t, err)
	assert.Equal(t, "true", value)
}

func TestProjectConfig(t *testing.T) {
	isolateCLI(t)
	require.NoError(t, os.Mkdir("project", 0700))
	require.NoError(t, os.WriteFile("project/.plur.toml", []byte(`workers = 2
[dry]
run = true
[spec]
tag = ["$USER"]
`), 0600))
	require.NoError(t, os.WriteFile("project/extra", []byte("workers = 3"), 0600))
	t.Setenv("PLUR_CONFIG_FILE", "extra")

	var p PlurCLI
	_, err := p.parse([]string{"-Cproject", "spec"})
	require.NoError(t, err)
	assert.True(t, p.DryRun)
	assert.Equal(t, []string{"$USER"}, p.Spec.Tags)
	assert.Equal(t, 3, p.Workers)
}

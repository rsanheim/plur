package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/rsanheim/plur/internal/cli"
	"github.com/rsanheim/plur/internal/runner"
	"github.com/rsanheim/plur/internal/term"
	"github.com/rsanheim/plur/internal/watch"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStartResolvesConfigBeforeDispatch(t *testing.T) {
	home := filepath.Join(t.TempDir(), "plur")
	t.Setenv("PLUR_HOME", home)

	a, err := start(&cli.Invocation{
		Command: cli.Spec,
		Options: cli.Options{
			Color: "always", Formatter: "progress", Workers: 3, FirstIs1: true,
			DryRun: true, RspecSplit: true, RspecTrace: true,
		},
		ConfigFiles: []cli.ConfigFile{{Path: "/project/.plur.toml"}},
	})
	require.NoError(t, err)

	assert.True(t, a.globalConfig.ColorOutput)
	assert.Equal(t, term.FormatterProgress, a.globalConfig.Formatter)
	assert.Equal(t, 3, a.globalConfig.WorkerCount)
	assert.True(t, a.globalConfig.FirstIs1)
	assert.True(t, a.globalConfig.DryRun)
	assert.True(t, a.globalConfig.RspecSplit)
	assert.True(t, a.globalConfig.RspecTrace)
	assert.Equal(t, []string{"/project/.plur.toml"}, a.globalConfig.LoadedConfigs)
	assert.Contains(t, a.runtimeConfig.Jobs, "rspec")

	paths := a.globalConfig.ConfigPaths
	assert.Equal(t, home, paths.PlurHome)
	for _, dir := range []string{paths.BinDir, paths.CacheDir, paths.RuntimeDir, paths.FormatterDir, paths.RubyLibDir} {
		assert.DirExists(t, dir)
	}
}

func TestStartRejectsDuplicateWatchNames(t *testing.T) {
	t.Setenv("PLUR_HOME", t.TempDir())
	inv := &cli.Invocation{
		WatchMappings: []watch.WatchMapping{
			{Name: "lint", Source: "config/**/*.yml", Jobs: []string{"rspec"}},
			{Name: "", Source: "README.md", Jobs: []string{"rspec"}},
			{Name: "", Source: "LICENSE", Jobs: []string{"rspec"}},
		},
	}
	_, err := start(inv)
	require.NoError(t, err)

	inv.WatchMappings[1].Name = "lint"
	_, err = start(inv)
	assert.ErrorContains(t, err, `duplicate watch name "lint"`)
}

func TestExitCode(t *testing.T) {
	assert.Equal(t, 0, exitCode(nil))
	assert.Equal(t, 0, exitCode(cli.ErrHelp))
	assert.Equal(t, 80, exitCode(&cli.UsageError{Err: errors.New("unknown flag")}))
	assert.Equal(t, 1, exitCode(errors.New("no test files found")))
	assert.Equal(t, 70, exitCode(fmt.Errorf("spec: %w", runner.ExitCode{Code: 70})))
}

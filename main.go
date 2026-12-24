package main

import (
	"errors"
	"fmt"
	"log/slog"
	"os"

	"github.com/rsanheim/plur/internal/buildinfo"
	"github.com/rsanheim/plur/internal/cli"
	"github.com/rsanheim/plur/internal/config"
	"github.com/rsanheim/plur/internal/devprofile"
	"github.com/rsanheim/plur/internal/embedded"
	"github.com/rsanheim/plur/internal/logger"
	"github.com/rsanheim/plur/internal/railsinit"
	"github.com/rsanheim/plur/internal/runner"
	"github.com/rsanheim/plur/internal/runtime"
	"github.com/rsanheim/plur/internal/selfupdate"
	"github.com/rsanheim/plur/internal/term"
	"github.com/rsanheim/plur/internal/watch"
)

const (
	exitError = 1
	exitUsage = 80 // https://github.com/square/exit
)

// app is what the command handlers need: the parsed invocation and the
// configuration that startup resolved from it.
type app struct {
	*cli.Invocation
	globalConfig  *config.GlobalConfig
	runtimeConfig *runtime.RuntimeConfig
}

func main() {
	os.Exit(exitCode(run(os.Args[1:])))
}

func run(argv []string) error {
	inv, err := cli.Parse(argv, os.Stdout)
	if err != nil {
		return err
	}
	if inv.Command == cli.Version {
		fmt.Printf("plur version=%s", buildinfo.GetVersionInfo())
		return nil
	}

	defer devprofile.Stop()
	a, err := start(inv)
	if err != nil {
		return err
	}
	return a.dispatch()
}

// exitCode reports err to the user and returns the exit status for it.
func exitCode(err error) int {
	if err == nil || errors.Is(err, cli.ErrHelp) {
		return 0
	}
	if exit, ok := errors.AsType[runner.ExitCode](err); ok {
		return exit.Code // the run already reported its failures
	}
	if usage, ok := errors.AsType[*cli.UsageError](err); ok {
		fmt.Fprintf(os.Stderr, "plur: error: %v\nRun \"plur --help\" for usage.\n", usage)
		return exitUsage
	}
	if _, ok := errors.AsType[*cli.ConfigError](err); ok {
		fmt.Fprintf(os.Stderr, "Configuration error: %v\n", err)
		return exitError
	}
	fmt.Fprintf(os.Stderr, "Error: %v\n", err)
	return exitError
}

// start sets up logging and profiling, then resolves the configuration.
func start(inv *cli.Invocation) (*app, error) {
	opts := inv.Options
	switch {
	case opts.Debug:
		logger.Init(slog.LevelDebug)
	case opts.Verbose:
		logger.Init(slog.LevelInfo)
	}

	if opts.DevProfile != "" {
		if err := devprofile.Start(opts.DevProfile); err != nil {
			return nil, err
		}
	}

	var configFiles []string
	for _, file := range inv.ConfigFiles {
		configFiles = append(configFiles, file.Path)
		slog.Debug("loaded config", "file", file.Path, "keys", file.Keys)
		if len(file.UnknownKeys) > 0 {
			slog.Debug("unknown config keys", "file", file.Path, "keys", file.UnknownKeys)
		}
	}

	stdoutIsTTY := term.IsStdoutTTY()
	colorOn, colorSource := term.ResolveColor(opts.Color, stdoutIsTTY)
	slog.Debug("color output resolved", "mode", opts.Color, "enabled", colorOn, "source", colorSource)
	formatter := term.ResolveFormatter(term.Formatter(opts.Formatter), stdoutIsTTY)
	slog.Debug("formatter resolved", "requested", opts.Formatter, "formatter", formatter)

	configPaths := config.InitConfigPaths()
	globalConfig := &config.GlobalConfig{
		ColorOutput:   colorOn,
		ColorSource:   colorSource,
		Formatter:     formatter,
		ConfigPaths:   configPaths,
		Debug:         opts.Debug,
		Verbose:       opts.Verbose,
		DryRun:        opts.DryRun,
		WorkerCount:   opts.Workers,
		RuntimeDir:    configPaths.RuntimeDir,
		FirstIs1:      opts.FirstIs1,
		RspecTrace:    opts.RspecTrace,
		RspecSplit:    opts.RspecSplit,
		LoadedConfigs: configFiles,
	}

	if err := validateUniqueWatchNames(inv.WatchMappings, configFiles); err != nil {
		return nil, err
	}
	runtimeConfig, err := runtime.BuildRuntimeConfig(&runtime.CLIInput{
		Use:           opts.Use,
		Jobs:          inv.Jobs,
		WatchMappings: inv.WatchMappings,
		ConfigFiles:   configFiles,
	})
	if err != nil {
		return nil, err
	}
	return &app{Invocation: inv, globalConfig: globalConfig, runtimeConfig: runtimeConfig}, nil
}

func (a *app) dispatch() error {
	switch a.Command {
	case cli.Spec:
		return runSpec(a)
	case cli.WatchRun:
		if err := installWatcher(a, false); err != nil {
			return err
		}
		return runWatch(a)
	case cli.WatchFind:
		return runWatchFind(a)
	case cli.WatchInstall:
		return installWatcher(a, true)
	case cli.ConfigInit:
		return runConfigInit(a.Options)
	case cli.Doctor:
		runDoctorWithConfig(a.globalConfig, a.runtimeConfig)
		return nil
	case cli.Rails:
		return runPerWorkerJob(a, "rails", a.Options.RailsCommand.Args)
	case cli.Rake:
		return runPerWorkerJob(a, "rake", a.Options.RakeCommand.Args)
	case cli.RailsInit:
		return railsinit.Run(a.globalConfig)
	case cli.SelfUpdate:
		return selfupdate.Run(a.Options.Check || a.Options.DryRun)
	default:
		return fmt.Errorf("no handler for command %q", a.Command)
	}
}

func installWatcher(a *app, force bool) error {
	paths := a.globalConfig.ConfigPaths
	return watch.InstallBinary(embedded.Watcher, paths.BinDir, paths.PlurHome, embedded.WatcherVersion(), force)
}

func validateUniqueWatchNames(watches []watch.WatchMapping, sources []string) error {
	seenNames := make(map[string]struct{})
	for _, w := range watches {
		if w.Name == "" {
			continue
		}
		if _, exists := seenNames[w.Name]; exists {
			return fmt.Errorf("configuration error in %v: duplicate watch name %q; named [[watch]] entries must be unique", sources, w.Name)
		}
		seenNames[w.Name] = struct{}{}
	}
	return nil
}

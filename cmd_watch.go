package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/rsanheim/plur/internal/buildinfo"
	"github.com/rsanheim/plur/internal/devprofile"
	"github.com/rsanheim/plur/internal/embedded"
	"github.com/rsanheim/plur/internal/logger"
	"github.com/rsanheim/plur/internal/runtime"
	"github.com/rsanheim/plur/internal/term"
	"github.com/rsanheim/plur/internal/watch"
	"github.com/xo/ox"
)

// IgnorePatterns keeps ox's list parsing for repeated flags and TOML arrays.
type IgnorePatterns []string

// Globs drops empty entries before deciding whether to use the watch defaults.
func (patterns IgnorePatterns) Globs() ([]string, error) {
	var globs []string
	for _, pattern := range patterns {
		if pattern == "" {
			continue
		}
		if !watch.ValidatePattern(pattern) {
			return nil, fmt.Errorf("invalid --ignore pattern %q", pattern)
		}
		globs = append(globs, filepath.ToSlash(pattern))
	}
	if len(globs) == 0 {
		return watch.DefaultIgnorePatterns, nil
	}
	return globs, nil
}

type WatchFlags struct {
	Ignore IgnorePatterns `ox:"Patterns to ignore from watch events (repeatable),key:watch-ignore"`
	Run    struct {
		Timeout  int `ox:"Exit after this many seconds,local,key:watch-run-timeout"`
		Debounce int `ox:"Debounce delay in milliseconds,default:30,local,key:watch-run-debounce"`
	}
}

func (p *PlurCLI) watchCommand() ox.Option {
	live := ox.From(&p.Watch.Run)
	noArgs := ox.ValidArgs(0, 0)
	return ox.Sub(ox.Usage("watch", "Watch for file changes and run tests automatically"), ox.Section(0),
		ox.Banner(""), ox.Spec("[flags]\n  plur watch find <changed-file> [flags]\n  plur watch <command> [flags]"),
		ox.Example(`  plur watch                               # Run tests as files change
  plur watch find spec/calculator_spec.rb  # Preview which tests a change runs`),
		commandSections(), ox.From(&p.Watch), live, noArgs, ox.Exec(p.runWatch),
		ox.Sub(ox.Usage("run", "Run watch mode"), ox.Section(0),
			live, noArgs, ox.Exec(p.runWatch)),
		ox.Sub(ox.Usage("find", "Preview what a file change would run"), ox.Section(0),
			ox.Arg("file-path", "Changed file"), ox.Exec(p.watchFind)),
		ox.Sub(ox.Usage("install", "Install the watcher binary"), ox.Section(1),
			noArgs, ox.Exec(func() error { return p.installWatcher(true) })),
	)
}

func (p *PlurCLI) installWatcher(force bool) error {
	paths := p.globalConfig.ConfigPaths
	return watch.InstallBinary(embedded.Watcher, paths.BinDir, paths.PlurHome, embedded.WatcherVersion(), force)
}

// buildWatchPlanner resolves the inputs both watch commands share: the
// symlink-resolved cwd, global ignore patterns, and the planner that maps
// changed files to job runs. Job selection is deliberately separate so
// watch find can report missing mappings even when no job is selectable.
func (cli *PlurCLI) buildWatchPlanner() (watch.Planner, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return watch.Planner{}, fmt.Errorf("failed to get current directory: %w", err)
	}
	if resolved, err := filepath.EvalSymlinks(cwd); err == nil {
		cwd = resolved
	}

	ignorePatterns, err := cli.Watch.Ignore.Globs()
	if err != nil {
		return watch.Planner{}, err
	}

	return watch.Planner{
		Jobs:           cli.runtimeConfig.Jobs,
		Watches:        cli.runtimeConfig.Watches,
		IgnorePatterns: ignorePatterns,
		CWD:            cwd,
	}, nil
}

func resetTerminal() {
	cmd := exec.Command("stty", "sane")
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	_ = cmd.Run() // Best effort, ignore errors
}

func (cli *PlurCLI) reload(manager *watch.WatcherManager) error {
	fmt.Println("Reloading plur...")
	fmt.Println()

	execPath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("failed to get executable path: %w", err)
	}

	// Must cleanup before exec - defers won't run
	manager.Stop()
	resetTerminal()
	devprofile.Stop()

	args := os.Args
	hasDebugFlag := slices.Contains(args, "--debug") || slices.Contains(args, "-d")
	if logger.IsDebugEnabled() && !hasDebugFlag {
		args = append(args, "--debug")
	}
	if !logger.IsDebugEnabled() && hasDebugFlag {
		args = slices.DeleteFunc(args, func(arg string) bool {
			return arg == "--debug" || arg == "-d"
		})
	}

	// The new process will apply the original -C again.
	if cli.initialDir != "" {
		if err := os.Chdir(cli.initialDir); err != nil {
			return err
		}
	}
	env := os.Environ()
	err = syscall.Exec(execPath, args, env)
	if err != nil {
		return fmt.Errorf("failed to exec new process: %w", err)
	}
	os.Exit(1)
	return nil
}

func printWatchInfo(watchDirs []string) {
	absoluteWatchDirs := make([]string, len(watchDirs))
	for i, dir := range watchDirs {
		absoluteWatchDirs[i], _ = filepath.Abs(dir)
	}
	fmt.Printf("plur %s ready and watching %v\n", buildinfo.GetVersionInfo(), strings.Join(absoluteWatchDirs, ", "))
	fmt.Println()
}

func (cli *PlurCLI) runWatch() error {
	globalConfig, runCmd := cli.globalConfig, &cli.Watch.Run
	if err := cli.installWatcher(false); err != nil {
		return err
	}
	logger.Logger.Info("plur watch starting!", "version", buildinfo.GetVersionInfo())

	planner, err := cli.buildWatchPlanner()
	if err != nil {
		return err
	}

	selected, err := runtime.SelectJobFromRuntimeConfig(cli.runtimeConfig, nil)
	if err != nil {
		return fmt.Errorf("failed to select watch job: %w", err)
	}
	runtime.LogInheritedFields(selected.Name, selected.Inherited)

	if len(planner.Watches) > 0 {
		logger.Logger.Info("Watch configuration loaded", "job", selected.Job.Name, "watch_mappings", len(planner.Watches))
	} else {
		logger.Logger.Info("No watch mappings configured, file changes will not trigger tests")
	}

	debounceDelay := time.Duration(runCmd.Debounce) * time.Millisecond
	logger.Logger.Debug("Debounce delay", "ms", runCmd.Debounce)

	var watchDirs []string
	for _, mapping := range planner.Watches {
		watchDirs = append(watchDirs, mapping.SourceDir())
	}

	logger.Logger.Debug("Watch directories before filtering", "dirs", watchDirs)
	watchDirs, err = watch.FilterDirectories(watchDirs)
	if err != nil {
		return fmt.Errorf("failed to filter watch directories: %w", err)
	}
	logger.Logger.Debug("Watch directories after filtering", "dirs", watchDirs)

	if len(watchDirs) == 0 {
		return errors.New("no directories to watch found in watch mappings")
	}

	logger.Logger.Debug("Global watch ignore patterns", "patterns", planner.IgnorePatterns)

	projectName := "unknown"
	if cwd, err := os.Getwd(); err == nil {
		projectName = filepath.Base(cwd)
	}

	logger.Logger.Info("plur configuration info",
		"project", projectName,
		"directories", watchDirs,
		"job", selected.Job.Name,
		"reason", selected.Reason,
		"watch", fmt.Sprintf("%+v", planner.Watches),
		"debug", globalConfig.Debug,
		"verbose", globalConfig.Verbose,
		"debounce", runCmd.Debounce,
		"timeout", runCmd.Timeout)
	if runCmd.Timeout > 0 {
		logger.Logger.Debug("plur in timeout mode - with auto exit after " + strconv.Itoa(runCmd.Timeout) + " seconds")
	}

	watcherPath, err := watch.GetWatcherBinaryPath(globalConfig.ConfigPaths.BinDir)
	if err != nil {
		return fmt.Errorf("failed to find watcher binary: %w", err)
	}

	manager := watch.NewWatcherManager(&watch.ManagerConfig{
		Directories: watchDirs,
	}, watcherPath)

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)

	return watch.NewController(watch.ControllerConfig{
		Planner:       planner,
		RunAllJob:     watch.JobRun{Job: selected.Job},
		DebounceDelay: debounceDelay,
		Timeout:       time.Duration(runCmd.Timeout) * time.Second,
		Watcher:       manager,
		Signals:       sigChan,
		Stdin:         os.Stdin,
		StdinIsTTY:    term.IsStdinTTY(),
		Stdout:        os.Stdout,
		OnStarted:     func() { printWatchInfo(watchDirs) },
		Reload:        func() error { return cli.reload(manager) },
	}).Run()
}

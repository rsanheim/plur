package main

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strconv"
	"strings"

	"github.com/alecthomas/kong"
	"github.com/rsanheim/plur/internal/buildinfo"
	clihelp "github.com/rsanheim/plur/internal/cli"
	"github.com/rsanheim/plur/internal/config"
	"github.com/rsanheim/plur/internal/devprofile"
	"github.com/rsanheim/plur/internal/embedded"
	"github.com/rsanheim/plur/internal/framework"
	kongtoml "github.com/rsanheim/plur/internal/kongtoml"
	"github.com/rsanheim/plur/internal/logger"
	"github.com/rsanheim/plur/internal/railsinit"
	"github.com/rsanheim/plur/internal/runner"
	"github.com/rsanheim/plur/internal/runtime"
	"github.com/rsanheim/plur/internal/selfupdate"
	"github.com/rsanheim/plur/internal/term"
	"github.com/rsanheim/plur/internal/watch"
)

type SpecCmd struct {
	Patterns        []string `arg:"" optional:"" help:"Spec files or patterns to run (default: spec/**/*_spec.rb)"`
	Tags            []string `help:"Filter RSpec by tag (repeatable)" name:"tag"`
	ExcludePatterns []string `help:"Exclude test files matching glob (repeatable)" name:"exclude-pattern"`
	Auto            bool     `help:"Automatically run bundle install before tests" default:"false"`
	RspecTrace      bool     `help:"Prefix stdout/stderr with source file path (RSpec only)" default:"false" name:"rspec-trace"`
	RspecSplit      bool     `help:"EXPERIMENTAL: split long-running RSpec files across workers" name:"rspec-split" env:"PLUR_RSPEC_SPLIT" default:"false"`
}

type WorkerCount int

func (w WorkerCount) Validate() error {
	if w < 1 {
		return errors.New("workers must be at least 1")
	}
	return nil
}

type WatchCmd struct {
	Run     WatchRunCmd     `cmd:"" default:"withargs" group:"daily" help:"Run watch mode"`
	Install WatchInstallCmd `cmd:"" group:"advanced" help:"Install the watcher binary"`
	Find    WatchFindCmd    `cmd:"" group:"daily" help:"Show what would be executed for a given file change"`

	Ignore []string `help:"Patterns to ignore from watch events (default: .git/**, node_modules/**)" name:"ignore"`
}

type WatchRunCmd struct {
	Timeout  int `help:"Exit after specified seconds (default: run until Ctrl-C)"`
	Debounce int `help:"Debounce delay in milliseconds" default:"30"`
}

func (w *WatchRunCmd) Run(parent *WatchCmd, globals *PlurCLI) error {
	config := globals.globalConfig
	paths := config.ConfigPaths
	if err := watch.InstallBinary(embedded.Watcher, paths.BinDir, paths.PlurHome, embedded.WatcherVersion(), false); err != nil {
		return err
	}
	return runWatchWithConfig(config, w, parent, globals)
}

type DoctorCmd struct{}

func (d *DoctorCmd) Run(parent *PlurCLI) error { //nolint:unparam // Kong requires Run to return error.
	runDoctorWithConfig(parent.globalConfig, parent.runtimeConfig)
	return nil
}

type WatchInstallCmd struct{}

func (w *WatchInstallCmd) Run(globals *PlurCLI) error {
	paths := globals.globalConfig.ConfigPaths
	return watch.InstallBinary(embedded.Watcher, paths.BinDir, paths.PlurHome, embedded.WatcherVersion(), true)
}

type ConfigCmd struct {
	Init ConfigInitCmd `cmd:"" group:"advanced" help:"Generate a starter configuration file"`
}

type RailsInitCmd struct{}

func (r *RailsInitCmd) Run(parent *PlurCLI) error {
	return railsinit.Run(parent.globalConfig)
}

type UpdateCmd struct {
	Check bool `help:"Check for a newer release without installing it"`
}

func (u *UpdateCmd) Run(parent *PlurCLI) error {
	return selfupdate.Run(u.Check || parent.DryRun)
}

type VersionCmd struct{}

func (v *VersionCmd) Run() error {
	printVersion()
	return nil
}

func printVersion() {
	fmt.Printf("plur version=%s", buildinfo.GetVersionInfo())
}

type PlurCLI struct {
	Spec       SpecCmd      `cmd:"" group:"daily" help:"Run tests" default:"withargs"`
	Config     ConfigCmd    `cmd:"" help:"Configuration commands"`
	Doctor     DoctorCmd    `cmd:"" group:"advanced" help:"Diagnose Plur installation and environment"`
	Rails      RailsCmd     `cmd:"" name:"rails" group:"advanced" help:"Run a Rails command once per worker"`
	Rake       RakeCmd      `cmd:"" name:"rake" group:"advanced" help:"Run a Rake task once per worker"`
	RailsInit  RailsInitCmd `cmd:"" name:"rails:init" group:"advanced" help:"Configure a Rails project for parallel testing"`
	SelfUpdate UpdateCmd    `cmd:"" group:"advanced" help:"Update a standalone Plur installation using curl"`
	VersionCmd VersionCmd   `cmd:"" name:"version" group:"advanced" help:"Show version information"`
	Watch      WatchCmd     `cmd:"" help:"Watch for file changes and run tests automatically"`

	ChangeDir  string         `short:"C" help:"Change to directory before running (like git -C)" default:""`
	Color      string         `help:"When to color output: auto (detect terminal), always, or never" enum:"auto,always,never,true,false" env:"PLUR_COLOR" default:"auto"`
	Formatter  term.Formatter `short:"f" help:"How to render the run: auto (progress on a terminal, summary otherwise), progress, or summary" enum:"auto,progress,summary" env:"PLUR_FORMATTER" default:"auto"`
	Debug      bool           `short:"d" help:"Enable debug output (includes verbose)" env:"PLUR_DEBUG" default:"false"`
	DryRun     bool           `help:"Print what would be executed without running" default:"false"`
	FirstIs1   bool           `help:"Start TEST_ENV_NUMBER at 1 instead of empty string (default: true)" negatable:"" default:"true"`
	Use        string         `short:"u" help:"Job to use (overrides autodetection)" default:""`
	Verbose    bool           `short:"v" help:"Enable verbose output for debugging" default:"false"`
	Version    bool           `help:"Show version information"`
	Workers    WorkerCount    `short:"n" help:"Number of parallel workers" env:"PLUR_WORKERS,PARALLEL_TEST_PROCESSORS" default:"4"`
	DevProfile string         `help:"Write CPU, heap, goroutine and goroutine-leak profiles under DIR at exit" hidden:"" name:"dev-profile" env:"PLUR_DEV_PROFILE" placeholder:"DIR"`

	Job           map[string]framework.Job `help:"Job configurations (config file only)" hidden:""`
	WatchMappings []watch.WatchMapping     `help:"Watch mappings (config file only)" hidden:"" name:"watch" toml:"watch"`

	globalConfig  *config.GlobalConfig   `kong:"-"`
	runtimeConfig *runtime.RuntimeConfig `kong:"-"`

	// config files that were attempted (for tracking)
	configFiles []string `kong:"-"`

	// RSpec passthrough args from -- delimiter
	passthroughArgs []string `kong:"-"`
}

func (cli *PlurCLI) Validate() error {
	if err := cli.Workers.Validate(); err != nil {
		return fmt.Errorf("--workers: %w", err)
	}
	return nil
}

func (cli *PlurCLI) AfterApply() error {
	level := slog.LevelWarn
	if cli.Debug {
		level = slog.LevelDebug
	} else if cli.Verbose {
		level = slog.LevelInfo
	}
	logger.Init(level)

	if cli.Version {
		printVersion()
		os.Exit(0)
	}

	if cli.DevProfile != "" {
		if err := devprofile.Start(cli.DevProfile); err != nil {
			return err
		}
	}

	configPaths := config.InitConfigPaths()

	var loadedConfigs []string
	for _, configFile := range cli.configFiles {
		expandedPath := kong.ExpandPath(configFile)
		if _, err := os.Stat(expandedPath); err == nil {
			loadedConfigs = append(loadedConfigs, expandedPath)
		}
	}

	stdoutIsTTY := term.IsStdoutTTY()
	colorOn, colorSource := term.ResolveColor(cli.Color, stdoutIsTTY)
	slog.Debug("color output resolved", "mode", cli.Color, "enabled", colorOn, "source", colorSource)
	formatter := term.ResolveFormatter(cli.Formatter, stdoutIsTTY)
	slog.Debug("formatter resolved", "requested", cli.Formatter, "formatter", formatter)

	cli.globalConfig = &config.GlobalConfig{
		ColorOutput:   colorOn,
		ColorSource:   colorSource,
		Formatter:     formatter,
		ConfigPaths:   configPaths,
		Debug:         cli.Debug,
		Verbose:       cli.Verbose,
		DryRun:        cli.DryRun,
		WorkerCount:   int(cli.Workers),
		RuntimeDir:    configPaths.RuntimeDir,
		FirstIs1:      cli.FirstIs1,
		RspecSplit:    cli.Spec.RspecSplit,
		LoadedConfigs: loadedConfigs,
	}

	if err := validateUniqueWatchNames(cli.WatchMappings, loadedConfigs); err != nil {
		return err
	}

	cliInput := &runtime.CLIInput{
		Use:           cli.Use,
		Jobs:          cli.Job,
		WatchMappings: cli.WatchMappings,
		ConfigFiles:   cli.configFiles,
	}
	runtimeConfig, err := runtime.BuildRuntimeConfig(cliInput)
	if err != nil {
		return err
	}
	cli.runtimeConfig = runtimeConfig

	return nil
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

// handleHelpCommand converts "help" command to "-h" flag for better UX.
func handleHelpCommand(args []string) []string {
	if len(args) > 0 && args[0] == "help" {
		// Replace "help" with "-h"
		newArgs := []string{"-h"}
		// If there are additional args after "help", keep them for subcommand help
		if len(args) > 1 {
			newArgs = append(newArgs, args[1:]...)
		}
		return newArgs
	}
	return args
}

func splitArgsAtDoubleDash(args []string) ([]string, []string) {
	for i, arg := range args {
		if arg == "--" {
			return args[:i], args[i+1:]
		}
	}
	return args, nil
}

// handleEarlyChangeDir pre-parses command line arguments for the -C flag
// and changes the working directory before Kong configuration loading.
// This ensures config files are loaded from the target directory, not the current directory.
//
// Supports formats: -C dir, -C=dir, --change-dir dir, --change-dir=dir
func handleChangeDir(args []string) error {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		var dir string

		// Check for various -C formats
		switch {
		case arg == "-C" || arg == "--change-dir":
			if i+1 < len(args) {
				dir = args[i+1]
				i++ // Skip next arg since we consumed it
			} else {
				return fmt.Errorf("%s flag requires a directory argument", arg)
			}
		case strings.HasPrefix(arg, "-C="):
			dir = strings.TrimPrefix(arg, "-C=")
		case strings.HasPrefix(arg, "--change-dir="):
			dir = strings.TrimPrefix(arg, "--change-dir=")
		}

		if dir != "" {
			if err := os.Chdir(dir); err != nil {
				return fmt.Errorf("failed to change directory to %s: %w", dir, err)
			}
			// Only process the first -C flag
			return nil
		}
	}
	return nil
}

func main() {
	var cli PlurCLI

	// Handle "help" command by converting it to "-h" flag
	args := handleHelpCommand(os.Args[1:])
	args, cli.passthroughArgs = splitArgsAtDoubleDash(args)
	logger.InitFromArgs(args)

	if err := handleChangeDir(args); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	configFiles := []string{"~/.plur.toml", ".plur.toml"}
	if configFile := os.Getenv("PLUR_CONFIG_FILE"); configFile != "" {
		if _, err := os.Stat(configFile); err != nil {
			fmt.Fprintf(os.Stderr, "Error: Config file specified in PLUR_CONFIG_FILE does not exist or is not readable: %s\n", configFile)
			os.Exit(1)
		}
		configFiles = append(configFiles, configFile)
	}

	cli.configFiles = configFiles

	parser, err := kong.New(&cli,
		kong.Name("plur"),
		kong.Description("A fast, parallel test runner and watcher for Ruby/RSpec"),
		kong.ExplicitGroups([]kong.Group{
			{Key: "daily", Title: "Daily commands"},
			{Key: "advanced", Title: "Advanced and setup commands"},
		}),
		kong.ConfigureHelp(kong.HelpOptions{Compact: true, FlagsLast: true}),
		clihelp.ConfigureHelpDetails(),
		kong.Help(clihelp.HelpPrinter),
		kong.Configuration(colorAwareLoader, configFiles...))

	if err != nil {
		fmt.Fprintf(os.Stderr, "Configuration error: %v\n", err)
		os.Exit(1)
	}

	ctx, err := parser.Parse(args)
	parser.FatalIfErrorf(colorFlagHint(err))

	if len(cli.passthroughArgs) > 0 && !commandSupportsPassthrough(ctx.Command()) {
		fmt.Fprintln(os.Stderr, "Error: passthrough args via -- are only supported for the spec, rails, and rake commands")
		devprofile.Stop()
		os.Exit(1)
	}

	err = ctx.Run(ctx)
	devprofile.Stop()
	if err != nil {
		// Check if it's a custom exit code (don't log as error)
		if exitErr, ok := errors.AsType[runner.ExitCode](err); ok {
			os.Exit(exitErr.Code)
		}
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func commandSupportsPassthrough(command string) bool {
	return strings.HasPrefix(command, "spec") || strings.HasPrefix(command, "rails") || strings.HasPrefix(command, "rake")
}

// colorAwareLoader wraps the TOML config loader to keep the color key's
// precedence correct: NO_COLOR outranks config files, and TOML booleans map
// to their string aliases (color = true means "always", false means "never").
func colorAwareLoader(r io.Reader) (kong.Resolver, error) {
	resolver, err := kongtoml.Loader(r)
	if err != nil {
		return nil, err
	}
	return colorConfigResolver{resolver}, nil
}

type colorConfigResolver struct{ kong.Resolver }

func (r colorConfigResolver) Resolve(kctx *kong.Context, parent *kong.Path, flag *kong.Flag) (any, error) {
	value, err := r.Resolver.Resolve(kctx, parent, flag)
	if err != nil || value == nil || flag.Name != "color" {
		return value, err
	}
	if b, isBool := value.(bool); isBool {
		value = strconv.FormatBool(b)
	}
	if _, ok := os.LookupEnv("NO_COLOR"); ok {
		return nil, nil // env outranks the config file for color
	}
	return value, nil
}

// colorFlagHint rewrites kong's generic parse errors for bare --color and
// --no-color into messages that point at --color=auto|always|never. Any other
// error passes through unchanged. (An explicit bad value like --color=purple
// keeps kong's enum error, which already lists the valid choices.)
func colorFlagHint(err error) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "unknown flag --no-color"):
		return usageError("--no-color is no longer supported; use --color=never")
	case strings.Contains(msg, "--color") && strings.Contains(msg, "expected string value"):
		return usageError("--color needs a value; use --color=auto, --color=always, or --color=never")
	}
	return err
}

// usageError is a CLI usage error that reports kong's usage-error exit status
// (80, per https://github.com/square/exit) via kong's ExitCoder interface, so
// rewritten flag errors exit consistently with kong's own parse errors.
type usageError string

func (e usageError) Error() string { return string(e) }
func (e usageError) ExitCode() int { return 80 }

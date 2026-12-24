package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/rsanheim/plur/internal/buildinfo"
	"github.com/rsanheim/plur/internal/cli"
	"github.com/rsanheim/plur/internal/config"
	"github.com/rsanheim/plur/internal/devprofile"
	"github.com/rsanheim/plur/internal/logger"
	"github.com/rsanheim/plur/internal/railsinit"
	"github.com/rsanheim/plur/internal/runner"
	"github.com/rsanheim/plur/internal/runtime"
	"github.com/rsanheim/plur/internal/selfupdate"
	"github.com/rsanheim/plur/internal/term"
	"github.com/rsanheim/plur/internal/watch"
	"github.com/xo/ox"
)

type PlurCLI struct {
	ChangeDir  string `ox:"Change directory before running (like git -C),short:C,spec:DIR,noconfig"`
	Color      string `ox:"When to color output (auto/always/never),default:auto,env:PLUR_COLOR"`
	Formatter  string `ox:"Output format (auto/progress/summary),short:f,default:auto,env:PLUR_FORMATTER"`
	Debug      bool   `ox:"Enable debug output (includes verbose),short:d,env:PLUR_DEBUG"`
	Use        string `ox:"Job to use (overrides autodetection),short:u"`
	Verbose    bool   `ox:"Enable verbose output,short:v"`
	DevProfile string `ox:"Write runtime profiles at exit,hidden,env:PLUR_DEV_PROFILE,spec:DIR"`

	RunFlags
	Spec  SpecFlags
	Watch WatchFlags

	globalConfig    *config.GlobalConfig
	runtimeConfig   *runtime.RuntimeConfig
	passthroughArgs []string
	initialDir      string
}

type RunFlags struct {
	DryRun   bool `ox:"Print what would run without executing it,local"`
	FirstIs1 bool `ox:"Start TEST_ENV_NUMBER at 1 instead of an empty string,name:first-is-1,negatable,default:true,local"`
	Workers  int  `ox:"Number of parallel workers,short:n,env:PLUR_WORKERS,local"`
}

type SpecFlags struct {
	Tags            []string `ox:"Filter RSpec by tag (repeatable),name:tag,local,key:spec-tag"`
	ExcludePatterns []string `ox:"Exclude test files matching glob (repeatable),name:exclude-pattern,local,key:spec-exclude-pattern"`
	Auto            bool     `ox:"Run bundle install before tests,local,key:spec-auto"`
	RspecTrace      bool     `ox:"Prefix RSpec output with the source file path,local,key:spec-rspec-trace"`
	RspecSplit      bool     `ox:"EXPERIMENTAL: split long-running RSpec files across workers,local,key:spec-rspec-split,env:PLUR_RSPEC_SPLIT"`
}

func commandSections() ox.Option {
	return ox.Sections("Daily commands", "Advanced and setup commands")
}

func (p *PlurCLI) command(args []string) (*ox.Context, error) {
	var update struct {
		Check bool `ox:"Check for a newer release without installing it,key:self-update-check"`
	}
	run := ox.From(&p.RunFlags)
	spec := ox.From(&p.Spec)
	noArgs := ox.ValidArgs(0, 0)
	version := func() error {
		fmt.Printf("plur version=%s", buildinfo.GetVersionInfo())
		return ox.ErrExit
	}
	return ox.NewContext(
		ox.Args(args...),
		ox.Interpolate(nil), // Preserve literal $ in TOML defaults.
		ox.Name("plur"),
		ox.Help(ox.InheritedFlags(true), ox.CommandSort(false)),
		ox.Banner("A fast, parallel test runner and watcher for Ruby/RSpec"),
		ox.Spec("[patterns...] [flags]\n  plur <command> [flags]"),
		ox.Example(`  plur                                     # Run the detected test suite
  plur spec/calculator_spec.rb             # Run one file
  plur --dry-run                           # Preview the test plan
  plur watch find spec/calculator_spec.rb  # Preview a watch file change`),
		commandSections(),
		ox.Flags().Hook("version", "Show version information", version),
		ox.From(p), run, spec, ox.Exec(p.runSpec),
		ox.Sub(ox.Usage("spec", "Run tests"), ox.Section(0), ox.Spec("[patterns...] [flags]"),
			run, spec, ox.Exec(p.runSpec)),
		p.watchCommand(),
		ox.Sub(ox.Usage("doctor", "Diagnose Plur installation and environment"), ox.Section(1), run, noArgs,
			ox.Exec(func() { runDoctorWithConfig(p.globalConfig, p.runtimeConfig) })),
		p.workerCommand("rails"), p.workerCommand("rake"),
		ox.Sub(ox.Usage("rails:init", "Configure a Rails project for parallel testing"), ox.Section(1), run, noArgs,
			ox.Exec(func() error { return railsinit.Run(p.globalConfig) })),
		ox.Sub(ox.Usage("config", "Manage configuration"), ox.Section(1),
			ox.Sub(ox.App(new(ConfigInitCmd)), ox.Usage("init", "Generate a starter configuration file"), noArgs)),
		ox.Sub(ox.Usage("self-update", "Update a standalone Plur installation"), ox.Section(1), noArgs, run, ox.From(&update),
			ox.Exec(func() error { return selfupdate.Run(update.Check || p.DryRun) })),
		ox.Sub(ox.Usage("version", "Show version information"), ox.Section(1),
			noArgs, ox.Special("version"), ox.Exec(version)),
		ox.Extend("flag settings", cli.ConfigureFlags),
	)
}

func (p *PlurCLI) parse(args []string) (*ox.Context, error) {
	// ox gives a bool validator the same value for --dry-run and --dry-run=true.
	// Check the spelling only on Plur's side of the passthrough separator.
	for i, arg := range args {
		if arg == "--" {
			args, p.passthroughArgs = args[:i], args[i+1:]
			break
		}
		if strings.HasPrefix(arg, "--dry-run=") {
			return nil, fmt.Errorf("--dry-run: %w", ox.ErrUnexpectedArgument)
		}
	}
	c, err := p.command(args)
	if err != nil {
		return nil, err
	}
	// Split ox's Parse and Fill phases so -C selects the project configuration.
	c.Exec, c.Args, err = ox.Parse(c, c.Root, c.Args)
	if err != nil {
		return nil, err
	}
	if len(p.passthroughArgs) > 0 && !slices.Contains([]string{"plur", "spec", "rails", "rake"}, c.Exec.Name) {
		return nil, errors.New("passthrough args via -- are only supported for the spec, rails, and rake commands")
	}
	if c.Exec.Special != "" || c.Exec.Exec == nil {
		return c, c.Validate()
	}
	// A local flag before a subcommand must also belong to that command.
	for name := range c.Vars {
		if c.Exec.Flag(name, true, false) == nil {
			return nil, fmt.Errorf("--%s is not valid for %s", name, strings.Join(c.Exec.Path(), " "))
		}
	}
	if p.ChangeDir != "" {
		p.initialDir, err = os.Getwd()
		if err != nil {
			return nil, err
		}
		if err := os.Chdir(p.ChangeDir); err != nil {
			return nil, fmt.Errorf("failed to change directory to %s: %w", p.ChangeDir, err)
		}
	}
	debugEnv, _ := strconv.ParseBool(os.Getenv("PLUR_DEBUG"))
	if p.Debug || (c.Vars["debug"] == nil && debugEnv) {
		logger.Init(slog.LevelDebug)
	}
	input, err := cli.LoadConfig(c.Exec)
	if err != nil {
		return nil, err
	}
	if err = c.Fill(c.Exec); err != nil {
		return nil, err
	}
	if err = c.Validate(); err != nil {
		return nil, err
	}
	input.Use = p.Use
	return c, p.configure(input)
}

func (p *PlurCLI) configure(input *runtime.CLIInput) error {
	level := slog.LevelWarn
	if p.Debug {
		level = slog.LevelDebug
	} else if p.Verbose {
		level = slog.LevelInfo
	}
	logger.Init(level)

	if p.DevProfile != "" {
		if err := devprofile.Start(p.DevProfile); err != nil {
			return err
		}
	}
	if err := validateUniqueWatchNames(input.WatchMappings, input.ConfigFiles); err != nil {
		return err
	}
	rc, err := runtime.BuildRuntimeConfig(input)
	if err != nil {
		return err
	}
	p.runtimeConfig = rc
	paths := config.InitConfigPaths()
	tty := term.IsStdoutTTY()
	color, source := term.ResolveColor(p.Color, tty)
	formatter := term.ResolveFormatter(term.Formatter(p.Formatter), tty)
	slog.Debug("color output resolved", "mode", p.Color, "enabled", color, "source", source)
	slog.Debug("formatter resolved", "requested", p.Formatter, "formatter", formatter)
	p.globalConfig = &config.GlobalConfig{
		ColorOutput:   color,
		ColorSource:   source,
		Formatter:     formatter,
		ConfigPaths:   paths,
		Debug:         p.Debug,
		Verbose:       p.Verbose,
		DryRun:        p.DryRun,
		WorkerCount:   p.Workers,
		RuntimeDir:    paths.RuntimeDir,
		FirstIs1:      p.FirstIs1,
		RspecSplit:    p.Spec.RspecSplit,
		LoadedConfigs: input.ConfigFiles,
	}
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

func main() {
	var p PlurCLI
	c, err := p.parse(os.Args[1:])
	if err == nil {
		err = c.Run(context.Background())
	}
	devprofile.Stop()
	if err == nil || errors.Is(err, ox.ErrExit) {
		return
	}
	if exit, ok := errors.AsType[runner.ExitCode](err); ok {
		os.Exit(exit.Code)
	}
	message, status := cli.ErrorMessage(err)
	fmt.Fprintln(os.Stderr, "Error:", message)
	os.Exit(status)
}

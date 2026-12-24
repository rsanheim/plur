// Package cli turns plur's command line, environment and config files into an
// Invocation. It is the only package that knows about the parser, ox.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/rsanheim/plur/internal/framework"
	"github.com/rsanheim/plur/internal/watch"
	"github.com/xo/ox"
)

// Command is the command to run, as a user types it.
type Command string

const (
	Spec         Command = "spec"
	WatchRun     Command = "watch run"
	WatchFind    Command = "watch find"
	WatchInstall Command = "watch install"
	ConfigInit   Command = "config init"
	Doctor       Command = "doctor"
	Rails        Command = "rails"
	Rake         Command = "rake"
	RailsInit    Command = "rails:init"
	SelfUpdate   Command = "self-update"
	Version      Command = "version"
)

// Options holds the value of every flag. A flag that the command does not take
// keeps its zero value.
type Options struct {
	ChangeDir  []string
	Color      string
	Formatter  string
	Debug      bool
	DryRun     bool
	FirstIs1   bool
	Use        string
	Verbose    bool
	Workers    int
	DevProfile string
	Help       bool
	Version    bool

	// spec
	Tags            []string
	ExcludePatterns []string
	Auto            bool
	RspecTrace      bool
	RspecSplit      bool

	// watch
	Ignore   []string
	Timeout  int
	Debounce int

	// self-update
	Check bool

	// config init
	Force    bool
	Global   bool
	Template string
}

// Invocation is one fully resolved run of plur.
type Invocation struct {
	Command     Command
	Args        []string // operands, in order
	Passthrough []string // everything after the first --
	Options     Options

	ConfigFiles   []ConfigFile // the files that were read; a later one wins
	Jobs          map[string]framework.Job
	WatchMappings []watch.WatchMapping
}

// ErrHelp means that Parse wrote help to stdout and there is nothing to run.
var ErrHelp = errors.New("help requested")

// Parse resolves argv. It applies -C to the process before it looks for config
// files. An error is ErrHelp, a *UsageError, a *ConfigError, or a plain error
// for a problem with -C or PLUR_CONFIG_FILE.
func Parse(argv []string, stdout io.Writer) (*Invocation, error) {
	home, _ := os.UserHomeDir() // without a home there is no ~/.plur.toml
	return parse(argv, stdout, home)
}

func parse(argv []string, stdout io.Writer, home string) (*Invocation, error) {
	args, passthrough := splitPassthrough(argv)
	inv := &Invocation{Passthrough: passthrough}

	c, err := ox.NewContext(append(commandTree(&inv.Options, args), ox.Pipe(nil, stdout, io.Discard))...)
	if err != nil {
		return nil, fmt.Errorf("invalid command tree: %w", err)
	}
	c.Interpolate = nil // a $ in a path or a value is only a $

	// ox gap: a FlagError does not say which command rejected the flag
	failed := c.Root
	c.Continue = func(cmd *ox.Command, _ error) bool {
		failed = cmd
		return cmd.OnErr == ox.OnErrContinue
	}

	typed, operands, err := ox.Parse(c, c.Root, args)
	switch {
	case err != nil:
		return nil, flagError(failed, err)
	case typed.Special == "help":
		c.Exec, c.Args = typed, operands
		if err := c.Run(context.Background()); !errors.Is(err, ox.ErrExit) {
			return nil, err
		}
		return nil, ErrHelp
	case inv.Options.Help:
		if _, err := typed.HelpContext(c).WriteTo(stdout); err != nil {
			return nil, err
		}
		return nil, ErrHelp
	}

	if err := checkSubcommand(typed, operands); err != nil {
		return nil, err
	}
	cmd := defaultCommand(typed)
	inv.Command, inv.Args = commandName(cmd), operands
	if err := checkScope(c, cmd); err != nil {
		return nil, err
	}
	if len(passthrough) > 0 && !slices.Contains([]Command{Spec, Rails, Rake}, inv.Command) {
		return nil, usageErrorf(cmd, "passthrough args via -- are only supported for the spec, rails, and rake commands")
	}
	if err := cmd.Validate(operands); err != nil {
		return nil, operandError(cmd, operands, err)
	}
	if inv.Options.Version {
		inv.Command = Version
		return inv, nil
	}

	for _, dir := range inv.Options.ChangeDir {
		if dir == "" {
			continue // like git -C
		}
		if err := os.Chdir(dir); err != nil {
			return nil, fmt.Errorf("failed to change directory to %s: %w", dir, err)
		}
	}
	if err := inv.loadConfig(c.Root, home); err != nil {
		return nil, err
	}
	// Env, config files and defaults, for the flags that were not typed.
	if err := c.Fill(cmd); err != nil {
		return nil, fillError(err)
	}
	return inv, nil
}

// splitPassthrough splits args at the first --.
// ox gap: ox joins the words after -- to the operands.
func splitPassthrough(args []string) (before, after []string) {
	if i := slices.Index(args, "--"); i >= 0 {
		return args[:i], args[i+1:]
	}
	return args, nil
}

// defaultCommand returns the command that cmd stands for: `plur` is
// `plur spec`, and `plur watch` is `plur watch run`.
// ox gap: ox has no default subcommand.
func defaultCommand(cmd *ox.Command) *ox.Command {
	switch strings.Join(cmd.Path(), " ") {
	case "":
		return cmd.Command("spec")
	case "watch":
		return cmd.Command("run")
	}
	return cmd
}

func commandName(cmd *ox.Command) Command {
	return Command(strings.Join(cmd.Path(), " "))
}

// checkSubcommand rejects a command group without one of its commands, such as
// `plur watch bogus` or a bare `plur config`.
func checkSubcommand(cmd *ox.Command, operands []string) error {
	if cmd.Parent == nil || len(cmd.Commands) == 0 {
		return nil
	}
	if len(operands) > 0 {
		return unknownCommandError(cmd, operands[0])
	}
	if defaultCommand(cmd) == cmd {
		var names []string
		for _, sub := range cmd.Commands {
			names = append(names, sub.Name)
		}
		return usageErrorf(cmd, "expected a command: %s", strings.Join(names, ", "))
	}
	return nil
}

// checkScope rejects a flag that was typed before a command that does not take
// it, such as `plur --tag slow doctor`. Only typed flags count, so env and
// config values never trip it.
// ox gap: ox checks a flag only against the command it was typed after.
func checkScope(c *ox.Context, cmd *ox.Command) error {
	for _, g := range allFlags(c.Root) {
		if v, ok := c.Vars[g.Name]; ok && v.WasSet() && cmd.Flag(g.Name, true, false) == nil {
			return unknownFlagError(cmd, "--"+g.Name)
		}
	}
	return nil
}

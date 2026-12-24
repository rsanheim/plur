// Package cli turns plur's command line, environment and config files into an
// Invocation. It is the only package that knows about the parser, ox.
package cli

import (
	"cmp"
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

// Invocation is one fully resolved run of plur.
type Invocation struct {
	Command     Command
	Passthrough []string // everything after the first --
	Options     Options

	ConfigFiles   []ConfigFile // the files that were read; a later one wins
	Jobs          map[string]framework.Job
	WatchMappings []watch.WatchMapping
}

// ErrHelp means that Parse wrote help to stdout and there is nothing to run.
var ErrHelp error = ox.ErrExit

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

	c, err := commandTree(&inv.Options, stdout)
	if err != nil {
		return nil, fmt.Errorf("invalid command tree: %w", err)
	}

	args = cutAtMissingValue(c.Root, args)

	c.Exec, c.Args, err = ox.Parse(c, c.Root, args)
	if errors.Is(err, ErrHelp) {
		return nil, ErrHelp
	}
	if err != nil {
		return nil, flagError(err)
	}
	// an operand of `plur` is a path, so `plur spec/` is no typo of `plur spec`
	if s, ok := errors.AsType[*ox.SuggestionError](c.Exec.Suggest(c.Args...)); ok && c.Exec != c.Root {
		return nil, &UsageError{fmt.Errorf("%w, did you mean %q?", s, s.Command.Name)}
	}
	c.Exec = defaultCommand(c.Exec)
	if err := c.Validate(); err != nil {
		return nil, &UsageError{err}
	}
	if c.Exec.Special == "help" || len(c.Exec.Commands) > 0 { // `plur help`, `plur config`
		return nil, cmp.Or(c.Run(context.Background()), ErrHelp)
	}

	inv.Command = Command(strings.Join(c.Exec.Path(), " "))
	if len(passthrough) > 0 && !slices.Contains([]Command{Spec, Rails, Rake}, inv.Command) {
		return nil, &UsageError{errors.New("passthrough args via -- are only supported for the spec, rails, and rake commands")}
	}
	if inv.Options.Version || inv.Command == Version {
		inv.Command = Version
		return inv, nil // the version needs no config
	}

	if dir := inv.Options.ChangeDir; dir != "" {
		if err := os.Chdir(dir); err != nil {
			return nil, fmt.Errorf("failed to change directory to %s: %w", dir, err)
		}
	}
	if err := inv.loadConfig(c.Root, home); err != nil {
		return nil, err
	}
	// Env, config files and defaults, for the flags that were not typed.
	if err := c.Fill(c.Exec); err != nil {
		return nil, &ConfigError{err}
	}
	if n := inv.Options.Workers; n < 1 {
		return nil, &UsageError{fmt.Errorf("workers must be at least 1, not %d", n)}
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

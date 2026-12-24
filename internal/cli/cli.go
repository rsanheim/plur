// Package cli turns plur's command line, environment and config files into an
// Invocation. It is the only package that knows about the parser, ox.
package cli

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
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

	c, err := ox.NewContext(append(commandTree(&inv.Options), ox.Pipe(nil, stdout, io.Discard))...)
	if err != nil {
		return nil, fmt.Errorf("invalid command tree: %w", err)
	}
	// No default and no config path of plur holds a variable, and a $ in the
	// path of PLUR_CONFIG_FILE is literal.
	c.Interpolate = nil

	args, nextFlag := cutAtMissingValue(c.Root, args)
	// Continue is where ox names the command that rejected a flag. The parse
	// goes on after a bad value, because a later --help wins.
	var failed error
	c.Continue = func(cmd *ox.Command, err error) bool {
		if cmd.OnErr == ox.OnErrContinue {
			return true
		}
		failed = cmp.Or(failed, flagError(cmd, err, nextFlag))
		fe, ok := errors.AsType[*ox.FlagError](err)
		return ok && fe.Kind == ox.ErrInvalidValue
	}

	typed, operands, err := ox.Parse(c, c.Root, args)
	switch {
	case err != nil:
		return nil, cmp.Or(failed, err)
	case typed.Special == "help":
		cmd, err := helpTopic(c.Root, operands)
		if err != nil {
			return nil, err
		}
		return nil, writeHelp(c, cmd, stdout)
	case inv.Options.Help:
		return nil, writeHelp(c, typed, stdout)
	case failed != nil:
		return nil, failed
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
	if inv.Options.Version || inv.Command == Version {
		inv.Command = Version
		return inv, nil // the version needs no config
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

// cutAtMissingValue cuts args where the value of a flag should be but the next
// word is a flag, as in `--tag --dry-run`, so that ox reports a missing value.
// It also returns that word.
// ox gap: ox takes any next word as the value.
func cutAtMissingValue(root *ox.Command, args []string) (before []string, nextFlag string) {
	for i, word := range args {
		if i == 0 || !looksLikeFlag(word) {
			continue
		}
		g := takesNextWord(root, args[i-1])
		if g == nil {
			continue
		}
		if _, err := strconv.Atoi(word); err == nil && g.Type == ox.IntT {
			continue // a negative number
		}
		return args[:i], word
	}
	return args, ""
}

// takesNextWord returns the flag in word that takes the next word as its value:
// `--tag`, `-n` or `-vn`, but not `--tag=x`, `-n4` or `-v`. A name takes a
// value in every command or in none, so the command does not matter.
func takesNextWord(root *ox.Command, word string) *ox.Flag {
	if !looksLikeFlag(word) {
		return nil
	}
	flags := allFlags(root)
	if name, long := strings.CutPrefix(word, "--"); long {
		i := slices.IndexFunc(flags, func(g *ox.Flag) bool { return g.Name == name && !g.NoArg })
		if i < 0 {
			return nil
		}
		return flags[i]
	}
	for rest := word[1:]; rest != ""; rest = rest[1:] {
		i := slices.IndexFunc(flags, func(g *ox.Flag) bool { return g.Short == rest[:1] })
		switch {
		case i < 0:
			return nil
		case !flags[i].NoArg && len(rest) == 1:
			return flags[i]
		case !flags[i].NoArg:
			return nil
		}
	}
	return nil
}

func looksLikeFlag(s string) bool { return len(s) > 1 && s[0] == '-' }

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
// it, such as `plur --tag slow doctor`. It runs before c.Fill, so c.Vars has
// typed flags only, and env and config values never trip it.
// ox gap: ox checks a flag only against the command it was typed after.
func checkScope(c *ox.Context, cmd *ox.Command) error {
	for _, g := range allFlags(c.Root) {
		if _, typed := c.Vars[g.Name]; typed && cmd.Flag(g.Name, true, false) == nil {
			return unknownFlagError(cmd, "--"+g.Name)
		}
	}
	return nil
}

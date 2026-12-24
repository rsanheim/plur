package cli

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/xo/ox"
)

// UsageError is a mistake on the command line.
type UsageError struct {
	Message string
	Help    string // the command that shows the relevant help
}

func (e *UsageError) Error() string { return e.Message }

// ConfigError is a config file or an environment variable that plur cannot use.
type ConfigError struct{ err error }

func (e *ConfigError) Error() string { return e.err.Error() }
func (e *ConfigError) Unwrap() error { return e.err }

func usageErrorf(cmd *ox.Command, format string, args ...any) *UsageError {
	return &UsageError{
		Message: fmt.Sprintf(format, args...),
		Help:    strings.Join(cmd.Tree(), " ") + " --help",
	}
}

// flagError words an error of ox.Parse. cmd is the command that was being
// parsed. The kind, the flag and the value come from the fields of ox.FlagError.
func flagError(cmd *ox.Command, err error) error {
	fe, ok := errors.AsType[*ox.FlagError](err)
	if !ok {
		return usageErrorf(cmd, "%v", err)
	}
	if fe.Flag == nil {
		return unknownFlagError(cmd, fe.Arg)
	}
	if fe.Flag.Local {
		cmd = defaultCommand(cmd) // the help that lists the flag
	}

	name := "--" + fe.Flag.Name
	noValue := fe.Kind == ox.ErrMissingArgument || tookNextFlag(fe)
	numErr, isNumErr := errors.AsType[*strconv.NumError](err)
	switch {
	case errors.Is(err, errTooFewWorkers):
		return usageErrorf(cmd, "%s: %v", name, errTooFewWorkers)
	case noValue && fe.Flag.Name == "change-dir":
		return fmt.Errorf("%s flag requires a directory argument", fe.Arg)
	case noValue && fe.Flag.Name == "color":
		return usageErrorf(cmd, "--color needs a value; use --color=auto, --color=always, or --color=never")
	case noValue && fe.Value != "":
		return usageErrorf(cmd, "%s needs a value, but got %q", name, fe.Value)
	case noValue:
		return usageErrorf(cmd, "%s needs a value", name)
	case len(fe.Flag.Allowed) > 0:
		// Spec holds the documented values. Allowed also has aliases, such as --color=true.
		choices := strings.ReplaceAll(fe.Flag.Spec, "|", ", ")
		return usageErrorf(cmd, "%s must be one of %s, but got %q", name, choices, fe.Value)
	case isNumErr:
		return usageErrorf(cmd, "%s: %s", name, conversionMessage(numErr))
	}
	return usageErrorf(cmd, "%s: %v", name, fe.Err)
}

// tookNextFlag reports whether the bad value of a flag is the next word of the
// command line and looks like a flag, as in `--color --dry-run`.
func tookNextFlag(fe *ox.FlagError) bool {
	return looksLikeFlag(fe.Value) && !strings.HasSuffix(fe.Word, fe.Value)
}

func looksLikeFlag(s string) bool { return len(s) > 1 && s[0] == '-' }

// fillError words an error of ox's Context.Fill, which names the flag and the
// variable or file. It replaces the strconv text that a bad number ends with.
func fillError(err error) error {
	if numErr, ok := errors.AsType[*strconv.NumError](err); ok {
		where := strings.TrimSuffix(err.Error(), numErr.Error())
		return &ConfigError{errors.New(where + conversionMessage(numErr))}
	}
	return &ConfigError{err}
}

func conversionMessage(err *strconv.NumError) string {
	if err.Func == "ParseBool" {
		return fmt.Sprintf("%q is not true or false", err.Num)
	}
	return fmt.Sprintf("%q is not a whole number", err.Num)
}

func unknownFlagError(cmd *ox.Command, arg string) error {
	if arg == "--no-color" {
		return usageErrorf(cmd, "--no-color is no longer supported; use --color=never")
	}
	name, long := strings.CutPrefix(arg, "--")
	if !long {
		return usageErrorf(cmd, "unknown flag %s", arg)
	}
	if owner := flagOwner(cmd, name); owner != nil {
		return usageErrorf(cmd, "%s is a flag of %q, not %q", arg,
			strings.Join(owner.Tree(), " "), strings.Join(cmd.Tree(), " "))
	}
	// ox gap: ox suggests commands, not flags, but its completion finds them
	if matches, _ := defaultCommand(cmd).CompFlags(name, false, false, false); len(matches) > 0 {
		return usageErrorf(cmd, "unknown flag %s, did you mean %q?", arg, matches[0].Name)
	}
	return usageErrorf(cmd, "unknown flag %s", arg)
}

// flagOwner returns the command that defines the flag, if there is one.
func flagOwner(cmd *ox.Command, name string) *ox.Command {
	root := cmd
	for root.Parent != nil {
		root = root.Parent
	}
	for _, owner := range allCommands(root) {
		if g := owner.Flag(name, false, false); g != nil && !g.Local {
			return owner
		}
	}
	return nil
}

func unknownCommandError(parent *ox.Command, name string) error {
	path := strings.Join(parent.Tree(), " ")
	if suggestion, ok := errors.AsType[*ox.SuggestionError](parent.Suggest(name)); ok {
		return usageErrorf(parent, "unknown command %q for %q, did you mean %q?", name, path, suggestion.Command.Name)
	}
	return usageErrorf(parent, "unknown command %q for %q", name, path)
}

// operandError words an error of ox's Command.Validate.
func operandError(cmd *ox.Command, operands []string, err error) error {
	n := len(cmd.Positional)
	switch {
	case errors.Is(err, ox.ErrMissingArgument):
		return usageErrorf(cmd, "expected <%s>", cmd.Positional[len(operands)].Flag.Name)
	case errors.Is(err, ox.ErrInvalidArgCount) && len(operands) > n:
		return usageErrorf(cmd, "unexpected argument %q", operands[n])
	}
	return usageErrorf(cmd, "%v", err)
}

package cli

import (
	"errors"
	"os"
	"strings"

	"github.com/rsanheim/plur/internal/config"
	"github.com/xo/ox"
)

// ConfigureFlags adds constraints that struct tags cannot express.
func ConfigureFlags(root *ox.Command) error {
	root.SubSpecial("help").Section = 1
	if err := ox.Apply(root.Flag("color", false, false), ox.Valid("auto", "always", "never", "true", "false")); err != nil {
		return err
	}
	if err := ox.Apply(root.Flag("formatter", false, false), ox.Valid("auto", "progress", "summary")); err != nil {
		return err
	}
	flags := declaredFlags(root)
	validateValue := rejectFlagValues(root, flags)
	for _, f := range flags {
		switch {
		case f.Name == "workers":
			f.Def = int(config.DefaultWorkerCount)
			if _, ok := os.LookupEnv(f.EnvVar); !ok {
				f.EnvVar = "PARALLEL_TEST_PROCESSORS"
			}
			f.Valid = append(f.Valid, validateWorkers)
		case f.Name == "tag":
			f.Valid = append(f.Valid, validateTag)
		case f.Type == ox.StringT || (f.Type == ox.SliceT && f.Elem == ox.StringT):
			f.Valid = append(f.Valid, validateValue)
		}
	}
	return nil
}

// WalkFlags includes parents. For registration we want each declaration once.
func declaredFlags(cmd *ox.Command) []*ox.Flag {
	var flags []*ox.Flag
	if cmd.Flags != nil {
		flags = append(flags, cmd.Flags.Flags...)
	}
	for _, sub := range cmd.Commands {
		flags = append(flags, declaredFlags(sub)...)
	}
	return flags
}

func validateWorkers(v any) error {
	n, _ := v.(int)
	return config.WorkerCount(n).Validate()
}

func validateTag(v any) error {
	if tag, ok := v.(string); ok && strings.HasPrefix(tag, "--") {
		return errors.New("tags cannot start with --")
	}
	return nil
}

// A missing string value must never turn a preview into a real run.
func rejectFlagValues(root *ox.Command, flags []*ox.Flag) func(any) error {
	names := make(map[string]bool)
	for _, f := range flags {
		names["--"+f.Name] = true
		if f.Short != "" {
			names["-"+f.Short] = true
		}
		for _, name := range root.NegatedNames(f) {
			names["--"+name] = true
		}
	}
	return func(v any) error {
		value, _ := v.(string)
		if name, _, _ := strings.Cut(value, "="); names[name] {
			return errors.New("expected a value before " + name)
		}
		return nil
	}
}

// ErrorMessage preserves Plur's usage status and actionable hints.
func ErrorMessage(err error) (string, int) {
	const usage = 80
	fe, isFlag := errors.AsType[*ox.FlagError](err)
	if isFlag {
		switch {
		case fe.Arg == "--no-color":
			return "--no-color is no longer supported; use --color=never", usage
		case fe.Kind == ox.ErrMissingArgument && fe.Arg == "--color":
			return "--color needs a value; use --color=auto, --color=always, or --color=never", usage
		case fe.Kind == ox.ErrMissingArgument && fe.Flag.Name == "change-dir":
			return fe.Arg + " flag requires a directory argument", 1
		}
	}
	if isFlag || errors.Is(err, ox.ErrInvalidArgCount) || errors.Is(err, ox.ErrMissingArgument) || errors.Is(err, ox.ErrUnknownCommand) {
		if details, ok := err.(interface{ ErrorDetails() string }); ok {
			return strings.TrimRight(err.Error()+details.ErrorDetails(), "\n"), usage
		}
		return err.Error(), usage
	}
	return err.Error(), 1
}

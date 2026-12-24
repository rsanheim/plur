package cli

import (
	"errors"
	"fmt"

	"github.com/xo/ox"
)

// UsageError is a mistake on the command line.
type UsageError struct{ Err error }

func (e *UsageError) Error() string { return e.Err.Error() }
func (e *UsageError) Unwrap() error { return e.Err }

// ConfigError is a config file or an environment variable that plur cannot use.
type ConfigError struct{ Err error }

func (e *ConfigError) Error() string { return e.Err.Error() }
func (e *ConfigError) Unwrap() error { return e.Err }

// flagError replaces the message of ox where plur has a better hint.
func flagError(err error) error {
	fe, ok := errors.AsType[*ox.FlagError](err)
	switch noValue := ok && fe.Kind == ox.ErrMissingArgument; {
	case ok && fe.Arg == "--no-color":
		err = errors.New("--no-color is no longer supported; use --color=never")
	case noValue && fe.Flag.Name == "color":
		err = errors.New("--color needs a value; use --color=auto, --color=always, or --color=never")
	case noValue && fe.Flag.Name == "change-dir":
		return fmt.Errorf("%s flag requires a directory argument", fe.Arg)
	}
	return &UsageError{err}
}

package cli

import (
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/xo/ox"
	"golang.org/x/term"
)

const rootExamples = `  plur                                     # Run the detected test suite
  plur spec/calculator_spec.rb             # Run one file
  plur --dry-run                           # Preview the test plan
  plur watch find spec/calculator_spec.rb  # Preview a watch file change`

const rootFooter = `Run "plur spec --help" for the flags that select tests, such as --tag.
Run "plur <command> --help" for more information on a command.`

const watchExamples = `  plur watch                               # Watch files and run matching tests
  plur watch find spec/calculator_spec.rb  # Preview which tests a change runs`

const railsBanner = `Run a Rails command once per worker

Runs the configured rails job once per worker, appending the given arguments
literally. Each worker gets PARALLEL_TEST_GROUPS and TEST_ENV_NUMBER in its
environment.

Put plur flags before or after the command args. Use -- to pass flags through
to rails unchanged.`

const railsExamples = `  plur rails db:test:prepare
  plur rails db:test:prepare -n 4
  plur rails db:migrate -n 4 -- --trace`

const rakeBanner = `Run a Rake task once per worker

Runs the configured rake job once per worker, appending the given arguments
literally. Each worker gets PARALLEL_TEST_GROUPS and TEST_ENV_NUMBER in its
environment.

Put plur flags before or after the command args. Use -- to pass flags through
to rake unchanged.`

const rakeExamples = `  plur rake db:setup -n 4
  plur rake -n 1 -- --tasks`

// finishHelp adds the help command and sets the layout of every help page.
func finishHelp(root *ox.Command) error {
	for _, cmd := range allCommands(root) {
		help, ok := cmd.Help.(*ox.CommandHelp)
		if !ok {
			return fmt.Errorf("command %s: unexpected help type %T", cmd.Name, cmd.Help)
		}
		help.Command = helpView(root, cmd)
		help.CommandSort = false
		help.CommandSections = []string{daily: "Daily commands", advanced: "Advanced and setup commands"}
		help.InheritedFlags = true
	}
	return ox.NewHelp(root, ox.Hidden(true))
}

// helpView returns cmd as its help page shows it. plur lists every command
// that runs, such as `watch run`, where ox lists the direct subcommands, and it
// keeps the flags of a parent command, such as --ignore, out of the global ones.
func helpView(root, cmd *ox.Command) *ox.Command {
	view := *cmd
	view.Commands = nil
	for _, sub := range allCommands(cmd)[1:] {
		if len(sub.Commands) == 0 {
			view.Commands = append(view.Commands, &ox.Command{
				Name: strings.Join(sub.Path(), " "), Usage: sub.Usage, Section: sub.Section,
			})
		}
	}
	if cmd != root {
		// ox gap: ox misaligns wrapped text in a section where no flag has a
		// short name, so -h, --help goes with the command's own flags
		view.Flags = ox.Flags()
		for g := range cmd.WalkFlags(true, true) {
			if !slices.Contains(root.Flags.Flags, g) {
				view.Flags.With(g)
			}
		}
		view.Flags.With(root.Flag("help", false, false))
	}
	return &view
}

// helpTopic returns the command that `plur help <words>` asks about. A wrong
// word is an error, where the help command of ox shows the nearest command.
func helpTopic(root *ox.Command, words []string) (*ox.Command, error) {
	cmd := root
	for _, word := range words {
		if len(cmd.Commands) == 0 {
			break // an operand, as in `plur help spec a_spec.rb`
		}
		next := cmd.Command(word)
		if next == nil {
			return nil, unknownCommandError(cmd, word)
		}
		cmd = next
	}
	return cmd, nil
}

// writeHelp writes the help page of cmd. It returns ErrHelp when that worked.
func writeHelp(c *ox.Context, cmd *ox.Command, stdout io.Writer) error {
	// ox leaves the width of the terminal to the program
	ox.DefaultWrapWidth = min(max(columns(stdout), 72), 120)
	if _, err := cmd.HelpContext(c).WriteTo(stdout); err != nil {
		return err
	}
	return ErrHelp
}

// columns returns the width of the terminal, or 95, the width that ox uses, when
// there is no terminal.
func columns(stdout io.Writer) int {
	if n, err := strconv.Atoi(os.Getenv("COLUMNS")); err == nil {
		return n
	}
	if f, ok := stdout.(*os.File); ok {
		if n, _, err := term.GetSize(int(f.Fd())); err == nil && n > 0 {
			return n
		}
	}
	return 95
}

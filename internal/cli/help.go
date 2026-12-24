package cli

import (
	"fmt"
	"slices"
	"strings"

	"github.com/xo/ox"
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

// helpView returns cmd as its help page shows it.
// ox gap: ox lists direct subcommands only, so `watch run` would be missing
// from the root page, and it calls every inherited flag global, even --ignore.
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
		view.Flags = ox.Flags()
		for g := range cmd.WalkFlags(true, true) {
			if !slices.Contains(root.Flags.Flags, g) {
				view.Flags.With(g)
			}
		}
	}
	return &view
}

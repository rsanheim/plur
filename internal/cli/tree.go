package cli

import (
	"cmp"
	"errors"
	"io"
	"os"
	"strings"

	"github.com/xo/ox"
)

var errTooFewWorkers = errors.New("workers must be at least 1")

// commandTree builds the command line that Options declares, and adds what a
// struct cannot express.
func commandTree(o *Options, stdout io.Writer) (*ox.Context, error) {
	c, err := ox.NewContext(ox.App(o), ox.Pipe(nil, stdout, io.Discard))
	if err != nil {
		return nil, err
	}
	apply := func(v any, opts ...ox.Option) { err = errors.Join(err, ox.Apply(v, opts...)) }
	share := func(to *ox.Command, g *ox.Flag, opts ...ox.Option) {
		dup := *g
		apply(&dup, opts...)
		to.Flags.With(&dup)
	}
	root, watch := c.Root, c.Root.Command("watch")
	flag := func(name string) *ox.Flag { return root.Flag(name, false, false) }

	apply(flag("color"), ox.Valid("auto", "always", "never", "true", "false"))
	if _, ok := os.LookupEnv("NO_COLOR"); ok {
		apply(flag("color"), ox.NoConfig()) // NO_COLOR outranks config files, but not --color or PLUR_COLOR
	}
	apply(flag("formatter"), ox.Valid("auto", "progress", "summary"))
	if _, ok := os.LookupEnv("PLUR_WORKERS"); !ok {
		// ox gap: a flag reads one environment variable. A default of ${env::NAME}
		// reads a second one, but a config file would win over it.
		apply(flag("workers"), ox.EnvVar("PARALLEL_TEST_PROCESSORS"))
	}
	// ox gap: ox.Valid takes a list of values, and no option takes a rule
	flag("workers").Valid = append(flag("workers").Valid, func(v any) error {
		if n, ok := v.(int); ok && n < 1 {
			return errTooFewWorkers
		}
		return nil
	})
	for _, g := range allFlags(root) {
		if list, ok := map[string]*[]string{"tag": &o.Tags, "exclude-pattern": &o.ExcludePatterns, "ignore": &o.Ignore}[g.Name]; ok {
			g.Binds = []ox.Binder{&listVar{list: list}}
		}
	}

	// ox gap: ox has no default subcommand. So `plur` takes the flags of
	// `plur spec`, and `plur watch` those of `plur watch run`. Env and config
	// files fill the subcommand only.
	for _, g := range root.Command("spec").Flags.Flags {
		share(root, g, ox.Local(), ox.NoEnv(), ox.NoConfig(), ox.Hidden(true))
	}
	for _, g := range watch.Command("run").Flags.Flags {
		share(watch, g, ox.Local(), ox.NoEnv(), ox.NoConfig())
	}
	// These do nothing in watch mode. They still parse, but its help omits them.
	for _, name := range []string{"dry-run", "first-is-1", "workers"} {
		share(watch, flag(name), ox.Hidden(true))
	}

	err = errors.Join(err, ox.ApplyPost(root, ox.Help(ox.CommandSort(false), ox.InheritedFlags(true))),
		// the Usage section of a doc comment is one line
		ox.ApplyPost(root, ox.Spec("[patterns...] [flags]\n  plur <command> [flags]")),
		ox.ApplyPost(watch, ox.Spec("[flags]\n  plur watch find <changed-file> [flags]\n  plur watch <command> [flags]")))

	for _, cmd := range allCommands(root) {
		if len(cmd.Commands) == 0 && len(cmd.Positional) == 0 && cmd.Special == "" {
			apply(cmd, ox.ValidArgs(0, 0))
		}
		if help, ok := cmd.Help.(*ox.CommandHelp); ok {
			help.Command = helpView(cmd)
			help.Banner = cmp.Or(help.Banner, cmd.Usage)
		}
	}
	return c, err
}

// helpView returns cmd with every command below it that runs, such as
// `watch run`, where the help of ox lists the direct subcommands.
func helpView(cmd *ox.Command) *ox.Command {
	view := *cmd
	view.Commands = nil
	for _, sub := range allCommands(cmd)[1:] {
		if len(sub.Commands) == 0 && sub.Special == "" {
			run := *sub
			run.Name = strings.Join(sub.Path(), " ")
			view.Commands = append(view.Commands, &run)
		}
	}
	return &view
}

// allCommands lists cmd and every command below it.
func allCommands(cmd *ox.Command) []*ox.Command {
	all := []*ox.Command{cmd}
	for _, sub := range cmd.Commands {
		all = append(all, allCommands(sub)...)
	}
	return all
}

// allFlags lists every flag definition of cmd and the commands below it.
func allFlags(cmd *ox.Command) []*ox.Flag {
	var all []*ox.Flag
	for _, c := range allCommands(cmd) {
		if c.Flags != nil {
			all = append(all, c.Flags.Flags...)
		}
	}
	return all
}

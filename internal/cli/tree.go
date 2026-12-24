package cli

import (
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/rsanheim/plur/internal/runner"
	"github.com/xo/ox"
)

const summary = "A fast, parallel test runner and watcher for Ruby/RSpec"

// Sections of the command list in help.
const (
	daily = iota
	advanced
)

// commandTree is plur's whole command line. The flags write to o. args are the
// words that will be parsed.
func commandTree(o *Options, args []string) []ox.Option {
	b := flagBuilder{o, args}

	patterns := ox.Arg("patterns", "Spec files or patterns to run (default: spec/**/*_spec.rb)", ox.SliceT, ox.Optional())
	noArgs := ox.ValidArgs(0, 0)

	return []ox.Option{
		ox.Usage("plur", summary),
		ox.Banner(summary),
		ox.Spec("[patterns...] [flags]\n  plur <command> [flags]"),
		ox.Example(rootExamples),
		ox.Footer(rootFooter),
		b.global().With(hidden(asDefault(b.spec()))...),
		patterns,

		command("spec", "Run tests", daily,
			ox.Spec("[patterns...] [flags]"), b.spec(), patterns),

		command("config", "Configuration commands", advanced,
			ox.Spec("<command> [flags]"),
			ox.Footer(`Run "plur config <command> --help" for more information on a command.`),
			command("init", "Generate a starter configuration file", advanced, b.configInit(), noArgs)),

		command("doctor", "Diagnose Plur installation and environment", advanced, noArgs),
		command("rails", "Run a Rails command once per worker", advanced,
			ox.Banner(railsBanner), ox.Example(railsExamples), ox.Spec("[args...] [flags]"),
			ox.Arg("args", "Rails command arguments to run once per worker", ox.SliceT, ox.Optional())),
		command("rake", "Run a Rake task once per worker", advanced,
			ox.Banner(rakeBanner), ox.Example(rakeExamples), ox.Spec("[args...] [flags]"),
			ox.Arg("args", "Rake task arguments to run once per worker", ox.SliceT, ox.Optional())),
		command("rails:init", "Configure a Rails project for parallel testing", advanced, noArgs),
		command("self-update", "Update a standalone Plur installation", advanced, b.selfUpdate(), noArgs),
		command("version", "Show version information", advanced, noArgs),

		command("watch", "Watch for file changes and run tests automatically", daily,
			ox.Spec("[flags]\n  plur watch find <changed-file> [flags]\n  plur watch <command> [flags]"),
			ox.Example(watchExamples),
			ox.Footer(`Run "plur watch <command> --help" for more information on a command.`),
			b.watch().With(asDefault(b.watchRun())...),
			command("run", "Run watch mode", daily, b.watchRun(), noArgs),
			command("find", "Show what would be executed for a given file change", daily,
				ox.Spec("<file-path> [flags]"),
				ox.Arg("file-path", "File path to check for watch mappings")),
			command("install", "Install the watcher binary", advanced, noArgs)),

		ox.Extend("help", finishHelp),
	}
}

// command declares a subcommand. An option in opts replaces a default here.
func command(name, usage string, section int, opts ...ox.Option) ox.Option {
	return ox.Sub(append([]ox.Option{
		ox.Usage(name, usage), ox.Section(section), ox.Banner(usage), ox.Spec("[flags]"),
	}, opts...)...)
}

// flagBuilder makes the flag sets. Every call returns new flags, because ox
// needs a separate definition for each command that takes a flag.
type flagBuilder struct {
	o    *Options
	args []string
}

func (b flagBuilder) global() *ox.FlagSet {
	o := b.o
	color := []ox.Option{ox.Spec("auto|always|never"), ox.Default("auto"), ox.EnvVar("PLUR_COLOR"),
		ox.Valid("auto", "always", "never", "true", "false"), ox.Bind(&o.Color)}
	if _, ok := os.LookupEnv("NO_COLOR"); ok {
		color = append(color, ox.NoConfig()) // NO_COLOR outranks config files, but not --color or PLUR_COLOR
	}
	return b.finish(ox.Flags().
		Bool("help", "Show help", ox.Short("h"), ox.NoConfig(), ox.Bind(&o.Help)).
		Slice("change-dir", "Change to directory before running (like git -C)",
			ox.Short("C"), ox.Spec("DIR"), ox.NoConfig(), ox.Bind(&o.ChangeDir)).
		String("color", "When to color output; auto detects a terminal ($PLUR_COLOR)", color...).
		String("formatter", "How to render the run; auto is progress on a terminal, summary otherwise ($PLUR_FORMATTER)",
			ox.Short("f"), ox.Spec("auto|progress|summary"), ox.Default("auto"), ox.EnvVar("PLUR_FORMATTER"),
			ox.Valid("auto", "progress", "summary"), ox.Bind(&o.Formatter)).
		Bool("debug", "Enable debug output (includes verbose) ($PLUR_DEBUG)",
			ox.Short("d"), ox.EnvVar("PLUR_DEBUG"), ox.Bind(&o.Debug)).
		Bool("dry-run", "Print what would be executed without running", ox.Bind(&o.DryRun)).
		Bool("first-is-1", "Start TEST_ENV_NUMBER at 1 instead of empty string (default: true)",
			ox.Default(true), ox.Negatable(true), ox.Bind(&o.FirstIs1)).
		String("use", "Job to use (overrides autodetection)", ox.Short("u"), ox.Spec("JOB"), ox.Bind(&o.Use)).
		Bool("verbose", "Enable verbose output for debugging", ox.Short("v"), ox.Bind(&o.Verbose)).
		Bool("version", "Show version information", ox.NoConfig(), ox.Bind(&o.Version)).
		Int("workers", "Number of parallel workers ($PLUR_WORKERS, $PARALLEL_TEST_PROCESSORS)",
			ox.Short("n"), ox.Spec("N"), ox.Default(runner.DefaultWorkerCount),
			ox.EnvVar(firstEnv("PLUR_WORKERS", "PARALLEL_TEST_PROCESSORS")), ox.Bind(&o.Workers)).
		String("dev-profile", "Write CPU, heap, goroutine and goroutine-leak profiles under DIR at exit ($PLUR_DEV_PROFILE)",
			ox.Hidden(true), ox.Spec("DIR"), ox.EnvVar("PLUR_DEV_PROFILE"), ox.Bind(&o.DevProfile)))
}

func (b flagBuilder) spec() *ox.FlagSet {
	o := b.o
	return b.finish(ox.Flags().
		Slice("tag", "Filter RSpec by tag (repeatable)", ox.Spec("TAG"), ox.Split(","), ox.Bind(&o.Tags)).
		Slice("exclude-pattern", "Exclude test files matching glob (repeatable)",
			ox.Spec("GLOB"), ox.Split(","), ox.Bind(&o.ExcludePatterns)).
		Bool("auto", "Automatically run bundle install before tests", ox.Bind(&o.Auto)).
		Bool("rspec-trace", "Prefix stdout/stderr with source file path (RSpec only)", ox.Bind(&o.RspecTrace)).
		Bool("rspec-split", "EXPERIMENTAL: split slow files across workers ($PLUR_RSPEC_SPLIT)",
			ox.EnvVar("PLUR_RSPEC_SPLIT"), ox.Bind(&o.RspecSplit)))
}

// watch returns the flags of the whole watch family. It hides the global flags
// that do nothing there; they still parse.
func (b flagBuilder) watch() *ox.FlagSet {
	flags := b.finish(ox.Flags().
		Slice("ignore", "Patterns to ignore from watch events (default: .git/**, node_modules/**)",
			ox.Spec("GLOB"), ox.Split(","), ox.Key("", "watch-ignore"), ox.Bind(&b.o.Ignore)))
	unused := slices.DeleteFunc(b.global().Flags, func(g *ox.Flag) bool {
		return !slices.Contains([]string{"dry-run", "first-is-1", "workers"}, g.Name)
	})
	return flags.With(hidden(unused)...)
}

func (b flagBuilder) watchRun() *ox.FlagSet {
	return b.finish(ox.Flags().
		Int("timeout", "Exit after specified seconds (default: run until Ctrl-C)", ox.Spec("SECONDS"), ox.Bind(&b.o.Timeout)).
		Int("debounce", "Debounce delay in milliseconds", ox.Spec("MS"), ox.Default(30), ox.Bind(&b.o.Debounce)))
}

func (b flagBuilder) configInit() *ox.FlagSet {
	return b.finish(ox.Flags().
		Bool("force", "Overwrite existing config file", ox.NoConfig(), ox.Bind(&b.o.Force)).
		Bool("global", "Create global config in home directory", ox.NoConfig(), ox.Bind(&b.o.Global)).
		String("template", "Template to use", ox.Spec("simple|rails|minitest"), ox.Default("simple"),
			ox.NoConfig(), ox.Bind(&b.o.Template)))
}

func (b flagBuilder) selfUpdate() *ox.FlagSet {
	return b.finish(ox.Flags().
		Bool("check", "Check for a newer release without installing it", ox.NoConfig(), ox.Bind(&b.o.Check)))
}

var errTooFewWorkers = errors.New("workers must be at least 1")

// finish adds what plur wants from every flag and ox has no option for.
func (b flagBuilder) finish(flags *ox.FlagSet) *ox.FlagSet {
	for _, g := range flags.Flags {
		// ox gap: the default key of a subcommand's flag starts with the
		// command, so `plur` and `plur spec` would read different keys
		if g.Keys == nil {
			g.Keys = map[string]string{"": g.Name}
		}
		// ox gap: ox reads `--tag --dry-run` as the tag "--dry-run"
		if g.Type == ox.StringT || g.Type == ox.SliceT {
			g.Valid = append(g.Valid, func(v any) error {
				if s := fmt.Sprint(v); looksLikeFlag(s) && slices.Contains(b.args, s) {
					return errors.New("looks like a flag")
				}
				return nil
			})
		}
		// ox gap: ox.Valid takes a list of values, not a rule
		if g.Name == "workers" {
			g.Valid = append(g.Valid, func(v any) error {
				if n, ok := v.(int); ok && n < 1 {
					return errTooFewWorkers
				}
				return nil
			})
		}
	}
	return flags
}

// asDefault prepares the flags of a default command for the parent that stands
// for it. The parent takes them on the command line only. Env and config files
// fill the default command, so `plur doctor` never fails on PLUR_RSPEC_SPLIT.
func asDefault(flags *ox.FlagSet) []*ox.Flag {
	for _, g := range flags.Flags {
		g.Local, g.NoConfig, g.EnvVar = true, true, ""
	}
	return flags.Flags
}

func hidden(flags []*ox.Flag) []*ox.Flag {
	for _, g := range flags {
		g.Hidden = true
	}
	return flags
}

// firstEnv returns the first variable that is set.
// ox gap: a flag reads one environment variable.
func firstEnv(names ...string) string {
	for _, name := range names {
		if _, ok := os.LookupEnv(name); ok {
			return name
		}
	}
	return names[0]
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

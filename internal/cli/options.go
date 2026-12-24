package cli

//go:generate go run github.com/xo/ox/cmd/oxdoc

// Options holds the value of every flag and argument of plur. ox builds the
// command line from it: a field is a flag, and the doc comments here are the
// help. Run go generate after a change to them. A flag that the command does
// not take keeps its zero value.
//
// Usage:
// plur [patterns...] [flags]
//
// Description:
// A fast, parallel test runner and watcher for Ruby/RSpec
//
// Examples:
//
//	plur                                     # Run the detected test suite
//	plur spec/calculator_spec.rb             # Run one file
//	plur --dry-run                           # Preview the test plan
//	plur watch find spec/calculator_spec.rb  # Preview a watch file change
//
// Command sections:
//
//	Daily commands
//	Advanced and setup commands
//
// Footer:
//
//	Run "plur spec --help" for the flags that select tests, such as --tag.
//	Run "plur <command> --help" for more information on a command.
type Options struct {
	// Show help
	Help bool `ox:",short:h,noconfig"`
	// Change to directory before running (like git -C)
	ChangeDir []string `ox:",short:C,spec:DIR,noconfig"`
	// When to color output; auto detects a terminal ($PLUR_COLOR)
	Color string `ox:",spec:auto|always|never,default:auto,env:PLUR_COLOR"`
	// How to render the run; auto is progress on a terminal, summary otherwise ($PLUR_FORMATTER)
	Formatter string `ox:",short:f,spec:auto|progress|summary,default:auto,env:PLUR_FORMATTER"`
	// Enable debug output (includes verbose) ($PLUR_DEBUG)
	Debug bool `ox:",short:d,env:PLUR_DEBUG"`
	// Print what would be executed without running
	DryRun bool `ox:""`
	// Start TEST_ENV_NUMBER at 1 instead of empty string (default: true)
	FirstIs1 bool `ox:",name:first-is-1,default:true,negatable"`
	// Job to use (overrides autodetection)
	Use string `ox:",short:u,spec:JOB"`
	// Enable verbose output for debugging
	Verbose bool `ox:",short:v"`
	// Show version information
	Version bool `ox:",noconfig"`
	// Number of parallel workers ($PLUR_WORKERS, $PARALLEL_TEST_PROCESSORS)
	Workers int `ox:",short:n,spec:N,default:4,env:PLUR_WORKERS"`
	// Write CPU, heap, goroutine and goroutine-leak profiles under DIR at exit ($PLUR_DEV_PROFILE)
	DevProfile string `ox:",hidden,spec:DIR,env:PLUR_DEV_PROFILE"`

	SpecCommand
	WatchCommand
	ConfigCommand
	RailsCommand
	RakeCommand
	SelfUpdateCommand
}

// Commands lists the commands in the order of the help.
func (o *Options) Commands() []any {
	return []any{
		&o.SpecCommand, &o.ConfigCommand, new(DoctorCommand), &o.RailsCommand, &o.RakeCommand,
		new(RailsInitCommand), &o.SelfUpdateCommand, new(VersionCommand), &o.WatchCommand,
	}
}

// SpecCommand is the default command. The keys keep its flags at the top level
// of a config file, where ox would look for spec.tag.
//
// Description:
// Run tests
//
// Usage:
// plur spec [patterns...] [flags]
//
// Section:
// 0
type SpecCommand struct {
	// Spec files or patterns to run (default: spec/**/*_spec.rb)
	Patterns []string `ox:",arg,optional"`
	// Filter RSpec by tag (repeatable, comma-separated)
	Tags []string `ox:",name:tag,key:tag,spec:TAG"`
	// Exclude test files matching glob (repeatable, comma-separated)
	ExcludePatterns []string `ox:",name:exclude-pattern,key:exclude-pattern,spec:GLOB"`
	// Automatically run bundle install before tests
	Auto bool `ox:",key:auto"`
	// Prefix stdout/stderr with source file path (RSpec only)
	RspecTrace bool `ox:",key:rspec-trace"`
	// EXPERIMENTAL: split long-running RSpec files across workers ($PLUR_RSPEC_SPLIT)
	RspecSplit bool `ox:",key:rspec-split,env:PLUR_RSPEC_SPLIT"`
}

// WatchCommand stands for `watch run`.
//
// Description:
// Watch for file changes and run tests automatically
//
// Examples:
//
//	plur watch                               # Watch files and run matching tests
//	plur watch find spec/calculator_spec.rb  # Preview which tests a change runs
//
// Command sections:
//
//	Daily commands
//	Advanced and setup commands
//
// Footer:
//
//	Run "plur watch <command> --help" for more information on a command.
type WatchCommand struct {
	// Patterns to ignore from watch events, comma-separated (default: .git/**, node_modules/**)
	Ignore []string `ox:",key:watch-ignore,spec:GLOB"`

	WatchRunCommand
	WatchFindCommand
}

func (w *WatchCommand) Commands() []any {
	return []any{&w.WatchRunCommand, &w.WatchFindCommand, new(WatchInstallCommand)}
}

// Description:
// Run watch mode
//
// Section:
// 0
type WatchRunCommand struct {
	// Exit after specified seconds (default: run until Ctrl-C)
	Timeout int `ox:",key:timeout,spec:SECONDS"`
	// Debounce delay in milliseconds
	Debounce int `ox:",key:debounce,spec:MS,default:30"`
}

// Description:
// Show what would be executed for a given file change
//
// Usage:
// plur watch find <file-path> [flags]
//
// Section:
// 0
type WatchFindCommand struct {
	// File path to check for watch mappings
	FilePath string `ox:",arg"`
}

// Description:
// Install the watcher binary
//
// Section:
// 1
type WatchInstallCommand struct{}

// Description:
// Configuration commands
//
// Usage:
// plur config <command> [flags]
//
// Command sections:
//
//	Daily commands
//	Advanced and setup commands
//
// Footer:
//
//	Run "plur config <command> --help" for more information on a command.
type ConfigCommand struct{ ConfigInitCommand }

func (c *ConfigCommand) Commands() []any { return []any{&c.ConfigInitCommand} }

// Description:
// Generate a starter configuration file
//
// Section:
// 1
type ConfigInitCommand struct {
	// Overwrite existing config file
	Force bool `ox:",noconfig"`
	// Create global config in home directory
	Global bool `ox:",noconfig"`
	// Template to use
	Template string `ox:",spec:simple|rails|minitest,default:simple,noconfig"`
}

// Description:
// Diagnose Plur installation and environment
//
// Section:
// 1
type DoctorCommand struct{}

// Description:
// Run a Rails command once per worker
//
// Usage:
// plur rails [args...] [flags]
//
// Banner:
//
//	Run a Rails command once per worker
//
//	Runs the configured rails job once per worker, appending the given arguments
//	literally. Each worker gets PARALLEL_TEST_GROUPS and TEST_ENV_NUMBER in its
//	environment.
//
//	Put plur flags before or after the command args. Use -- to pass flags through
//	to rails unchanged.
//
// Examples:
//
//	plur rails db:test:prepare
//	plur rails db:test:prepare -n 4
//	plur rails db:migrate -n 4 -- --trace
//
// Section:
// 1
type RailsCommand struct {
	// Rails command arguments to run once per worker
	Args []string `ox:",arg,optional"`
}

// Description:
// Run a Rake task once per worker
//
// Usage:
// plur rake [args...] [flags]
//
// Banner:
//
//	Run a Rake task once per worker
//
//	Runs the configured rake job once per worker, appending the given arguments
//	literally. Each worker gets PARALLEL_TEST_GROUPS and TEST_ENV_NUMBER in its
//	environment.
//
//	Put plur flags before or after the command args. Use -- to pass flags through
//	to rake unchanged.
//
// Examples:
//
//	plur rake db:setup -n 4
//	plur rake -n 1 -- --tasks
//
// Section:
// 1
type RakeCommand struct {
	// Rake task arguments to run once per worker
	Args []string `ox:",arg,optional"`
}

// Description:
// Configure a Rails project for parallel testing
//
// Usage:
// plur rails:init [flags]
//
// Section:
// 1
type RailsInitCommand struct{}

// Description:
// Update a standalone Plur installation
//
// Section:
// 1
type SelfUpdateCommand struct {
	// Check for a newer release without installing it
	Check bool `ox:",noconfig"`
}

// Description:
// Show version information
//
// Section:
// 1
type VersionCommand struct{}

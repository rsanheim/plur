package cli

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rsanheim/plur/internal/runner"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// isolate gives the test an empty project directory and home, and no plur
// settings in the environment. It returns the home.
func isolate(t *testing.T) string {
	t.Helper()
	for _, name := range []string{
		"PLUR_COLOR", "PLUR_FORMATTER", "PLUR_DEBUG", "PLUR_WORKERS", "PARALLEL_TEST_PROCESSORS",
		"PLUR_RSPEC_SPLIT", "PLUR_DEV_PROFILE", "PLUR_CONFIG_FILE", "NO_COLOR", "COLUMNS",
	} {
		t.Setenv(name, "") // restores the variable after the test
		require.NoError(t, os.Unsetenv(name))
	}
	t.Chdir(t.TempDir())
	return t.TempDir()
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
}

func mustParse(t *testing.T, home, line string) *Invocation {
	t.Helper()
	inv, err := parse(strings.Fields(line), io.Discard, home)
	require.NoError(t, err)
	return inv
}

func usageMessage(t *testing.T, home, line string) *UsageError {
	t.Helper()
	_, err := parse(strings.Fields(line), io.Discard, home)
	var usage *UsageError
	require.ErrorAs(t, err, &usage)
	return usage
}

func TestGeneratedDocsAreCurrent(t *testing.T) {
	out := filepath.Join(t.TempDir(), "oxdoc_gen.go")
	output, err := exec.Command("go", "run", "github.com/xo/ox/cmd/oxdoc", "-o", out, ".").CombinedOutput()
	require.NoError(t, err, string(output))
	want, err := os.ReadFile(out)
	require.NoError(t, err)
	got, err := os.ReadFile("oxdoc_gen.go")
	require.NoError(t, err)
	assert.Equal(t, string(want), string(got), "run go generate ./internal/cli")
}

type acceptedCase struct {
	line string
	want Command
	args []string
	tail []string
	opts func(*Options)
}

func TestParseAccepts(t *testing.T) {
	for _, tt := range []acceptedCase{
		{line: "", want: Spec},
		{line: "--dry-run", want: Spec, opts: func(o *Options) { o.DryRun = true }},
		{line: "spec", want: Spec},
		{line: "--verbose spec", want: Spec, opts: func(o *Options) { o.Verbose = true }},
		{line: "spec --verbose", want: Spec, opts: func(o *Options) { o.Verbose = true }},
		{line: "--verbose watch find a.rb", want: WatchFind, args: []string{"a.rb"}, opts: func(o *Options) { o.Verbose = true }},
		{line: "watch find a.rb --verbose", want: WatchFind, args: []string{"a.rb"}, opts: func(o *Options) { o.Verbose = true }},
		{line: "spec/ --color=never", want: Spec, args: []string{"spec/"}, opts: func(o *Options) { o.Color = "never" }},
		{line: "spec/a.rb[1:1,1:2] --verbose", want: Spec, args: []string{"spec/a.rb[1:1,1:2]"}, opts: func(o *Options) { o.Verbose = true }},
		{line: "--rspec-split", want: Spec, opts: func(o *Options) { o.RspecSplit = true }},
		{line: "spec --rspec-split", want: Spec, opts: func(o *Options) { o.RspecSplit = true }},
		{line: "--tag slow a.rb --tag fast", want: Spec, args: []string{"a.rb"}, opts: func(o *Options) { o.Tags = []string{"slow", "fast"} }},
		{line: "spec a.rb --tag slow --tag fast", want: Spec, args: []string{"a.rb"}, opts: func(o *Options) { o.Tags = []string{"slow", "fast"} }},
		{line: "--tag watch a.rb", want: Spec, args: []string{"a.rb"}, opts: func(o *Options) { o.Tags = []string{"watch"} }},
		{line: "a.rb watch -n 2", want: Spec, args: []string{"a.rb", "watch"}, opts: func(o *Options) { o.Workers = 2 }},
		{line: "--use rspec spec a.rb", want: Spec, args: []string{"a.rb"}, opts: func(o *Options) { o.Use = "rspec" }},
		{line: "a.rb -f summary -- --seed 1 --tag fast", want: Spec, args: []string{"a.rb"}, tail: []string{"--seed", "1", "--tag", "fast"}, opts: func(o *Options) { o.Formatter = "summary" }},
		{line: "-- --verbose", want: Spec, tail: []string{"--verbose"}},
		{line: "-- watch --timeout 2", want: Spec, tail: []string{"watch", "--timeout", "2"}},
		{line: "rails db:migrate -n 3 -- --trace", want: Rails, args: []string{"db:migrate"}, tail: []string{"--trace"}, opts: func(o *Options) { o.Workers = 3 }},
		{line: "-n 3 rails db:migrate -- --trace", want: Rails, args: []string{"db:migrate"}, tail: []string{"--trace"}, opts: func(o *Options) { o.Workers = 3 }},
		{line: "rake db:drop db:create RAILS_ENV=test", want: Rake, args: []string{"db:drop", "db:create", "RAILS_ENV=test"}},
		{line: "rake -n 1 -- --tasks", want: Rake, tail: []string{"--tasks"}, opts: func(o *Options) { o.Workers = 1 }},
		{line: "rails db:prepare --no-first-is-1", want: Rails, args: []string{"db:prepare"}, opts: func(o *Options) { o.FirstIs1 = false }},
		{line: "watch", want: WatchRun},
		{line: "watch --timeout 2", want: WatchRun, opts: func(o *Options) { o.Timeout = 2 }},
		{line: "watch run --timeout 2", want: WatchRun, opts: func(o *Options) { o.Timeout = 2 }},
		{line: "watch --ignore log find a.rb", want: WatchFind, args: []string{"a.rb"}, opts: func(o *Options) { o.Ignore = []string{"log"} }},
		{line: "watch find a.rb --ignore log", want: WatchFind, args: []string{"a.rb"}, opts: func(o *Options) { o.Ignore = []string{"log"} }},
		{line: "watch install", want: WatchInstall},
		{line: "doctor --verbose", want: Doctor, opts: func(o *Options) { o.Verbose = true }},
		{line: "rails:init", want: RailsInit},
		{line: "doctor --", want: Doctor},
		{line: "--verbose rails --verbose", want: Rails, opts: func(o *Options) { o.Verbose = true }},
		{line: "-n 2 rails -n 3", want: Rails, opts: func(o *Options) { o.Workers = 3 }},
		{line: "spec --tag a,b", want: Spec, opts: func(o *Options) { o.Tags = []string{"a", "b"} }},
		{line: "--tag=a,b", want: Spec, opts: func(o *Options) { o.Tags = []string{"a", "b"} }},
		{line: "--dry-run=false spec", want: Spec},
		{line: "--verbose=false watch run", want: WatchRun},
		{line: "--tag slow spec a.rb", want: Spec, args: []string{"a.rb"}, opts: func(o *Options) { o.Tags = []string{"slow"} }},
		{line: "watch --ignore a --timeout 5", want: WatchRun, opts: func(o *Options) { o.Ignore = []string{"a"}; o.Timeout = 5 }},
		{line: "watch --ignore a run --ignore b", want: WatchRun, opts: func(o *Options) { o.Ignore = []string{"a", "b"} }},
		{line: "--tag slow -- --tag x", want: Spec, tail: []string{"--tag", "x"}, opts: func(o *Options) { o.Tags = []string{"slow"} }},
		{line: "spec a.rb -- -- --seed 3", want: Spec, args: []string{"a.rb"}, tail: []string{"--", "--seed", "3"}},
		{line: "watch find --ignore x a.rb -v", want: WatchFind, args: []string{"a.rb"}, opts: func(o *Options) { o.Ignore = []string{"x"}; o.Verbose = true }},
		{line: "--tag slow spec --tag fast a.rb", want: Spec, args: []string{"a.rb"}, opts: func(o *Options) { o.Tags = []string{"slow", "fast"} }},
		{line: "--rspec-split spec a.rb", want: Spec, args: []string{"a.rb"}, opts: func(o *Options) { o.RspecSplit = true }},
		{line: "watch --timeout 2 run", want: WatchRun, opts: func(o *Options) { o.Timeout = 2 }},
		{line: "watch --ignore a,b run", want: WatchRun, opts: func(o *Options) { o.Ignore = []string{"a", "b"} }},
		{line: "--verbose spec/a.rb", want: Spec, args: []string{"spec/a.rb"}, opts: func(o *Options) { o.Verbose = true }},
		{line: "spec/a.rb --verbose", want: Spec, args: []string{"spec/a.rb"}, opts: func(o *Options) { o.Verbose = true }},
		{line: "spec/a.rb spec/b.rb -n 2", want: Spec, args: []string{"spec/a.rb", "spec/b.rb"}, opts: func(o *Options) { o.Workers = 2 }},
		{line: "--tag slow --verbose a.rb", want: Spec, args: []string{"a.rb"}, opts: func(o *Options) { o.Tags = []string{"slow"}; o.Verbose = true }},
		{line: "-n 3 spec/a.rb spec/b.rb", want: Spec, args: []string{"spec/a.rb", "spec/b.rb"}, opts: func(o *Options) { o.Workers = 3 }},
		{line: "--formatter=summary --dry-run", want: Spec, opts: func(o *Options) { o.DryRun = true; o.Formatter = "summary" }},
		{line: "watch --ignore a find file.rb --ignore b", want: WatchFind, args: []string{"file.rb"}, opts: func(o *Options) { o.Ignore = []string{"a", "b"} }},
		{line: "spec --tag slow --tag fast a.rb", want: Spec, args: []string{"a.rb"}, opts: func(o *Options) { o.Tags = []string{"slow", "fast"} }},
		{line: "watch --timeout 2 --verbose", want: WatchRun, opts: func(o *Options) { o.Timeout = 2; o.Verbose = true }},
		{line: "--tag slow --rspec-split spec spec/a.rb", want: Spec, args: []string{"spec/a.rb"}, opts: func(o *Options) { o.RspecSplit = true; o.Tags = []string{"slow"} }},
		{line: "spec --rspec-split --tag slow spec/a.rb", want: Spec, args: []string{"spec/a.rb"}, opts: func(o *Options) { o.RspecSplit = true; o.Tags = []string{"slow"} }},
		{line: "--dry-run rails db:test:prepare -n4", want: Rails, args: []string{"db:test:prepare"}, opts: func(o *Options) { o.DryRun = true }},
		{line: "-n8", want: Spec, opts: func(o *Options) { o.Workers = 8 }},
		{line: "spec a.rb -n8", want: Spec, args: []string{"a.rb"}, opts: func(o *Options) { o.Workers = 8 }},
		{line: "-vn8 rails db:test:prepare", want: Rails, args: []string{"db:test:prepare"}, opts: func(o *Options) { o.Workers = 8; o.Verbose = true }},
		{line: "--workers=8", want: Spec, opts: func(o *Options) { o.Workers = 8 }},
		{line: "-v --dry-run", want: Spec, opts: func(o *Options) { o.DryRun = true; o.Verbose = true }},
		{line: "-fsummary", want: Spec, opts: func(o *Options) { o.Formatter = "summary" }},
		{line: "-urspec spec/a.rb", want: Spec, args: []string{"spec/a.rb"}, opts: func(o *Options) { o.Use = "rspec" }},
		{line: "-vn 8", want: Spec, opts: func(o *Options) { o.Workers = 8; o.Verbose = true }},
		{line: "-n 8 rails db:prepare", want: Rails, args: []string{"db:prepare"}, opts: func(o *Options) { o.Workers = 8 }},
		{line: "-n8 watch find a.rb", want: WatchFind, args: []string{"a.rb"}, opts: func(o *Options) { o.Workers = 8 }},

		// flags between operands, and = after a short flag
		{line: "a.rb -n 3 b.rb", want: Spec, args: []string{"a.rb", "b.rb"}, opts: func(o *Options) { o.Workers = 3 }},
		{line: "spec a.rb --workers 3 b.rb", want: Spec, args: []string{"a.rb", "b.rb"}, opts: func(o *Options) { o.Workers = 3 }},
		{line: "rails db:migrate -n 3 db:seed", want: Rails, args: []string{"db:migrate", "db:seed"}, opts: func(o *Options) { o.Workers = 3 }},
		{line: "-n=8", want: Spec, opts: func(o *Options) { o.Workers = 8 }},

		{line: "--debug watch run --timeout 2", want: WatchRun, opts: func(o *Options) { o.Debug = true; o.Timeout = 2 }},
		{line: "watch run --timeout 2 --debug", want: WatchRun, opts: func(o *Options) { o.Debug = true; o.Timeout = 2 }},
		{line: "watch --debounce 5", want: WatchRun, opts: func(o *Options) { o.Debounce = 5 }},
		{line: "watch install --ignore a", want: WatchInstall, opts: func(o *Options) { o.Ignore = []string{"a"} }},
		{line: "watch --dry-run", want: WatchRun, opts: func(o *Options) { o.DryRun = true }},
		{line: "--debug=false", want: Spec},
		{line: "--first-is-1=false", want: Spec, opts: func(o *Options) { o.FirstIs1 = false }},
		{line: "-n 2 -n 6", want: Spec, opts: func(o *Options) { o.Workers = 6 }},
		{line: "--color=true", want: Spec, opts: func(o *Options) { o.Color = "true" }},
		{line: "--tag=-x", want: Spec, opts: func(o *Options) { o.Tags = []string{"-x"} }},
		{line: "--tag=-v -v", want: Spec, opts: func(o *Options) { o.Tags = []string{"-v"}; o.Verbose = true }},
		{line: "--tag - -v", want: Spec, opts: func(o *Options) { o.Tags = []string{"-"}; o.Verbose = true }},
		{line: "watch --timeout -1 -v", want: WatchRun, opts: func(o *Options) { o.Timeout = -1; o.Verbose = true }},
		{line: "--exclude-pattern a,b --exclude-pattern c", want: Spec, opts: func(o *Options) { o.ExcludePatterns = []string{"a", "b", "c"} }},
		{line: "--auto --rspec-trace", want: Spec, opts: func(o *Options) { o.Auto = true; o.RspecTrace = true }},
		{line: "--dev-profile prof doctor", want: Doctor, opts: func(o *Options) { o.DevProfile = "prof" }},
		{line: "self-update --check", want: SelfUpdate, opts: func(o *Options) { o.Check = true }},
		{line: "config init", want: ConfigInit, opts: func(o *Options) { o.Template = "simple" }},
		{line: "config init --force --global --template rails", want: ConfigInit,
			opts: func(o *Options) { o.Force = true; o.Global = true; o.Template = "rails" }},
	} {
		t.Run(tt.line, func(t *testing.T) {
			inv := mustParse(t, isolate(t), tt.line)

			want := Options{Color: "auto", Formatter: "auto", FirstIs1: true, Workers: runner.DefaultWorkerCount}
			if strings.HasPrefix(string(tt.want), "watch") {
				want.Debounce = 30
			}
			if tt.opts != nil {
				tt.opts(&want)
			}
			switch {
			case len(tt.args) == 0:
			case tt.want == Spec:
				want.Patterns = tt.args
			case tt.want == WatchFind:
				want.FilePath = tt.args[0]
			case tt.want == Rails:
				want.RailsCommand.Args = tt.args
			case tt.want == Rake:
				want.RakeCommand.Args = tt.args
			}
			assert.Equal(t, tt.want, inv.Command)
			assert.Equal(t, want, inv.Options)
			assert.Equal(t, append([]string{}, tt.tail...), append([]string{}, inv.Passthrough...))
		})
	}
}

func TestParseRejects(t *testing.T) {
	const passthrough = "passthrough args via -- are only supported for the spec, rails, and rake commands"
	const color = "--color needs a value; use --color=auto, --color=always, or --color=never"
	for _, tt := range []struct{ line, message, help string }{
		{"watch find", `expected <file-path>`, "plur watch find --help"},
		{"watch find a.rb b.rb", `unexpected argument "b.rb"`, "plur watch find --help"},
		{"watch run a.rb", `unexpected argument "a.rb"`, "plur watch run --help"},
		{"doctor extra", `unexpected argument "extra"`, "plur doctor --help"},
		{"watch bogus", `unknown command "bogus" for "plur watch"`, "plur watch --help"},
		{"watch fnd", `unknown command "fnd" for "plur watch", did you mean "find"?`, "plur watch --help"},
		{"config", `expected a command: init`, "plur config --help"},
		{"config bogus", `unknown command "bogus" for "plur config"`, "plur config --help"},

		{"doctor -- --trace", passthrough, "plur doctor --help"},
		{"watch -- --timeout 2", passthrough, "plur watch run --help"},
		{"rails:init -- --trace", passthrough, "plur rails:init --help"},

		{"--workers 0", `--workers: workers must be at least 1`, "plur --help"},
		{"-n -1", `--workers: workers must be at least 1`, "plur --help"},
		{"-n abc", `--workers: "abc" is not a whole number`, "plur --help"},
		{"-n --dry-run", `--workers needs a value, but got "--dry-run"`, "plur --help"},
		{"spec -n", `--workers needs a value`, "plur spec --help"},
		{"--dry-run=junk", `--dry-run: "junk" is not true or false`, "plur --help"},
		{"--formatter invalid", `--formatter must be one of auto, progress, summary, but got "invalid"`, "plur --help"},
		{"--color purple", `--color must be one of auto, always, never, but got "purple"`, "plur --help"},
		{"--color", color, "plur --help"},
		{"--color --dry-run", color, "plur --help"},
		{"--no-color", `--no-color is no longer supported; use --color=never`, "plur --help"},
		{"--tag", `--tag needs a value`, "plur spec --help"},
		{"--tag --tag x", `--tag needs a value, but got "--tag"`, "plur spec --help"},
		{"-vn -d", `--workers needs a value, but got "-d"`, "plur --help"},
		{"-n 0 --bogus", `--workers: workers must be at least 1`, "plur --help"},
		{"--bogus --help", `unknown flag --bogus`, "plur --help"},
		{"help bogus", `unknown command "bogus" for "plur"`, "plur --help"},
		{"help doctr", `unknown command "doctr" for "plur", did you mean "doctor"?`, "plur --help"},
		{"help watch bogus", `unknown command "bogus" for "plur watch"`, "plur watch --help"},
		{"--tag --dry-run a.rb", `--tag needs a value, but got "--dry-run"`, "plur spec --help"},
		{"watch --ignore --timeout 2", `--ignore needs a value, but got "--timeout"`, "plur watch --help"},

		{"--bad-flag", `unknown flag --bad-flag`, "plur --help"},
		{"-z", `unknown flag -z`, "plur --help"},
		{"--wrokers 3", `unknown flag --wrokers, did you mean "--workers"?`, "plur --help"},
		{"--tagg x", `unknown flag --tagg, did you mean "--tag"?`, "plur --help"},
		{"watch --debonce 3", `unknown flag --debonce, did you mean "--debounce"?`, "plur watch --help"},
		{"rails db:migrate --trace", `unknown flag --trace`, "plur rails --help"},
		{"--job x", `unknown flag --job`, "plur --help"},

		{"--tag slow doctor", `--tag is a flag of "plur spec", not "plur doctor"`, "plur doctor --help"},
		{"doctor --tag slow", `--tag is a flag of "plur spec", not "plur doctor"`, "plur doctor --help"},
		{"--rspec-split watch", `--rspec-split is a flag of "plur spec", not "plur watch run"`, "plur watch run --help"},
		{"--rspec-split=false watch", `--rspec-split is a flag of "plur spec", not "plur watch run"`, "plur watch run --help"},
		{"watch --rspec-split", `--rspec-split is a flag of "plur spec", not "plur watch"`, "plur watch --help"},
		{"watch --timeout 2 find a.rb", `--timeout is a flag of "plur watch run", not "plur watch find"`, "plur watch find --help"},
		{"watch find a.rb --timeout 3", `--timeout is a flag of "plur watch run", not "plur watch find"`, "plur watch find --help"},
		{"watch --timeout 0 install", `--timeout is a flag of "plur watch run", not "plur watch install"`, "plur watch install --help"},
		{"--ignore x watch", `--ignore is a flag of "plur watch", not "plur"`, "plur --help"},
		{"doctor --check", `--check is a flag of "plur self-update", not "plur doctor"`, "plur doctor --help"},
	} {
		t.Run(tt.line, func(t *testing.T) {
			usage := usageMessage(t, isolate(t), tt.line)
			assert.Equal(t, tt.message, usage.Message)
			assert.Equal(t, tt.help, usage.Help)
		})
	}
}

func TestParseSplitsListsAtCommas(t *testing.T) {
	for _, tt := range []struct {
		value string
		want  []string
	}{
		{"", nil},
		{",", nil},
		{"foo,", []string{"foo"}},
		{",a,,b", []string{"a", "b"}},
		{`a\,b,c`, []string{"a,b", "c"}},
		{`spec/\[id\]/**,x`, []string{`spec/\[id\]/**`, "x"}},
		{`a\\,b`, []string{`a\\`, "b"}},
		{`a\`, []string{`a\`}},
	} {
		t.Run(tt.value, func(t *testing.T) {
			home := isolate(t)
			fromLine, err := parse([]string{"--tag", tt.value, "--exclude-pattern=" + tt.value}, io.Discard, home)
			require.NoError(t, err)
			assert.Equal(t, tt.want, fromLine.Options.Tags)
			assert.Equal(t, tt.want, fromLine.Options.ExcludePatterns)
			watching, err := parse([]string{"watch", "--ignore", tt.value}, io.Discard, home)
			require.NoError(t, err)
			assert.Equal(t, tt.want, watching.Options.Ignore)

			writeFile(t, ".plur.toml", fmt.Sprintf("tag = '%[1]s'\nexclude-pattern = '%[1]s'\nwatch-ignore = '%[1]s'", tt.value))
			assert.Equal(t, tt.want, mustParse(t, home, "").Options.Tags)
			assert.Equal(t, tt.want, mustParse(t, home, "").Options.ExcludePatterns)
			assert.Equal(t, tt.want, mustParse(t, home, "watch").Options.Ignore)
		})
	}

	t.Run("an element of a TOML list is whole", func(t *testing.T) {
		home := isolate(t)
		writeFile(t, ".plur.toml", `tag = ['a,b', '', 'x\,y', '\[id\]']`)
		assert.Equal(t, []string{"a,b", `x\,y`, `\[id\]`}, mustParse(t, home, "").Options.Tags)
	})
}

// The next word of the command line is never the value of a flag when it is a
// flag. Any other source can hold such a value.
func TestParseTakesFlagLikeValuesFromConfig(t *testing.T) {
	home := isolate(t)
	writeFile(t, ".plur.toml", `
tag = ["-d"]
use = "-d"
`)
	opts := mustParse(t, home, "-d").Options
	assert.Equal(t, []string{"-d"}, opts.Tags)
	assert.Equal(t, "-d", opts.Use)
}

func TestParseVersionSkipsConfig(t *testing.T) {
	home := isolate(t)
	writeFile(t, ".plur.toml", "workers = ")

	for _, line := range []string{"--version", "doctor --version", "--version watch", "version", "version -C missing"} {
		assert.Equal(t, Version, mustParse(t, home, line).Command, line)
	}
}

func TestParseChangeDir(t *testing.T) {
	for _, line := range []string{"-C sub", "-C=sub", "-Csub", "--change-dir sub", "--change-dir=sub", "doctor -C sub", "-C . -C sub"} {
		t.Run(line, func(t *testing.T) {
			home := isolate(t)
			require.NoError(t, os.Mkdir("sub", 0o700))
			writeFile(t, ".plur.toml", "workers = 8")
			writeFile(t, "sub/.plur.toml", "workers = 2")
			writeFile(t, "sub/extra.toml", "use = 'minitest'")
			t.Setenv("PLUR_CONFIG_FILE", "extra.toml")

			inv := mustParse(t, home, line)
			assert.Equal(t, 2, inv.Options.Workers)
			assert.Equal(t, "minitest", inv.Options.Use)
		})
	}

	for line, message := range map[string]string{
		"-C":           "-C flag requires a directory argument",
		"doctor -C":    "-C flag requires a directory argument",
		"--change-dir": "--change-dir flag requires a directory argument",
		"-C --dry-run": "-C flag requires a directory argument",
		"-C -C spec":   "-C flag requires a directory argument",
		"-C missing":   "failed to change directory to missing: chdir missing: no such file or directory",
	} {
		t.Run(line, func(t *testing.T) {
			home := isolate(t)
			_, err := parse(strings.Fields(line), io.Discard, home)
			require.EqualError(t, err, message)
			var usage *UsageError
			assert.NotErrorAs(t, err, &usage, "a -C problem exits 1, not 80")
		})
	}
}

func TestParseHelp(t *testing.T) {
	help := func(t *testing.T, line string) string {
		t.Helper()
		var out bytes.Buffer
		_, err := parse(strings.Fields(line), &out, isolate(t))
		require.ErrorIs(t, err, ErrHelp)
		return out.String()
	}
	section := func(t *testing.T, page, title string) string {
		t.Helper()
		_, rest, ok := strings.Cut(page, "\n"+title+":\n")
		require.True(t, ok, "no section %q in:\n%s", title, page)
		body, _, _ := strings.Cut(rest, "\n\n")
		return body
	}

	t.Run("root lists every command that runs, by its full name", func(t *testing.T) {
		page := help(t, "--help")
		var names []string
		for _, title := range []string{"Daily commands", "Advanced and setup commands"} {
			for line := range strings.Lines(section(t, page, title)) {
				name, _, _ := strings.Cut(strings.TrimSpace(line), "  ")
				names = append(names, name)
			}
		}
		assert.Equal(t, []string{
			"spec", "watch run", "watch find",
			"config init", "doctor", "rails", "rake", "rails:init", "self-update", "version", "watch install",
		}, names)
	})

	t.Run("root points at the spec flags instead of listing them", func(t *testing.T) {
		page := help(t, "--help")
		flags := section(t, page, "Flags")
		assert.NotContains(t, flags, "--tag")
		assert.NotContains(t, flags, "--rspec-split")
		assert.NotContains(t, page, "--dev-profile")
		assert.Contains(t, page, `Run "plur spec --help"`)
	})

	t.Run("flags show their variables, values and defaults", func(t *testing.T) {
		flags := section(t, help(t, "--help"), "Flags")
		assert.Contains(t, flags, "--color auto|always|never")
		assert.Contains(t, flags, "--[no-]first-is-1")
		assert.Contains(t, flags, "(default: 4)")
		for _, name := range []string{"$PLUR_COLOR", "$PLUR_FORMATTER", "$PLUR_DEBUG", "$PLUR_WORKERS", "$PARALLEL_TEST_PROCESSORS"} {
			assert.Contains(t, flags, name)
		}
	})

	t.Run("watch pages show the watch flags as their own", func(t *testing.T) {
		for line, own := range map[string][]string{
			"watch --help":         {"--ignore", "--timeout", "--debounce"},
			"watch run --help":     {"--ignore", "--timeout", "--debounce"},
			"watch find --help":    {"--ignore"},
			"watch install --help": {"--ignore"},
		} {
			page := help(t, line)
			for _, name := range own {
				assert.Contains(t, section(t, page, "Flags"), name, line)
			}
			for _, name := range []string{"--dry-run", "first-is-1", "--workers"} {
				assert.NotContains(t, page, name, line)
			}
		}
	})

	t.Run("every way to ask gives the same page", func(t *testing.T) {
		want := help(t, "watch find --help")
		assert.Contains(t, want, "plur watch find <file-path> [flags]")
		for _, line := range []string{"watch find -h", "help watch find", "--help watch find", "watch -h find a.rb", "watch find -n 0 --color=purple -h"} {
			assert.Equal(t, want, help(t, line), line)
		}
	})

	t.Run("wraps at COLUMNS within bounds, and lines up wrapped text", func(t *testing.T) {
		for columns, widest := range map[string]int{"": 95, "junk": 95, "20": 72, "80": 80, "100": 100, "500": 120} {
			home := isolate(t)
			t.Setenv("COLUMNS", columns)
			for _, line := range []string{"--help", "spec --help", "watch --help", "self-update --help"} {
				var out bytes.Buffer
				_, err := parse(strings.Fields(line), &out, home)
				require.ErrorIs(t, err, ErrHelp)

				_, flags, ok := strings.Cut(out.String(), "\nFlags:\n")
				require.True(t, ok)
				column := 0
				for text := range strings.Lines(flags) {
					text = strings.TrimRight(text, "\n")
					if strings.HasPrefix(strings.TrimSpace(text), "-") && !strings.HasPrefix(text, strings.Repeat(" ", 12)) {
						assert.LessOrEqual(t, len(text), widest, text)
						_, usage, _ := strings.Cut(strings.TrimLeft(text, " "), "  ")
						column = len(text) - len(strings.TrimLeft(usage, " "))
					} else if strings.HasPrefix(text, "  ") {
						assert.LessOrEqual(t, len(text), widest, text)
						assert.Len(t, text, column+len(strings.TrimLeft(text, " ")), "%s at %s: %q", line, columns, text)
					}
				}
			}
		}
	})

	t.Run("works with a broken config file", func(t *testing.T) {
		home := isolate(t)
		writeFile(t, ".plur.toml", "workers = ")
		_, err := parse([]string{"--help"}, io.Discard, home)
		assert.ErrorIs(t, err, ErrHelp)
	})
}

func TestParseReadsEnv(t *testing.T) {
	home := isolate(t)
	t.Setenv("PLUR_COLOR", "always")
	t.Setenv("PLUR_FORMATTER", "summary")
	t.Setenv("PLUR_DEBUG", "1")
	t.Setenv("PLUR_RSPEC_SPLIT", "1")
	t.Setenv("PLUR_DEV_PROFILE", "prof")

	for _, line := range []string{"", "spec"} {
		opts := mustParse(t, home, line).Options
		assert.Equal(t, "always", opts.Color)
		assert.Equal(t, "summary", opts.Formatter)
		assert.True(t, opts.Debug)
		assert.True(t, opts.RspecSplit)
		assert.Equal(t, "prof", opts.DevProfile)
	}
	assert.False(t, mustParse(t, home, "--rspec-split=false").Options.RspecSplit)
	assert.Equal(t, WatchRun, mustParse(t, home, "watch").Command, "an env value is not out of scope")

	t.Setenv("PLUR_DEBUG", "0")
	assert.False(t, mustParse(t, home, "").Options.Debug)

	t.Setenv("PLUR_RSPEC_SPLIT", "junk")
	mustParse(t, home, "doctor")
	_, err := parse(nil, io.Discard, home)
	var configErr *ConfigError
	require.ErrorAs(t, err, &configErr)
	assert.EqualError(t, err, `--rspec-split: $PLUR_RSPEC_SPLIT: invalid value: "junk" is not true or false`)
}

// CLI flag > PLUR_WORKERS > PARALLEL_TEST_PROCESSORS > config > default.
func TestParseWorkerPrecedence(t *testing.T) {
	home := isolate(t)
	assert.Equal(t, runner.DefaultWorkerCount, mustParse(t, home, "").Options.Workers)

	writeFile(t, ".plur.toml", "workers = 8")
	assert.Equal(t, 8, mustParse(t, home, "").Options.Workers)

	t.Setenv("PARALLEL_TEST_PROCESSORS", "9")
	assert.Equal(t, 9, mustParse(t, home, "").Options.Workers)

	t.Setenv("PLUR_WORKERS", "5")
	assert.Equal(t, 5, mustParse(t, home, "").Options.Workers)
	assert.Equal(t, 2, mustParse(t, home, "-n 2").Options.Workers)
}

func TestParseRejectsWorkersBelowOne(t *testing.T) {
	home := isolate(t)
	writeFile(t, ".plur.toml", "workers = 0")
	_, err := parse(nil, io.Discard, home)
	require.EqualError(t, err, "--workers: .plur.toml: workers: invalid value: 0 (workers must be at least 1)")

	t.Setenv("PLUR_WORKERS", "-1")
	_, err = parse(nil, io.Discard, home)
	require.EqualError(t, err, "--workers: $PLUR_WORKERS: invalid value: -1 (workers must be at least 1)")
}

// --color > PLUR_COLOR > NO_COLOR > config.
func TestParseColorPrecedence(t *testing.T) {
	home := isolate(t)
	writeFile(t, ".plur.toml", "color = true")
	assert.Equal(t, "true", mustParse(t, home, "").Options.Color)

	t.Setenv("NO_COLOR", "")
	assert.Equal(t, "auto", mustParse(t, home, "").Options.Color, "NO_COLOR counts even when it is empty")

	t.Setenv("PLUR_COLOR", "always")
	assert.Equal(t, "always", mustParse(t, home, "").Options.Color)
	assert.Equal(t, "never", mustParse(t, home, "--color=never").Options.Color)
}

func TestParseConfigFilePrecedence(t *testing.T) {
	home := isolate(t)
	writeFile(t, filepath.Join(home, ".plur.toml"), `
workers = 2
formatter = "summary"

[job.lint]
cmd = ["lint"]
`)
	inv := mustParse(t, home, "")
	assert.Equal(t, 2, inv.Options.Workers)
	assert.Contains(t, inv.Jobs, "lint")

	writeFile(t, ".plur.toml", `
workers = 3

[job.rspec]
cmd = ["bin/rspec"]

[[watch]]
source = "lib/**"
jobs = ["rspec"]
`)
	inv = mustParse(t, home, "")
	assert.Equal(t, 3, inv.Options.Workers)
	assert.Equal(t, "summary", inv.Options.Formatter)
	assert.Contains(t, inv.Jobs, "rspec")
	assert.NotContains(t, inv.Jobs, "lint", "a later [job] table replaces the whole table")

	writeFile(t, "extra.cfg", "workers = 6")
	t.Setenv("PLUR_CONFIG_FILE", "extra.cfg")
	inv = mustParse(t, home, "")
	assert.Equal(t, 6, inv.Options.Workers)
	require.Len(t, inv.Jobs, 1)
	assert.Equal(t, []string{"bin/rspec"}, inv.Jobs["rspec"].Cmd)
	require.Len(t, inv.WatchMappings, 1)
	assert.Equal(t, "lib/**", inv.WatchMappings[0].Source)

	require.Len(t, inv.ConfigFiles, 3)
	for i, name := range []string{".plur.toml", ".plur.toml", "extra.cfg"} {
		assert.True(t, filepath.IsAbs(inv.ConfigFiles[i].Path))
		assert.Equal(t, name, filepath.Base(inv.ConfigFiles[i].Path))
	}
}

func TestParseConfigSetsTheSameFlagsForDefaultAndNamedCommands(t *testing.T) {
	home := isolate(t)
	writeFile(t, ".plur.toml", `
use = "minitest"
dry-run = true
dry = "a prefix of another key"
first-is-1 = false
verbose = true
debug = true
rspec-split = true
rspec-trace = true
auto = true
tag = ["a,b", "c"]
exclude-pattern = "x,y"
watch-ignore = ["log/**", "tmp/{a,b}/**"]
timeout = 5
debounce = 250
`)
	spec := mustParse(t, home, "spec").Options
	assert.Equal(t, Options{
		Color: "auto", Formatter: "auto", Workers: runner.DefaultWorkerCount,
		Use: "minitest", DryRun: true, Verbose: true, Debug: true,
		RspecSplit: true, RspecTrace: true, Auto: true,
		Tags: []string{"a,b", "c"}, ExcludePatterns: []string{"x", "y"},
	}, spec)
	assert.Equal(t, spec, mustParse(t, home, "").Options)

	watchRun := mustParse(t, home, "watch run").Options
	assert.Equal(t, []string{"log/**", "tmp/{a,b}/**"}, watchRun.Ignore)
	assert.Equal(t, 5, watchRun.Timeout)
	assert.Equal(t, 250, watchRun.Debounce)
	assert.Equal(t, watchRun, mustParse(t, home, "watch").Options)
	assert.Equal(t, []string{"x"}, mustParse(t, home, "watch --ignore x").Options.Ignore)
}

func TestParseReportsUnknownConfigKeys(t *testing.T) {
	home := isolate(t)
	//nolint:misspell // the typos are the subject of the test
	writeFile(t, ".plur.toml", `
workers = 2
wokers = 3
watch-ignore = ["log/**"]
version = true
help = true
change-dir = "elsewhere"
check = true
ignore = ["x"]
spec-rspec-split = true
watch-run-timeout = 5

[dry]
run = true

[job.rspec]
cmd = ["bin/rspec"]
cmdd = ["typo"]

[[watch]]
source = "spec/**"
soruce = "spec/**"
jobs = ["rspec"]
`)
	inv := mustParse(t, home, "")
	assert.Equal(t, Spec, inv.Command)
	assert.False(t, inv.Options.DryRun)
	require.Len(t, inv.ConfigFiles, 1)
	assert.ElementsMatch(t, []string{
		"wokers", "version", "help", "change-dir", "check", "ignore", "spec-rspec-split", "watch-run-timeout",
		"dry", "dry.run", "job.rspec.cmdd", "watch.soruce"}, inv.ConfigFiles[0].UnknownKeys)
}

func TestParseConfigErrors(t *testing.T) {
	for _, tt := range []struct{ name, config, message string }{
		{"syntax", "[broken", "toml: line 1"},
		{"duplicate key", "workers = 1\nworkers = 2", "Key 'workers' has already been defined"},
		{"number", `workers = "x"`, `--workers: .plur.toml: workers: invalid value: "x" is not a whole number`},
		{"choice", "color = 42", `--color: .plur.toml: color: invalid value: "42"`},
		{"job is a string", "job = 'minitest'", `"job" must be a table, such as [job.rspec]`},
		{"job is a list", "job = []", `"job" must be a table, such as [job.rspec]`},
		{"job is a list of tables", "[[job]]\ncmd = ['x']", `"job" must be a table, such as [job.rspec]`},
		{"job entry", "[job]\nrspec = 'x'", `last key "job.rspec"`},
		{"watch is a string", "watch = 'x'", `last key "watch"`},
		{"watch entry", "watch = ['x']", `last key "watch"`},
		{"job field", "[job.rspec]\ncmd = 'bin/rspec'", `last key "job.rspec.cmd"`},
		{"watch table", "[watch]\nignore = ['x']", `last key "watch"`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			home := isolate(t)
			writeFile(t, ".plur.toml", tt.config)
			_, err := parse(nil, io.Discard, home)
			var configErr *ConfigError
			require.ErrorAs(t, err, &configErr)
			assert.Contains(t, err.Error(), tt.message)
			assert.Contains(t, err.Error(), ".plur.toml")
		})
	}
}

func TestParseConfigFileVariable(t *testing.T) {
	home := isolate(t)
	t.Setenv("PLUR_CONFIG_FILE", "")
	mustParse(t, home, "")

	t.Setenv("PLUR_CONFIG_FILE", "nope.toml")
	_, err := parse(nil, io.Discard, home)
	require.EqualError(t, err, "Config file specified in PLUR_CONFIG_FILE does not exist or is not readable: nope.toml")

	writeFile(t, "plur.json", "workers = 6")
	t.Setenv("PLUR_CONFIG_FILE", "plur.json")
	for range 50 { // ox looks a format up in a map, so one run can pass by luck
		require.Equal(t, 6, mustParse(t, home, "").Options.Workers, "every config file is TOML")
	}

	read, write, err := os.Pipe()
	require.NoError(t, err)
	defer read.Close()
	_, err = write.WriteString("workers = 5\njob.lint.cmd = ['lint']")
	require.NoError(t, err)
	require.NoError(t, write.Close())
	t.Setenv("PLUR_CONFIG_FILE", fmt.Sprintf("/dev/fd/%d", read.Fd()))
	inv := mustParse(t, home, "")
	assert.Equal(t, 5, inv.Options.Workers, "a pipe can be read only once")
	assert.Contains(t, inv.Jobs, "lint")

	writeFile(t, "$HOME.toml", "workers = 7")
	t.Setenv("PLUR_CONFIG_FILE", "$HOME.toml")
	assert.Equal(t, 7, mustParse(t, home, "").Options.Workers, "a $ in the path is literal")
}

# Usage

## Basic Commands

### Running Tests

```bash
# Run all specs with the default worker count
plur

# Explicit "spec" command (same as default)
plur spec

# Specify number of workers
plur -n 4
plur --workers 8

# Dry run - see what would be executed
plur --dry-run

# Run from another directory (like git -C)
plur -C path/to/project
```

Flags can go before, between, or after file arguments. These run the same two files:

```bash
plur -n 2 spec/user_spec.rb spec/post_spec.rb
plur spec/user_spec.rb -n 2 spec/post_spec.rb
```

A short flag takes its value with or without a space: `-n 4`, `-n4`, and `-n=4`
are the same, as are `-C dir` and `-Cdir`. Everything after `--` goes to the
test framework unchanged. Only `spec`, `rails`, and `rake` accept `--` arguments.

Plur normalizes paths before finding and running tests. For example,
`./spec/models/user_spec.rb` becomes `spec/models/user_spec.rb`.

### Selecting Test Framework

Plur auto-detects your test framework (RSpec or Minitest) based on directory structure, but you can override this:

```bash
# Run RSpec tests explicitly
plur --use=rspec

# Run Minitest tests
plur --use=minitest

# Set default in config file
echo 'use = "rspec"' > .plur.toml
plur  # Now runs RSpec by default
```

**Projects with both spec/ and test/ directories**:

When both exist, plur defaults to RSpec. Use the `--use` flag to select:

```bash
plur                    # Runs RSpec tests (default)
plur --use=rspec        # Explicitly run RSpec tests
plur --use=minitest     # Run Minitest tests
```

Or set a permanent default in `.plur.toml`:

```toml
use = "minitest"  # Override default to use Minitest
```

### Exit Status

RSpec runs preserve RSpec's exit code when it reports completion and the worker
exits normally, including configured `failure_exit_code` and `error_exit_code`
values. Both default to `1` in RSpec.

Plur returns **70** when a worker cannot start, is killed by a signal, or exits
without an RSpec completion report (even if the process exits `0`). This worker
error takes precedence over test failures and prevents runtime cache updates.
Plur prints the worker error to stderr. Avoid configuring RSpec to use `70` if
your scripts need to distinguish these outcomes by exit status alone.

When multiple workers report normal RSpec failures, errors outside examples take
precedence over assertion failures. Within the same category, Plur uses the first
unsuccessful worker in assignment order, independent of completion order.

Plur returns **80** for a command-line mistake, such as an unknown flag or a flag
that belongs to another command, and names the help page to read. It returns **1**
for a configuration error.

Rails and Rake commands also preserve worker exit codes, using the first nonzero
code in assignment order. Startup failures and signal termination return `70`
and take precedence. These commands do not require a completion report.

### Minitest Integration Notes

Plur installs `minitest/plur_plugin.rb` under `$PLUR_HOME/config/ruby/` and
adds that directory to Ruby's load path. The plugin sends structured results
to Plur in place of Minitest's progress and summary output. Output from tests
still streams live. On Minitest 6, the worker calls `Minitest.load "plur"`
to load the plugin.

Setting `MT_NO_PLUGINS=1` disables the plugin. Plur then reports zero results
and streams Minitest's native output. Exit codes still reflect the suite result.

### Excluding Tests From Discovery

Use `--exclude-pattern` to drop matching files from the test plan before workers
run. Repeat the flag or separate patterns with commas; `\,` is a literal comma.
Patterns use doublestar semantics. Patterns that match no selected files are
ignored.

```bash
# Skip a single file
plur --exclude-pattern 'spec/legacy/old_spec.rb'

# Skip all system specs
plur --exclude-pattern 'spec/system/**/*_spec.rb'

# Multiple patterns OR together
plur --exclude-pattern 'spec/system/**/*_spec.rb' \
     --exclude-pattern 'spec/legacy/**/*_spec.rb'
```

Set exclusions for each job in `.plur.toml`. Each CLI exclusion adds to
those already configured. See
[Configuration](configuration.md) for details.

### Watch Mode

```bash
# Watch for changes and re-run tests
plur watch

# Install the watcher binary if needed
plur watch install

# Customize debounce/timeout and ignore patterns
plur watch run --debounce 250 --timeout 60 --ignore "vendor/**" --ignore "tmp/**"
```

### Doctor Command

```bash
# Run diagnostics and troubleshooting
plur doctor
```

The `Runtime Data:` line reports the cache file path, followed by
`(file does not exist)` on a fresh project.

### Rails And Rake Commands

Run Rails' standard [`db:test:prepare`](https://github.com/rails/rails/blob/c8d223147de1907b4bd3779b5733a55ab9ba9858/activerecord/lib/active_record/railties/databases.rake#L535-L557) task with Plur to recreate test databases for all workers. The task targets test databases, so `RAILS_ENV=test` is not required.

```bash
plur rails db:test:prepare      # Run db:test:prepare n times
plur rails db:test:prepare -n 8 # Run db:test:prepare 8 times
```

`plur rails` and `plur rake` run the command once per worker and set `PARALLEL_TEST_GROUPS` and `TEST_ENV_NUMBER`. Plur does not change `RAILS_ENV`.

```bash
plur rails db:setup                           # Run db:setup n times with TEST_ENV_NUMBER set
plur rails db:drop db:create RAILS_ENV=test   # Drop and recreate your test databases
plur rails app:my_task                        # Run an app Rake task n times
plur rake app:my_task                         # Run the same task with bundle exec rake
plur rake app:my_task -n 1 -- --my-flag       # Pass Rake-specific flags after --
```

Use `--dry-run` to print commands without running them:

```text
> plur --dry-run rails db:test:prepare -n4
[dry-run] Running rails command 'db:test:prepare' in parallel using 4 workers
[dry-run] Worker 0: PARALLEL_TEST_GROUPS=4 TEST_ENV_NUMBER=1 bin/rails db:test:prepare
[dry-run] Worker 1: PARALLEL_TEST_GROUPS=4 TEST_ENV_NUMBER=2 bin/rails db:test:prepare
[dry-run] Worker 2: PARALLEL_TEST_GROUPS=4 TEST_ENV_NUMBER=3 bin/rails db:test:prepare
[dry-run] Worker 3: PARALLEL_TEST_GROUPS=4 TEST_ENV_NUMBER=4 bin/rails db:test:prepare
```

Arguments are passed as-is and are not treated as test file patterns. Put Plur flags like `-n` anywhere before `--`. Arguments after `--` are passed through to Rails/Rake.

## Command Line Options

Run `plur --help` for the global options, or `plur <command> --help` (also
`plur help <command>`) for the options of one command.

### Global Options

* `-n, --workers NUMBER` - Number of parallel workers (default: 4)
* `--dry-run` - Show what would run without executing
* `--color MODE` - When to color output: `auto` (default), `always`, or `never`
* `-f, --formatter NAME` - How to render the run: `auto` (default), `progress`, or `summary`
* `-h, --help` - Show help
* `-v, --verbose` - Enable verbose logging
* `--version` - Show version

### Environment Variables

* `PLUR_WORKERS` - Override number of workers (`PARALLEL_TEST_PROCESSORS` is a legacy fallback)
* `PLUR_DEBUG` - Enable debug logging
* `PLUR_COLOR` - Color mode: `auto`, `always`, or `never`
* `PLUR_FORMATTER` - Formatter: `auto`, `progress`, or `summary`
* `PLUR_CONFIG_FILE` - Load a specific config file
* `PLUR_HOME` - Override Plur's home directory (`~/.plur`)

## Parallelism

### Default Behavior

Plur uses 4 workers by default:

- Override with `-n` or `--workers`
- Respects `PLUR_WORKERS` (or the legacy `PARALLEL_TEST_PROCESSORS`) if set
- Project config can set a different default

### Manual Control

```bash
# Use all cores
plur -n $(nproc)

# Conservative - half the cores
plur -n $(( $(nproc) / 2 ))

# CI environments often benefit from more workers
plur -n $(( $(nproc) + 2 ))
```

## Output Formats

Every run ends with the full results: pending and failure details, RSpec rerun commands, the framework's summary line, and the exit status. The formatter controls what prints while tests are still running.

* `progress` shows one marker per test as it finishes: `.` passing, `F` failing, `*` pending, `E` errored.
* `summary` prints each failure as it happens: an RSpec rerun command or Minitest's test identity. It shows no progress markers. Output the tests write with `puts` still streams live.
* `auto` (the default) picks `progress` on a terminal and `summary` when stdout is a pipe or file, as in CI logs and coding agents.

```bash
plur -f progress | tee run.log   # markers in run.log
plur -f summary                  # no markers, even on a terminal
```

Set it with `--formatter`/`-f`, `PLUR_FORMATTER`, or `formatter = "..."` in a config file, in that order of precedence. Formatter and color are independent: `--formatter=summary --color=always` colors the results without markers.

Live failure lines arrive in completion order across workers. Full failure details still print at the end. Errors outside RSpec examples, such as failures while loading a spec, appear in the final results without a live example line.

## Debugging / Tuning

### Show more details

```bash
# Run with debug output
plur --debug

# Check which files would run
plur --dry-run | grep "file_spec.rb"

# Run doctor for diagnostics
plur doctor
```

### Performance Tuning

Start with four workers, then measure runs with different worker counts. More
workers can help suites with many small tests or time spent waiting on I/O.
Suites with only a few large test files may benefit less.

## Runtime Tracking

Plur saves test timings in `$PLUR_HOME/runtime/<project>-<hash>.json`, for example `rubocop-5a1129c4bc21edab.json`. Run `plur doctor` to see the cache path.

- Git worktrees share timings for the same repo. Without Git, the working directory is used.
- Plur stores one runtime per spec file.
- Complete runs with examples save timings, including runs with failures.
- Focused (`file:line`), `--tag`, and passthrough-argument runs (including `-- --fail-fast`) save nothing.
- Plur skips saving when it errors or the run is aborted. A worker that stops early, such as from `--fail-fast` in `.rspec`, records no timings.

### `--rspec-split` (EXPERIMENTAL)

`--rspec-split` is an opt-in, RSpec-only flag that shares a long-running spec file across several workers, so a slow file
runs in parallel with itself instead of in a single worker.

```bash
plur --rspec-split -n 8
PLUR_RSPEC_SPLIT=1 plur -n 8
```

How it works:

- Splitting requires `--rspec-split`, an RSpec job, and more than one worker.
- A file is split only if its recorded runtime exceeds the per-worker budget (`total_runtime / worker_count`). It is split into
  `min(workers, ceil(runtime / budget))` chunks, and plur balances those chunks across workers like files.
- Each worker gets the whole file plus its chunk numbers in `PLUR_SPLIT` (`plur --dry-run` shows them), and keeps the examples
  whose RSpec id hashes into its chunks, so chunks hold roughly equal numbers of examples and every example runs in exactly one chunk.
- Shared examples split with the spec file that includes them.
- `--tag` and your own exclusion filters still apply to split files.
- Plur fails the run if workers load a different set of examples from a split file, or if any example runs more than once.

Known pitfalls:

Examples generated in a simple loop and plain `it_behaves_like` shared examples split fine.

- `before(:all)` / `before(:context)` hooks run in every worker that holds a chunk of the file, so a hook that claims an exclusive
  resource, such as `before(:all) { @server = TCPServer.new(4567) }`, fails when the file is split.
- Every worker must define the same examples in the same order. Definitions that differ between worker processes (from environment,
  time, random data, or database state, e.g. `%w[a b c].shuffle.each { |x| it(x) {} }`) are not supported.
- Complex or nested shared examples and custom DSLs whose inclusion depends on modules or configuration may not split cleanly.
- A top-level example group in a support file that every worker loads runs in each of those workers, and the run fails with
  "ran more than once". So does replacing RSpec's exclusion filters (`config.exclusion_filter = ...`).
- Plur skips splitting when passthrough args include `-e`, `-E`, or `--example`. `file:line` and `file[id]` targets are never split.
- Splitting is driven by file runtimes: a cold run (no runtime cache entries yet) falls back to file-level grouping.

Splitting is experimental, and its behavior may change between releases.

## Next Steps

- See [Configuration](configuration.md) for customization
- See [Architecture](architecture/index.md) for technical details
- See [Features](features/index.md) for detailed feature documentation

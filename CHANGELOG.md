# plur CHANGELOG

## Unreleased

* Parse the command line with [xo/ox](https://github.com/xo/ox) in place of kong.
  [#290](https://github.com/rsanheim/plur/pull/290)
  * *Breaking:* A true/false setting takes only `true`/`false`, `t`/`f`, or `1`/`0`. `yes` and `no` are errors in a flag (`--dry-run=yes`), an environment variable (`PLUR_DEBUG=yes`), and a config file (`verbose = "yes"`).
  * *Breaking:* Whole numbers are decimal in flags and environment variables. `PLUR_WORKERS=010` is 10, not 8. `0x8` and `1_000` are errors. TOML numbers such as `workers = 0x8` still work.
  * *Breaking:* Config files take each flag under one top-level key. Command-prefixed and nested keys, such as `spec-rspec-split`, `[watch.run] debounce`, and `[dry] run`, no longer work.
  * *Breaking:* These config keys no longer work: `ignore` (use `watch-ignore`), `version`, `check`, `template`, `force`, and `global`.
  * *Breaking:* `PLUR_CONFIG_FILE` needs a `.toml` file name. Other names, and pipes such as `/dev/fd/3`, are errors.
  * *Breaking:* An invalid value in an environment variable or config file, such as `PLUR_WORKERS=abc`, `PLUR_COLOR=purple`, or `color = "purple"`, always exits 1. Some of these exited 80.
  * *Breaking:* Commands that take no `--` arguments reject them with exit status 80. `rails:init` accepted them, and other commands exited 1.
  * *Breaking:* In `--tag`, `--exclude-pattern`, and `--ignore` values, a backslash escapes the next character. Write `\\[` for the glob `\[`. An empty `--ignore` turns off the default ignore patterns.
  * *Breaking:* Plur ignores a flag of `spec` or `watch run` before another command, as in `plur --tag slow doctor`. It was an error.
  * *Breaking:* The value of a text or list flag, such as `--tag`, `--exclude-pattern`, `--ignore`, `--use`, or `-C`, cannot start with `-`. `--tag=-v` is an error, as `plur --tag --dry-run` already was. The same holds in an environment variable and a config file.
  * `-Cdir` changes directory. Before, Plur accepted it and ran in the current directory.
  * Flags can go between file arguments and tasks: `plur a_spec.rb -n 3 b_spec.rb`, `plur rails db:migrate -n 3 db:seed`. `-n=8` also works.
  * Usage errors name the flag or the command, and suggest a command for a typo: `plur watch fnd`.
  * Help has a new layout. `plur watch --help` lists `--timeout` and `--debounce`.
  * `--help`, `--version`, and `plur version` work with a broken config file.

## v0.84.0 - 2026-12-24

* Run `plur self-update` to update a standalone installation on macOS or Linux.
  Use `plur self-update --check` to check for updates without installing.
  [#286](https://github.com/rsanheim/plur/pull/286)
* Summary mode now shows failures as workers report them, including in CI logs. RSpec prints
  the rerun command. Minitest prints the test name and assertion location when available.
  [#283](https://github.com/rsanheim/plur/pull/283)
* Update doublestar to 4.10.7 and x/term to 0.49.0.
  [#237](https://github.com/rsanheim/plur/pull/237), [#264](https://github.com/rsanheim/plur/pull/264)

## v0.83.0 - 2026-12-12

* Build Plur with [Go 1.27.5](https://go.dev/doc/devel/release#go1.27.5) for security fixes in JSON, MIME, multipart form, and HTTP handling.
* `--rspec-split` now assigns examples to workers by hashing each example’s ID. Each worker loads the whole file, so tags, exclusion filters, and new examples behave as they do in an unsplit run. Plur fails the run if workers load different examples or run an example twice. [#248](https://github.com/rsanheim/plur/pull/248)
* Plur now records one runtime per file and skips cache writes for focused and tagged runs. `plur doctor` no longer reports file and example counts. [#248](https://github.com/rsanheim/plur/pull/248)
* Runtime cache filenames now include the project name, for example `~/.plur/runtime/rubocop-5a1129c4bc21edab.json`. Plur creates a new cache on the next full run. You can delete old files named only by a hash. [#250](https://github.com/rsanheim/plur/pull/250)
* Update RSpec to 3.13.2 and Rack to 3.2.9 in test fixtures. [#234](https://github.com/rsanheim/plur/pull/234), [#229](https://github.com/rsanheim/plur/pull/229)
* Update Python to 3.15.2 and the CircleCI Go orb to 3.0.4, configure Renovate, remove CodSpeed, and clean up changelog references. [#231](https://github.com/rsanheim/plur/pull/231), [#233](https://github.com/rsanheim/plur/pull/233), [#228](https://github.com/rsanheim/plur/pull/228), [#243](https://github.com/rsanheim/plur/pull/243), [#251](https://github.com/rsanheim/plur/pull/251)

## v0.82.3 - 2026-12-04

* Fix Enter in Minitest watch mode so it runs all matching tests. [#227](https://github.com/rsanheim/plur/pull/227)
* Reduce runtime-cache size and load large caches in parallel. Plur rebuilds existing timing data on the next full test run after upgrading. [#218](https://github.com/rsanheim/plur/pull/218)
* dependency hygiene [#226](https://github.com/rsanheim/plur/pull/226), [#225](https://github.com/rsanheim/plur/pull/225)

## v0.82.2 - 2026-11-28

* Fix "Failed examples" rerun commands on multi-worker RSpec runs. When failing examples share a line (loops, shared examples), plur now prints the same rerun line as RSpec, with the example id (`rspec ./spec/foo_spec.rb[1:1]`), instead of a `file:line` that reruns every example on that line. [#222](https://github.com/rsanheim/plur/pull/222)
* Build with Go 1.27.4 and update kong, doublestar, go-json, x/term, and x/sys. [#199](https://github.com/rsanheim/plur/pull/199)
* Development, CI, and docs upkeep: Ruby 4.0.10, Bundler 4.1.0, fixture gem updates, isolated HOME per spec example, CI caching, and the plur.run docs site. [#219](https://github.com/rsanheim/plur/pull/219), [#220](https://github.com/rsanheim/plur/pull/220), [#211](https://github.com/rsanheim/plur/pull/211), [#206](https://github.com/rsanheim/plur/pull/206)

## v0.82.1 - 2026-10-20

* Save runtime data from runs with failing examples. [#177](https://github.com/rsanheim/plur/pull/177)

## v0.82.0 - 2026-09-26

* Add `--formatter=auto|progress|summary` (`-f`, `PLUR_FORMATTER`, or `formatter` in config). By default, terminals show progress markers while pipes and files show test output and final results without the marker stream. [#154](https://github.com/rsanheim/plur/pull/154)
* Fix watch reload and shutdown hanging when a job ignores SIGINT: reload, exit, SIGTERM, timeout, and non-terminal SIGINT force-stop remaining jobs after 500ms. [#163](https://github.com/rsanheim/plur/pull/163)
* Split `plur rails` and `plur rake` into separate commands, each running its own configured job once per worker. [#158](https://github.com/rsanheim/plur/pull/158)
* Expand matched directories before distributing tests and preserve RSpec selectors during discovery. [#157](https://github.com/rsanheim/plur/pull/157)
* Simplify configuration and job framework resolution; move execution and supporting packages under `internal/`.
* Refresh documentation and CI image publishing.

## v0.81.1 - 2026-09-12
* Reuse runtime timing history across linked Git worktrees. [#149](https://github.com/rsanheim/plur/pull/149)
* Preserve RSpec, Rails, and Rake worker exit codes; return `70` for Plur errors [#148](https://github.com/rsanheim/plur/pull/148)
* Keep runtime history intact after interrupted or failing runs; save only successful runs with examples.

## v0.80.1 - 2026-09-03
* Add hidden `--dev-profile DIR` flag (or `PLUR_DEV_PROFILE`) that writes CPU, heap, goroutine, and goroutine-leak profiles at exit for any plur command [#145](https://github.com/rsanheim/plur/pull/145)
* Add goroutine leak checks to the Go test suite
* Apply go fix modernizers, gate lint:go on go fix -diff, and detect test files with GlobWalk [#141](https://github.com/rsanheim/plur/pull/141)
* Add golangci-lint, go mod tidy -diff, and govulncheck to lint:go

## v0.80.0-rc.4 - 2026-08-29
* Watch runs independent targets concurrently and skips duplicate in-flight targets [#134](https://github.com/rsanheim/plur/pull/134).
* Watch stops and reaps active children cleanly on Ctrl-C and other shutdown paths [#135](https://github.com/rsanheim/plur/pull/135).
* Watch reload is now explicit through `reload` or SIGHUP [#136](https://github.com/rsanheim/plur/pull/136).
* Windows release builds work again after removing the Unix-only stdin workaround [#133](https://github.com/rsanheim/plur/pull/133).

## v0.80.0-rc.3 - 2026-08-24
* Extract watch.Controller: the watch session loop as a testable type

## v0.80.0-rc.2 - 2026-08-16
* Minitest support now uses a standard minitest plugin instead of scraping minitest's prose output; this fixes multiple issues [#121](https://github.com/rsanheim/plur/pull/121)
  * proper stdout streaming from the tests or code under test
  * progress counts are exact and failure details are properly attributed `Klass#test [file:line]` and renumbered across workers under one `Failures:` header, 
  * per-test runtimes for runtime-based worker distribution 
  * uses minitest's error-only reporting - a worker whose tests all raise now reports minitest's own counts (`0 failures, N errors`) instead of counting every error as a failure
* Fix minitest passthrough args after `--` (e.g. `plur -- --seed 1234`)
* Fix RSpec errored-worker stdout being printed three times — unconsumed lines now have exactly one display path [#122](https://github.com/rsanheim/plur/pull/122)

## v0.80.0-rc.1 - 2026-08-03
* Build with Go 1.26.5 #108
* Update e-dant/watcher to 0.14.5 - #99
* Fix 'exit' from plur watch on incidental stdin - #104

## v0.72.2 - 2026-07-20
* fix: number `:aggregate_failures` sub-failures (e.g. `2.1)`) correctly instead of leaking the `‽` placeholder [#96](https://github.com/rsanheim/plur/pull/96)

## v0.72.1 - 2026-07-20
* perf: stop serializing unused per-example exception data [#95](https://github.com/rsanheim/plur/pull/95)

## v0.72.0 - 2026-07-19
* Breaking: `--color` is now git-style — `--color=auto|always|never` (`true`/`false` accepted as aliases for `always`/`never`), default `auto`: colored on a terminal, plain when piped or redirected (agents, CI, log files). Bare `--color` and `--no-color` are removed; both now error with messages pointing at the valid forms. [#89](https://github.com/rsanheim/plur/pull/89)
* `PLUR_COLOR` respects same values; `NO_COLOR` always disables color.
* `plur doctor` shows the resolved color decision and its source (e.g. `Color: false (not a tty)`).
* Piped runs against projects on RSpec < 3.6 no longer fail with `invalid option: --force-color` — non-TTY runs now pass `--no-color` (which predates 3.6) to RSpec workers.

## v0.71.0 - 2026-07-11
* Environment variables now take precedence over config file values (`CLI flag > env > config > default`), matching conventional CLI precedence; previously a committed `.plur.toml` value overrode an env var [#88](https://github.com/rsanheim/plur/pull/88).
* Add `PLUR_WORKERS` as the primary worker-count env var; `PARALLEL_TEST_PROCESSORS` remains as a legacy fallback (`PLUR_WORKERS` wins when both are set).
* `install.sh`: fail clearly on platforms with no prebuilt binary (e.g. Intel macOS) [#73](https://github.com/rsanheim/plur/pull/73).

## v0.70.0 - 2026-06-14
* Breaking: job commands are now static executable-plus-args definitions; `{{target}}` placeholders are no longer supported in `cmd` and are rejected at config validation. Resolved targets are appended automatically in run and watch modes.
* Breaking: configure `install.sh` with environment variables only (`PLUR_VERSION`, `PLUR_INSTALL_PATH`); the `--version` and `--install-path` flags are removed. The default install directory is `~/.local/bin`, or `/usr/local/bin` when `~/.local/bin` doesn't exist.
* Speed up framework/job detection: apply ignores and exit early on detction (e.g. startup 49ms -> 6ms on a tree with 30k files under `node_modules`).
* Shrink release binaries ~11% by embedding only the current platform's watcher binary, replacing `text/template` in watch with a simple token renderer, and building with `-trimpath` [#70](https://github.com/rsanheim/plur/pull/70).
* Watch improvements:
  * Make `plur watch find` match live watch behavior, including ignore rules, path admission, target selection, and output.
  * Support watch jobs with no targets (`no_targets = true`).
  * Reject watched paths that resolve outside the project directory, resolve symlinked input paths, and dedupe missing-target warnings.
  * Validate watch glob patterns at config load so bad config fails early with clear errors.
  * Fix `plur watch install` on Windows by using slash-normalized embedded watcher paths.
  * Fix error output so REPL run failures print plain stderr.

## v0.60.0 - 2026-06-06
* Improve help text: add examples, group commands, and hide irrelevant flags [#63](https://github.com/rsanheim/plur/pull/63)

## v0.57.0 - 2026-05-22
* add experimental --rspec-split flag for splitting long-running spec files across workers [#60](https://github.com/rsanheim/plur/pull/60)
* overhaul runtime tracking to support better runtime-based grouping and splitting

## v0.56.0 - 2026-05-12
* Add `--exclude-pattern` for excluding files from plur file discovery before sending to workers [#58](https://github.com/rsanheim/plur/pull/58)

## v0.55.0 - 2026-05-06
* Add `plur rails <args>` and `plur rake <args>` for running configured Rails/Rake jobs once per worker. Arguments are appended literally; use `--` to pass flags through (e.g. `plur rails db:migrate -n 4 -- --trace`).
* Breaking: the hardcoded `plur db:create`, `plur db:migrate`, `plur db:setup` subcommands are removed. Use `plur rails db:create -n 4` etc. instead.
* Breaking: plur no longer sets `RAILS_ENV=test` automatically for database tasks; set it in your shell or pin it via job env in `.plur.toml`.
* Fix run-summary phrasing: `-n 1` now reads `serially` (was `in parallel using 1 workers`); singular worker counts pluralize correctly.

## v0.51.0 - 2026-04-29
* Use four workers by default for parallel runs [#45](https://github.com/rsanheim/plur/pull/45) 

## v0.50.0 - 2026-04-22
* Merge user watch config with defaults; reject duplicate watch names [#40](https://github.com/rsanheim/plur/pull/40)

## v0.46.1 - 2026-04-16
* Move framework adapters into framework package
* Fix install task to report correct version and warn on PATH shadowing [#36](https://github.com/rsanheim/plur/pull/36)

## v0.46.0 - 2026-04-04

* Config validation now fails fast at startup for jobs without commands, unknown frameworks, undefined watch jobs, and invalid watch templates [#32](https://github.com/rsanheim/plur/pull/32)
* Bump Go to 1.25.8 for stdlib vulnerability fixes [#18](https://github.com/rsanheim/plur/pull/18)
* Internal: consolidate config resolution into `internal/runtime` package

## v0.45.0 - 2026-03-08
* switch to our own kongtoml wrapper around BurntSushi/toml for toml 1.1; better error handling

## v0.41.1 - 2026-03-06
* even more housekeeping

## v0.40.0 - 2026-02-28
* Get things in order for a proper OSS release: move all plur to top level; clean up docs and cruft
* Consolidate target pattern resolution into framework package
* Fix minitest progress dots lost when `puts` output is interleaved on the same line
* fix: use %w instead of %v for error wrapping
* Support `--tag` flag for RSpec tag filtering: `plur --tag=slow --tag=integration` (repeatable, RSpec only)
* Add `--` passthrough for forwarding arbitrary args to the test framework: `plur spec/ -- --seed 1234`

## v0.30.0 - 2026-02-04

* **Config file precedence changed**: Config files now load in order `~/.plur.toml` → `.plur.toml` → `PLUR_CONFIG_FILE`, with later files overriding earlier values. Previously, the order was reversed. This means project-local `.plur.toml` now correctly overrides global `~/.plur.toml` settings.
* Add `plur/framework` package with framework-aware command building
* Add `ResolveReason` enum to track why a job was selected (explicit, inferred, default)
* Simplify runner by moving command-building logic into framework package
* Add verbose flag support to database tasks; consolidate dry run output a bit

## v0.24.0 - 2026-01-27
* Adopt sync.WaitGroup.Go() from Go 1.25
* Add thread-safety to CustomTextHandler for concurrent logging
* Add appraisal2 for multi-version RSpec testing

## v0.23.1 - 2026-01-16
* Fix release script changelog duplicate PRs and missing blank lines

## v0.23.0 - 2026-01-15
* Remove undocumented --tty flag, use only --force-color

## v0.22.0 - 2026-01-14
* Concurrency fixes; Fix minitest 'E' progress indicator not displaying

## v0.21.0 - 2026-01-12
* Simplify Docker install script
* Ruby and bundler 4

## v0.20.2 - 2025-12-14
* Fix watch mode dropping first command after file events

## v0.20.1 - 2025-12-14
* Fix data race in CurrentFile access between stdout/stderr goroutines

## v0.20.0 - 2025-12-13
* changelog fix: Use gh pr list for better PR detection
* Allow enabling race detection via PLUR_RACE

## v0.19.0 - 2025-12-09
* Refactor watch mode with new `FileEventHandler` and `Debouncer` components
* Fix watch mode target batching - multiple file changes now properly batched and deduplicated
* Fix reload panic in watch mode via dedicated reload channel
* Reduce default debounce from 100ms to 30ms for more responsive watch mode
* Improve error message: "No default spec/test files found using default patterns"

## v0.18.1 - 2025-12-09
* Benchmarking fix: use the same command as turbo_tests for our comparison
* other misc internal cleanups

## v0.18.0 - 2025-12-06
* Add `--rspec-trace` flag to prefix stdout/stderr with source file path
* Fix duplicate "Pending:" headers in multi-worker output

## v0.17.2 - 2025-12-04
* Fix duplicate Failures headers in multi-worker output

## v0.17.1 - 2025-12-04
* Pending specs output

## v0.17.0 - 2025-12-02
* Watcher consolidation

## v0.16.0 - 2025-12-01
* Stream stdout for RSpec tests

## v0.15.5 - 2025-11-30
* Internal clean up; remove `colour` option

## v0.15.4 - 2025-11-30
* feat: add comprehensive benchstat integration for scale testing

## v0.15.3 - 2025-11-29
* Actually fix release notes (remove changelog:disable that blocked --release-notes flag)

## v0.15.2 - 2025-11-29
* Fix release notes not appearing in GitHub releases

## v0.15.1 - 2025-11-29
* Add `script/bench-git`

## v0.15.0 - 2025-11-28

* Redesign Runner

## v0.14.0 - 2025-11-28
* more docs clean up
* Clean ups
* Remove framework hints
* Migrate release process to GitHub Actions

## v0.13.0 - 2025-11-25
* Major internal refactor (task→job)
* Remove dead code: test-only getters and unused Ruby helper

## v0.12.0 - 2025-10-31

* Add plur watch reload command
* rename to targets in watch
* Remove default formatter from watch command
* Cleanup old docs

## v0.11.0 - 2025-10-17

* Default to Rspec; fail fast if custom task doesn't exist
* Modernize python mkdocs
* Release testing and refinement
* add gh cli for circle
* Update rails example project

## v0.10.0 - 2025-08-21

* Consolidate to `Task` to for defining how to run things
* fix: align plur doctor output formatting
* Change trigger phrase for automated review
* Performance optimizations and benchmarking infrastructure

## v0.9.11 - 2025-08-13

* Fix "-C" flag for change dir

## v0.9.10 - 2025-08-13
* Implement RSpec-style adaptive duration formatting
* Use doublestar for globs

## v0.9.9 - 2025-08-12

* Improve database tasks spec
* Clean up docs
* Fix watcher binary install; fix DB task error handling
* gitignore plur-race binary
* Wire up CircleCI MCP
* Re org specs

## v0.9.4 - 2025-07-31

* Add script/install-docker

## v0.9.3 - 2025-07-31

* Default first worker DB number to 1 for parallel specs / DB setup
* Clean up old WIP docs

## v0.9.2 - 2025-07-30

* Config file improvements

## v0.9.1 - 2025-07-22

* Add multi-platform build support
* PLUR: final renames and clean up

## v0.9.0 - 2025-07-17

* PLUR - the big rename
  - Updated all references in code, documentation, and scripts
  - Binary is now `plur` instead of `rux`
  - Configuration files are now `.plur.toml` instead of `.rux.toml`
  - Home directory is now `~/.plur/` instead of `~/.rux/`
* Update backspin v060

## v0.8.2 - 2025-07-11

* Removing tracing
* Clean up WIP docs

## v0.8.1 - 2025-07-11

* release process needs work 

## v0.8.0 - 2025-07-11

* Minitest clean up
* Minitest support - simplify reporting; support minitest-reporters
* new line after results
* Refactoring test handling 2
* Minitest 3
* Bundler overhead findings
* Backport mkdocs improvements

## v0.7.5 - 2025-06-22

* Use installed plur for integration specs; update specs
* Simple config file
* clean up benchmark more
* Moving more stuff to plur

## v0.7.2 - 2025-06-21

* Benchmark cleanup
* Clean up
* Docker
* Cleaning up rakefile and build

## v0.7.1 - 2025-06-17

* Fix file load time; clean up StreamingMessage

## v0.7.0 - 2025-06-17

* Replace urfave/cli with Kong
* Convert all tests to use testify assertions

## v0.6.10 - 2025-06-15

* Consolidating init

## v0.6.9 - 2025-06-12
Lotsa internal cleanup
* Extract execution logic and add Kong CLI experiment
* Add the integration test to CI (oops)
* get caching working for integration in CI
* Planning for auto config
* sort and clean up.
* Fix release thinger

## v0.6.8 - 2025-06-12

* Fix: update ci
* Migrate documentation from Jekyll to MkDocs

## v0.6.7 - 2025-06-12

* Trying out Kong CLI
* GitHub mcp setup
* Reorg all test projects to fixtures/projects
* Update and reorg docs
* Update backspint to latest 0.4.1; update logging

### v0.6.6 (2025-06-08)

- Extract watcher downloader into separate module
- Various test suite fixes and cleanup
- CI configuration improvements

### v0.6.5 (2025-06-08)
- Fast parallel test runner for Ruby/RSpec via runtime-based test distribution
- Watcher mode support
- Backspin (formerly dubplate) for CLI testing
- Test cleanup
- Test project cleanup

### v0.0.1 (2025-05-22)
- Initial project creation!
- Basic parallel test execution
- CI setup
- Colorized output support
- Single formatter support

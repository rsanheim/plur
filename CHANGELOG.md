# plur CHANGELOG

## Unreleased

* Runtime cache files are named after their project, for example `~/.plur/runtime/rubocop-5a1129c4bc21edab.json`. Plur starts a new cache under the new name on the next full run; cache files named only by a hash are no longer read and can be deleted.
* `--rspec-split` gives each worker the whole spec file and splits its examples by a hash of each example's id, so every example runs exactly once. `--tag`, exclusion filters, and new examples behave as in an unsplit run, and splitting no longer depends on file mtimes, sizes, or which worktree recorded the timings. Plur fails a split run if workers load different examples or an example runs twice. Split chunks are balanced by time from the file's last split run, and a file with no recorded runtime is split across workers that would otherwise sit idle. The runtime cache stores one runtime per file, plus per-bucket seconds (`split_seconds`) for split files; focused and tagged runs save nothing, and `plur doctor` no longer prints file and example counts.

## v0.82.3 - 2026-12-04

* Fix Enter in Minitest watch mode so it runs all matching tests. [#227](https://github.com/rsanheim/plur/pull/227)
* Reduce runtime-cache size and load large caches in parallel. Plur rebuilds existing timing data on the next full test run after upgrading. [#218](https://github.com/rsanheim/plur/pull/218)
* Update Bundler to 4.1.1, refresh development gems, and remove Guard. Update the Rails fixture to websocket-driver 0.9.1 and websocket-extensions 0.3.0. [#226](https://github.com/rsanheim/plur/pull/226), [#225](https://github.com/rsanheim/plur/pull/225), [#224](https://github.com/rsanheim/plur/pull/224)

## v0.82.2 - 2026-11-28

* Fix "Failed examples" rerun commands on multi-worker RSpec runs. When failing examples share a line (loops, shared examples), plur now prints the same rerun line as RSpec, with the example id (`rspec ./spec/foo_spec.rb[1:1]`), instead of a `file:line` that reruns every example on that line. [#222](https://github.com/rsanheim/plur/pull/222)
* Build with Go 1.27.4 and update kong, doublestar, go-json, x/term, and x/sys. [#199](https://github.com/rsanheim/plur/pull/199), [#180](https://github.com/rsanheim/plur/pull/180), [#201](https://github.com/rsanheim/plur/pull/201), [#202](https://github.com/rsanheim/plur/pull/202), [#203](https://github.com/rsanheim/plur/pull/203), [#204](https://github.com/rsanheim/plur/pull/204)
* Development, CI, and docs upkeep: Ruby 4.0.10, Bundler 4.1.0, fixture gem updates, isolated HOME per spec example, CI caching, and the plur.run docs site. [#185](https://github.com/rsanheim/plur/pull/185), [#187](https://github.com/rsanheim/plur/pull/187), [#188](https://github.com/rsanheim/plur/pull/188), [#190](https://github.com/rsanheim/plur/pull/190), [#191](https://github.com/rsanheim/plur/pull/191), [#194](https://github.com/rsanheim/plur/pull/194), [#195](https://github.com/rsanheim/plur/pull/195), [#196](https://github.com/rsanheim/plur/pull/196), [#197](https://github.com/rsanheim/plur/pull/197), [#200](https://github.com/rsanheim/plur/pull/200), [#206](https://github.com/rsanheim/plur/pull/206), [#207](https://github.com/rsanheim/plur/pull/207), [#208](https://github.com/rsanheim/plur/pull/208), [#211](https://github.com/rsanheim/plur/pull/211), [#215](https://github.com/rsanheim/plur/pull/215), [#216](https://github.com/rsanheim/plur/pull/216), [#217](https://github.com/rsanheim/plur/pull/217), [#219](https://github.com/rsanheim/plur/pull/219), [#220](https://github.com/rsanheim/plur/pull/220)

## v0.82.1 - 2026-10-20

* Save runtime data from runs with failing examples. [#177](https://github.com/rsanheim/plur/pull/177)

## v0.82.0 - 2026-09-26

* Add `--formatter=auto|progress|summary` (`-f`, `PLUR_FORMATTER`, or `formatter` in config). By default, terminals show progress markers while pipes and files show test output and final results without the marker stream. [#154](https://github.com/rsanheim/plur/pull/154)
* Fix watch reload and shutdown hanging when a job ignores SIGINT: reload, exit, SIGTERM, timeout, and non-terminal SIGINT force-stop remaining jobs after 500ms. [#163](https://github.com/rsanheim/plur/pull/163)
* Split `plur rails` and `plur rake` into separate commands, each running its own configured job once per worker. [#158](https://github.com/rsanheim/plur/pull/158)
* Expand matched directories before distributing tests and preserve RSpec selectors during discovery. [#157](https://github.com/rsanheim/plur/pull/157)
* Simplify configuration and job framework resolution; move execution and supporting packages under `internal/`. [#150](https://github.com/rsanheim/plur/pull/150), [#151](https://github.com/rsanheim/plur/pull/151), [#157](https://github.com/rsanheim/plur/pull/157), [#158](https://github.com/rsanheim/plur/pull/158)
* Refresh documentation and CI image publishing. [#159](https://github.com/rsanheim/plur/pull/159), [#160](https://github.com/rsanheim/plur/pull/160), [#161](https://github.com/rsanheim/plur/pull/161)

## v0.81.1 - 2026-09-12
* Reuse runtime timing history across linked Git worktrees. [#149](https://github.com/rsanheim/plur/pull/149)
* Preserve RSpec, Rails, and Rake worker exit codes; return `70` for Plur errors [#148](https://github.com/rsanheim/plur/pull/148)
* Keep runtime history intact after interrupted or failing runs; save only successful runs with examples. [#148](https://github.com/rsanheim/plur/pull/148)

## v0.80.1 - 2026-09-03
* Add hidden `--dev-profile DIR` flag (or `PLUR_DEV_PROFILE`) that writes CPU, heap, goroutine, and goroutine-leak profiles at exit for any plur command [#145](https://github.com/rsanheim/plur/pull/145)
* Add goroutine leak checks to the Go test suite [#142](https://github.com/rsanheim/plur/pull/142)
* Apply go fix modernizers, gate lint:go on go fix -diff, and detect test files with GlobWalk [#141](https://github.com/rsanheim/plur/pull/141)
* Add golangci-lint, go mod tidy -diff, and govulncheck to lint:go [#140](https://github.com/rsanheim/plur/pull/140)

## v0.80.0-rc.4 - 2026-08-29
* Watch runs independent targets concurrently and skips duplicate in-flight targets [#134](https://github.com/rsanheim/plur/pull/134).
* Watch stops and reaps active children cleanly on Ctrl-C and other shutdown paths [#135](https://github.com/rsanheim/plur/pull/135).
* Watch reload is now explicit through `reload` or SIGHUP [#136](https://github.com/rsanheim/plur/pull/136).
* Windows release builds work again after removing the Unix-only stdin workaround [#133](https://github.com/rsanheim/plur/pull/133).

## v0.80.0-rc.3 - 2026-08-24
* Extract watch.Controller: the watch session loop as a testable type [#129](https://github.com/rsanheim/plur/pull/129)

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
* Add `PLUR_WORKERS` as the primary worker-count env var; `PARALLEL_TEST_PROCESSORS` remains as a legacy fallback (`PLUR_WORKERS` wins when both are set) [#88](https://github.com/rsanheim/plur/pull/88).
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
  * Fix `plur watch install` on Windows by using slash-normalized embedded watcher paths [#70](https://github.com/rsanheim/plur/pull/70).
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
* Move framework adapters into framework package [#42](https://github.com/rsanheim/plur/pull/42)
* Fix install task to report correct version and warn on PATH shadowing [#36](https://github.com/rsanheim/plur/pull/36)

## v0.46.0 - 2026-04-04

* Config validation now fails fast at startup for jobs without commands, unknown frameworks, undefined watch jobs, and invalid watch templates [#32](https://github.com/rsanheim/plur/pull/32)
* Bump Go to 1.25.8 for stdlib vulnerability fixes [#18](https://github.com/rsanheim/plur/pull/18)
* Internal: consolidate config resolution into `internal/runtime` package [#32](https://github.com/rsanheim/plur/pull/32)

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

* **Config file precedence changed**: Config files now load in order `~/.plur.toml` → `.plur.toml` → `PLUR_CONFIG_FILE`, with later files overriding earlier values. Previously, the order was reversed. This means project-local `.plur.toml` now correctly overrides global `~/.plur.toml` settings. [#186](https://github.com/rsanheim/plur/pull/186)
* Add `plur/framework` package with framework-aware command building [#186](https://github.com/rsanheim/plur/pull/186)
* Add `ResolveReason` enum to track why a job was selected (explicit, inferred, default)
* Simplify runner by moving command-building logic into framework package
* Add verbose flag support to database tasks; consolidate dry run output a bit [#183](https://github.com/rsanheim/plur/pull/183)

## v0.24.0 - 2026-01-27
* Adopt sync.WaitGroup.Go() from Go 1.25 [#182](https://github.com/rsanheim/plur/pull/182)
* Add thread-safety to CustomTextHandler for concurrent logging [#181](https://github.com/rsanheim/plur/pull/181)
* Add appraisal2 for multi-version RSpec testing [#179](https://github.com/rsanheim/plur/pull/179)

## v0.23.1 - 2026-01-16
* Fix release script changelog duplicate PRs and missing blank lines [#177](https://github.com/rsanheim/plur/pull/177)

## v0.23.0 - 2026-01-15
* Remove undocumented --tty flag, use only --force-color [#175](https://github.com/rsanheim/plur/pull/175)

## v0.22.0 - 2026-01-14
* Concurrency fixes; Fix minitest 'E' progress indicator not displaying #171 [#171](https://github.com/rsanheim/plur/pull/171)

## v0.21.0 - 2026-01-12
* Simplify Docker install script [#170](https://github.com/rsanheim/plur/pull/170)
* Ruby and bundler 4 [#169](https://github.com/rsanheim/plur/pull/169)

## v0.20.2 - 2025-12-14
* Fix watch mode dropping first command after file events [#166](https://github.com/rsanheim/plur/pull/166)

## v0.20.1 - 2025-12-14
* Fix data race in CurrentFile access between stdout/stderr goroutines [#165](https://github.com/rsanheim/plur/pull/165)

## v0.20.0 - 2025-12-13
* changelog fix: Use gh pr list for better PR detection [#164](https://github.com/rsanheim/plur/pull/164)
* Allow enabling race detection via PLUR_RACE [#163](https://github.com/rsanheim/plur/pull/163)

## v0.19.0 - 2025-12-09
* Refactor watch mode with new `FileEventHandler` and `Debouncer` components [#158](https://github.com/rsanheim/plur/pull/158)
* Fix watch mode target batching - multiple file changes now properly batched and deduplicated
* Fix reload panic in watch mode via dedicated reload channel
* Reduce default debounce from 100ms to 30ms for more responsive watch mode
* Improve error message: "No default spec/test files found using default patterns"

## v0.18.1 - 2025-12-09
* Benchmarking fix: use the same command as turbo_tests for our comparison [#156](https://github.com/rsanheim/plur/pull/156)
* other misc internal cleanups

## v0.18.0 - 2025-12-06
* Add `--rspec-trace` flag to prefix stdout/stderr with source file path [#153](https://github.com/rsanheim/plur/pull/153)
* Fix duplicate "Pending:" headers in multi-worker output

## v0.17.2 - 2025-12-04
* Fix duplicate Failures headers in multi-worker output [#149](https://github.com/rsanheim/plur/pull/149)

## v0.17.1 - 2025-12-04
* Pending specs output [#147](https://github.com/rsanheim/plur/pull/147)

## v0.17.0 - 2025-12-02
* Watcher consolidation [#146](https://github.com/rsanheim/plur/pull/146)

## v0.16.0 - 2025-12-01
* Stream stdout for RSpec tests [#143](https://github.com/rsanheim/plur/pull/143)

## v0.15.5 - 2025-11-30
* Internal clean up; remove `colour` option

## v0.15.4 - 2025-11-30
* feat: add comprehensive benchstat integration for scale testing [#142](https://github.com/rsanheim/plur/pull/142)

## v0.15.3 - 2025-11-29
* Actually fix release notes (remove changelog:disable that blocked --release-notes flag)

## v0.15.2 - 2025-11-29
* Fix release notes not appearing in GitHub releases

## v0.15.1 - 2025-11-29
* Add `script/bench-git` [#140](https://github.com/rsanheim/plur/pull/140)

## v0.15.0 - 2025-11-28

* Redesign Runner [#139](https://github.com/rsanheim/plur/pull/139)

## v0.14.0 - 2025-11-28
* more docs clean up [#138](https://github.com/rsanheim/plur/pull/138)
* Clean ups [#137](https://github.com/rsanheim/plur/pull/137)
* Remove framework hints [#136](https://github.com/rsanheim/plur/pull/136)
* Migrate release process to GitHub Actions [#135](https://github.com/rsanheim/plur/pull/135)

## v0.13.0 - 2025-11-25
* Major internal refactor (task→job) [#131](https://github.com/rsanheim/plur/pull/131)
* Remove dead code: test-only getters and unused Ruby helper [#133](https://github.com/rsanheim/plur/pull/133)

## v0.12.0 - 2025-10-31

* Add plur watch reload command [#126](https://github.com/rsanheim/plur/pull/126)
* rename to targets in watch [#125](https://github.com/rsanheim/plur/pull/125)
* Remove default formatter from watch command [#124](https://github.com/rsanheim/plur/pull/124)
* Cleanup old docs [#118](https://github.com/rsanheim/plur/pull/118)

## v0.11.0 - 2025-10-17

* Default to Rspec; fail fast if custom task doesn't exist [#116](https://github.com/rsanheim/plur/pull/116)
* Modernize python mkdocs [#115](https://github.com/rsanheim/plur/pull/115)
* Release testing and refinement [#114](https://github.com/rsanheim/plur/pull/114)
* add gh cli for circle [#113](https://github.com/rsanheim/plur/pull/113)
* Update rails example project [#112](https://github.com/rsanheim/plur/pull/112)

## v0.10.0 - 2025-08-21

* Consolidate to `Task` to for defining how to run things [#100](https://github.com/rsanheim/plur/pull/100)
* fix: align plur doctor output formatting [#104](https://github.com/rsanheim/plur/pull/104)
* Change trigger phrase for automated review [#102](https://github.com/rsanheim/plur/pull/102)
* Performance optimizations and benchmarking infrastructure [#99](https://github.com/rsanheim/plur/pull/99)

## v0.9.11 - 2025-08-13

* Fix "-C" flag for change dir [#98](https://github.com/rsanheim/plur/pull/98)

## v0.9.10 - 2025-08-13
* Implement RSpec-style adaptive duration formatting [#94](https://github.com/rsanheim/plur/pull/94)
* Use doublestar for globs [#90](https://github.com/rsanheim/plur/pull/90)

## v0.9.9 - 2025-08-12

* Improve database tasks spec: [#83](https://github.com/rsanheim/plur/pull/83)
* Clean up docs [#82](https://github.com/rsanheim/plur/pull/82)
* Fix watcher binary install; fix DB task error handling [#81](https://github.com/rsanheim/plur/pull/81)
* gitignore plur-race binary [#80](https://github.com/rsanheim/plur/pull/80)
* Wire up CircleCI MCP [#77](https://github.com/rsanheim/plur/pull/77)
* Re org specs [#76](https://github.com/rsanheim/plur/pull/76)

## v0.9.4 - 2025-07-31

* Add script/install-docker [#74](https://github.com/rsanheim/plur/pull/74)

## v0.9.3 - 2025-07-31

* Default first worker DB number to 1 for parallel specs / DB setup [#75](https://github.com/rsanheim/plur/pull/75)
* Clean up old WIP docs [#73](https://github.com/rsanheim/plur/pull/73)

## v0.9.2 - 2025-07-30

* Config file improvements [#72](https://github.com/rsanheim/plur/pull/72)

## v0.9.1 - 2025-07-22

* Add multi-platform build support [#70](https://github.com/rsanheim/plur/pull/70)
* PLUR: final renames and clean up  [#69](https://github.com/rsanheim/plur/pull/69)

## v0.9.0 - 2025-07-17

* PLUR - the big rename [#51](https://github.com/rsanheim/plur/pull/51)
  - Updated all references in code, documentation, and scripts
  - Binary is now `plur` instead of `rux`
  - Configuration files are now `.plur.toml` instead of `.rux.toml`
  - Home directory is now `~/.plur/` instead of `~/.rux/`
* Update backspin v060 [#68](https://github.com/rsanheim/plur/pull/68)

## v0.8.2 - 2025-07-11

* Removing tracing [#67](https://github.com/rsanheim/plur/pull/67)
* Clean up WIP docs [#66](https://github.com/rsanheim/plur/pull/66)

## v0.8.1 - 2025-07-11

* release process needs work 

## v0.8.0 - 2025-07-11

* Minitest clean up [#65](https://github.com/rsanheim/plur/pull/65)
* Minitest support - simplify reporting; support minitest-reporters [#64](https://github.com/rsanheim/plur/pull/64)
* new line after results [#63](https://github.com/rsanheim/plur/pull/63)
* Refactoring test handling 2 [#59](https://github.com/rsanheim/plur/pull/59)
* Minitest 3 [#62](https://github.com/rsanheim/plur/pull/62)
* Bundler overhead findings [#61](https://github.com/rsanheim/plur/pull/61)
* Backport mkdocs improvements [#60](https://github.com/rsanheim/plur/pull/60)

## v0.7.5 - 2025-06-22

* Use installed plur for integration specs; update specs [#58](https://github.com/rsanheim/plur/pull/58)
* Simple config file [#56](https://github.com/rsanheim/plur/pull/56)
* clean up benchmark more [#55](https://github.com/rsanheim/plur/pull/55)
* Moving more stuff to plur [#54](https://github.com/rsanheim/plur/pull/54)

## v0.7.2 - 2025-06-21

* Benchmark cleanup [#53](https://github.com/rsanheim/plur/pull/53)
* Clean up [#52](https://github.com/rsanheim/plur/pull/52)
* Docker [#48](https://github.com/rsanheim/plur/pull/48)
* Cleaning up rakefile and build [#49](https://github.com/rsanheim/plur/pull/49)

## v0.7.1 - 2025-06-17

* Fix file load time; clean up StreamingMessage [#47](https://github.com/rsanheim/plur/pull/47)

## v0.7.0 - 2025-06-17

* Replace urfave/cli with Kong [#44](https://github.com/rsanheim/plur/pull/44)
* Convert all tests to use testify assertions [#45](https://github.com/rsanheim/plur/pull/45)

## v0.6.10 - 2025-06-15

* Consolidating init [#43](https://github.com/rsanheim/plur/pull/43)

## v0.6.9 - 2025-06-12
Lotsa internal cleanup
* Extract execution logic and add Kong CLI experiment [#31](https://github.com/rsanheim/plur/pull/31)
* Add the integration test to CI (oops) [#41](https://github.com/rsanheim/plur/pull/41)
* get caching working for integration in CI [#40](https://github.com/rsanheim/plur/pull/40)
* Planning for auto config [#35](https://github.com/rsanheim/plur/pull/35)
* sort and clean up. [#39](https://github.com/rsanheim/plur/pull/39)
* Fix release thinger [#38](https://github.com/rsanheim/plur/pull/38)

## v0.6.8 - 2025-06-12

* Fix: update ci [#37](https://github.com/rsanheim/plur/pull/37)
* Migrate documentation from Jekyll to MkDocs [#33](https://github.com/rsanheim/plur/pull/33)

## v0.6.7 - 2025-06-12

* Trying out Kong CLI [#29](https://github.com/rsanheim/plur/pull/29)
* GitHub mcp setup [#32](https://github.com/rsanheim/plur/pull/32)
* Reorg all test projects to fixtures/projects: [#25](https://github.com/rsanheim/plur/pull/25)
* Update and reorg docs [#24](https://github.com/rsanheim/plur/pull/24)
* Update backspint to latest 0.4.1; update logging [#23](https://github.com/rsanheim/plur/pull/23)

### v0.6.6 (2025-06-08)

- Extract watcher downloader into separate module
- Various test suite fixes and cleanup
- CI configuration improvements

### v0.6.5 (2025-06-08)
- Fast parallel test runner for Ruby/RSpec via runtime-based test distribution  ([#12](https://github.com/rsanheim/plur/pull/12), [#15](https://github.com/rsanheim/plur/pull/15))
- Watcher mode support ([#19](https://github.com/rsanheim/plur/pull/19), [#20](https://github.com/rsanheim/plur/pull/20))
- Backspin (formerly dubplate) for CLI testing ([#18](https://github.com/rsanheim/plur/pull/18))
- Test cleanup ([#13](https://github.com/rsanheim/plur/pull/13), [#14](https://github.com/rsanheim/plur/pull/14), [#17](https://github.com/rsanheim/plur/pull/17))
- Test project cleanup ([#21](https://github.com/rsanheim/plur/pull/21))

### v0.0.1 (2025-05-22)
- Initial project creation!
- Basic parallel test execution
- CI setup ([#6](https://github.com/rsanheim/plur/pull/6))
- Colorized output support ([#9](https://github.com/rsanheim/plur/pull/9), [#10](https://github.com/rsanheim/plur/pull/10))
- Single formatter support ([#11](https://github.com/rsanheim/plur/pull/11))

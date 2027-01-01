# Setup Scripts

## bench-suite

Runs the pinned benchmark manifest with hyperfine and writes structured trend
results under a host-scoped output directory.

### Usage

```bash
# Run every project in benchmarks/projects.yml
./script/bench-suite
# Run one manifest project
./script/bench-suite --only backspin
# Write into the project tmp tree
./script/bench-suite --out ./tmp/bench
# Skip the static HTML report hook
./script/bench-suite --no-report
# See all options
./script/bench-suite --help
```

### What it does

1. Reads `benchmarks/projects.yml`
2. Clones or updates each pinned target under the output root
3. Installs the target bundle in `vendor/bundle`
4. Runs one hyperfine invocation per target
5. Writes `hyperfine.json`, enriched `result.json`, `output.log`, `run.json`, and append-only `index.jsonl`
6. Refreshes the static report with `script/bench-report`

### Requirements

* `hyperfine` (install with `brew install hyperfine`)
* `plur` binary in PATH (`bin/rake install`)
* Bundler and git for provisioning target projects

### Output

By default, results are saved under `tmp/bench/<host>/`:
* `runs/<run-id>/run.json` - run metadata
* `runs/<run-id>/<project>/hyperfine.json` - raw hyperfine export
* `runs/<run-id>/<project>/result.json` - hyperfine data with plur/target/host metadata
* `index.jsonl` - one trend row per hyperfine result element
* `site/index.html` - static dashboard from `script/bench-report`

### Container corpus

From a clean checkout on macOS or Linux with Docker and Compose installed, run the following command.

```sh
script/bench-suite --corpus
```

Use `--provision-only` to check setup and write a separate provisioning report.
Pass project names to select a subset, for example `script/bench-suite --corpus rack backspin`.
The command builds the Linux binary from the checkout, fetches the commits in
`benchmarks/corpus.yml`, and runs each project in turn. Each entry describes the suite
or subset used by both runners. The image includes a precompiled mise Ruby for the
coordinator. Mise installs each project's pinned Ruby from a binary archive and reuses
it from a persistent Docker volume. A missing archive for the architecture fails setup.
Use `--cold` to allocate fresh caches and remove them after each project. Some gems
compile native extensions. The launcher starts the services requested by each project.

Projects marked blocked in the manifest record their reason without provisioning.

To compare Active Record with MySQL and PostgreSQL, select the two adapter projects.

```sh
script/bench-suite --corpus rails-activerecord-mysql2 rails-activerecord-postgresql
```

Each adapter runs its upstream Rake test task and gives Plur every file that task
selects. Its result records the upstream and selected file counts.
The separate `rails-activerecord` project runs the Arel tests.

Each run prints its output directory under `tmp/corpus/results/`. Open `matrix.md` for the results table.
The accompanying `matrix.json` includes the stock result twice, the plur result, exit statuses, and
the identifiers of failing tests. Look in each project's directory for the commands,
setup logs, and stdout and stderr from each test run. For projects with services,
`service-images.tsv` records each running service's Compose name, image reference,
and immutable image ID. An `equal` result can include
matching failures. A `different` result needs investigation to determine whether the
cause is test order, setup, or plur. A `blocked` result includes the reason the runner
could not complete the comparison.

Projects whose stock suite leaves data behind can set `stock_2_env` to point
the second stock command at separately prepared test services or databases.
Its entry in `result.json` records the environment overrides.

The Minitest comparison checks assertion totals when the stock totals agree.
If the stock runs have identical failure outcomes and different assertion totals,
the result is `blocked` unless another metric establishes a difference. When
tests are flaky, the assertion comparison also requires Plur's complete failure
outcomes to match one of the stock runs. RSpec reports no aggregate assertion count.

An RSpec project with `rspec_replay_seeds: [first, second]` runs stock once per
seed and runs Plur with the first seed. If the failure sets differ, the runner
can replay each worker's exact file arguments and seed with stock RSpec. It reports
`app-order-dependent` when the stock workers reproduce Plur's counts, failure
identities and exit status. The project's result includes the replay commands
and links them to the corresponding worker logs by name.

## benchmark-memory

Runs Go memory benchmarks for plur's critical output handling paths.

### Usage

```bash
# Run all memory benchmarks
./script/benchmark-memory

# Filter to specific benchmarks
./script/benchmark-memory Collector

# Verbose output
./script/benchmark-memory -v
```

### What it does

1. Runs Go benchmarks with `-benchmem` flag
2. Tests memory allocations in TestCollector, StreamHelper, and related code
3. Provides guidance for before/after comparisons using `benchstat`

### Requirements

* Go toolchain
* Optional: `benchstat` for comparing results (`go install golang.org/x/perf/cmd/benchstat@latest`)

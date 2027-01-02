# Contributing

Build Plur locally and run the checks before submitting a pull request.

## Development Setup

```bash
# Clone the repository
git clone https://github.com/rsanheim/plur.git
cd plur

# Install the toolchain pinned in .mise.toml
mise install --yes

# Install dependencies
bundle install
script/bundle-fixtures
go mod download

# Build and install
bin/rake install
```

## Development Workflow

* Run `script/lint` for all lint checks. Use `bin/rake standard:fix` to fix Ruby style issues.
* Run `script/test` to install Plur and run the Ruby suite in parallel.
* For a single spec, run `bin/rspec spec/path/to/file_spec.rb`. Run `bin/rake install` first if you changed Go code.
* Run `bin/rake` before committing to check lint and run the Go and Ruby suites.

## Profiling a Run

The hidden `--dev-profile DIR` flag (or `PLUR_DEV_PROFILE=DIR`) makes any plur command write Go runtime profiles at exit: `cpu.pprof`, `heap.pprof`, `goroutine.txt`, and `goroutineleak.txt` under `DIR/plur-<pid>/`. Inspect the binary profiles with `go tool pprof`; the goroutine files are plain text, and a leak-free run has a `goroutineleak.txt` that starts with `goroutineleak profile: total 0`.

## Pull Request Process

1. Fork the repository
2. Create a feature branch
3. Make your changes
4. Ensure all tests pass
5. Submit a pull request

## Code Style

- Go: Follow standard Go conventions
- Ruby: Use StandardRB (enforced by `bin/rake`)
- Keep changes focused and atomic

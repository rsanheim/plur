# Getting Started

Plur runs tests in Ruby projects that use RSpec, Minitest, or both. Install the
standalone binary to get started; Plur needs no additional Ruby gem.

## Installation

### Homebrew (macOS)

```bash
brew install rsanheim/tap/plur
```

### Shell script (macOS / Linux)

The script detects your platform, downloads the latest release, and verifies its
checksum. It installs to `~/.local/bin` if that directory exists. Otherwise, it
uses `/usr/local/bin` if writable, or creates `~/.local/bin`. Set
`PLUR_INSTALL_PATH` to choose another directory.

```bash
curl -fsSL https://github.com/rsanheim/plur/raw/main/install.sh | sh
```

Two environment variables configure it:

* `PLUR_VERSION` - release tag to install (default: latest release)
* `PLUR_INSTALL_PATH` - install directory

```bash
# Install version 0.60.0
curl -fsSL https://github.com/rsanheim/plur/raw/main/install.sh | PLUR_VERSION=v0.60.0 sh
# Install to /usr/local/bin
curl -fsSL https://github.com/rsanheim/plur/raw/main/install.sh | PLUR_INSTALL_PATH=/usr/local/bin sh
```

### Manual GitHub Releases download (all platforms)

Download the latest release for your platform from [GitHub Releases](https://github.com/rsanheim/plur/releases), extract the archive, and place the `plur` binary somewhere on your PATH.

Available platforms:

* macOS ARM64 (Apple Silicon)
* Linux x86_64
* Linux ARM64
* Windows x86_64 (experimental)

Run `plur self-update` to update a standalone installation on macOS or Linux.

## Verify

```bash
plur --version

# Check your environment for common issues
plur doctor
```

## First Run

```bash
# Run all specs or tests with the default worker count
plur

# Run with a specific number of workers
plur -n 4

# Preview what would run without executing anything
plur --dry-run
```

## Multiple Frameworks

If your project has both `spec/` (RSpec) and `test/` (Minitest) directories, use the `--use` flag to select:

```bash
plur --use=rspec
plur --use=minitest
```

Or set a default in your config file:

```toml
# .plur.toml
use = "minitest"
```

## Watch Mode

See [Watch Mode](features/watch-mode.md) for more details.

```bash
# Watch for changes and re-run tests
plur watch

# Install the watcher binary if needed
plur watch install
```

## Next Steps

* [Usage](usage.md) — full command reference
* [Configuration](configuration.md) — `.plur.toml` options and examples
* [Watch Mode](features/watch-mode.md) — auto-run tests on file changes

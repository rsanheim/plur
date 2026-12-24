package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/rsanheim/plur/internal/term"
)

// WorkerCount is the requested number of workers, before grouping files.
type WorkerCount int

const DefaultWorkerCount WorkerCount = 4

func (n WorkerCount) Validate() error {
	if n < 1 {
		return errors.New("workers must be at least 1")
	}
	return nil
}

// GlobalConfig holds settings that are truly global across all commands
type GlobalConfig struct {
	ColorOutput bool
	ColorSource string // short source tag from term.ResolveColor, shown by doctor and --verbose
	Formatter   term.Formatter
	ConfigPaths ConfigPaths
	Debug       bool
	Verbose     bool
	DryRun      bool
	WorkerCount WorkerCount
	RuntimeDir  string
	FirstIs1    bool // Start TEST_ENV_NUMBER at 1 instead of empty string
	RspecTrace  bool // Prefix stdout/stderr with source file path (RSpec only)
	RspecSplit  bool // EXPERIMENTAL: split long RSpec files across workers

	// Configuration source tracking
	LoadedConfigs []string // List of config files that actually exist and were loaded
}

// IsSerial returns true if running in serial mode (single worker)
func (c *GlobalConfig) IsSerial() bool {
	return c.WorkerCount == 1
}

type ConfigPaths struct {
	PlurHome     string // ~/.plur or $PLUR_HOME
	BinDir       string
	CacheDir     string
	RuntimeDir   string
	FormatterDir string
	RubyLibDir   string // added to ruby $LOAD_PATH via -I for minitest plugin discovery
}

// InitConfigPaths initializes PLUR_HOME if necessary, as well as subdirs inside it.
// By default this will be ~/.plur unless PLUR_HOME is set by the user.
func InitConfigPaths() ConfigPaths {
	plurHome, ok := os.LookupEnv("PLUR_HOME")
	if !ok {
		homeDir, err := os.UserHomeDir()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Fatal error: cannot find home directory and PLUR_HOME not set: %v\n", err)
			os.Exit(1)
		}
		plurHome = filepath.Join(homeDir, ".plur")
	}

	err := os.MkdirAll(plurHome, 0755)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Fatal error: failed to create PLUR_HOME directory: %v\n", err)
		os.Exit(1)
	}

	binDir := filepath.Join(plurHome, "bin")
	cacheDir := filepath.Join(plurHome, "cache")
	runtimeDir := filepath.Join(plurHome, "runtime")
	formatterDir := filepath.Join(plurHome, "formatter")
	rubyLibDir := filepath.Join(plurHome, "config", "ruby")

	paths := []string{binDir, cacheDir, runtimeDir, formatterDir, rubyLibDir}
	for _, path := range paths {
		if err := os.MkdirAll(path, 0755); err != nil {
			fmt.Fprintf(os.Stderr, "Fatal error: failed to create %s directory: %v\n", path, err)
			os.Exit(1)
		}
	}

	return ConfigPaths{
		PlurHome:     plurHome,
		BinDir:       binDir,
		CacheDir:     cacheDir,
		RuntimeDir:   runtimeDir,
		FormatterDir: formatterDir,
		RubyLibDir:   rubyLibDir,
	}
}

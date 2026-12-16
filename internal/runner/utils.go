package runner

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/rsanheim/plur/internal/config"
)

// pluralize returns the singular or plural form of a word based on count
func pluralize(count int, singular, plural string) string {
	if count == 1 {
		return singular
	}
	return plural
}

// workerCountPhrase formats the worker count for run-summary lines.
// IsSerial() (single knob: -n 1) decides serial vs parallel wording;
// count is the actual worker count for the run, which may be clamped
// below WorkerCount when fewer files than workers exist.
func workerCountPhrase(cfg *config.GlobalConfig, count int) string {
	if cfg.IsSerial() {
		return "serially"
	}
	return fmt.Sprintf("in parallel using %d %s", count, pluralize(count, "worker", "workers"))
}

func toStdErr(dryRun bool, format string, args ...any) {
	if dryRun {
		format = "[dry-run] " + format
	}
	fmt.Fprintf(os.Stderr, format, args...)
}

// dryRunString returns a shell-executable representation of the command,
// including only the env vars that plur sets (not the full inherited env).
func dryRunString(cmd *exec.Cmd) string {
	var envs []string
	if cmd.Env != nil {
		envs = cmd.Environ()
	}
	var extras []string
	for _, env := range envs {
		if strings.HasPrefix(env, EnvTestEnvNumber+"=") ||
			strings.HasPrefix(env, EnvParallelTestGroups+"=") ||
			strings.HasPrefix(env, "RAILS_ENV=") {
			extras = append(extras, env)
		}
		if plan, ok := strings.CutPrefix(env, EnvSplit+"="); ok && plan != "" {
			extras = append(extras, EnvSplit+"='"+plan+"'")
		}
	}
	cmdStr := strings.Join(cmd.Args, " ")
	if len(extras) > 0 {
		return strings.Join(extras, " ") + " " + cmdStr
	}
	return cmdStr
}

func printDryRunCommand(dryRun bool, cmd *exec.Cmd) {
	if !dryRun {
		return
	}
	toStdErr(true, "%s\n", dryRunString(cmd))
}

func printDryRunWorker(dryRun bool, workerIndex int, cmd *exec.Cmd) {
	if !dryRun {
		return
	}
	toStdErr(true, "Worker %d: %s\n", workerIndex, dryRunString(cmd))
}

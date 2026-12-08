package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/rsanheim/plur/internal/buildinfo"
	"github.com/rsanheim/plur/internal/fileset"
	"github.com/rsanheim/plur/internal/logger"
	"github.com/rsanheim/plur/internal/runner"
	"github.com/rsanheim/plur/internal/runtime"
	"github.com/rsanheim/plur/internal/testruntime"
)

func (r *SpecCmd) Run(parent *PlurCLI) error {
	cfg := parent.globalConfig
	fmt.Fprintf(os.Stderr, "plur version=%s\n", buildinfo.GetVersionInfo())
	logger.Logger.Debug("running plur", "command", "spec", "args", os.Args[1:])

	patterns := normalizeSpecPatterns(r.Patterns)

	selected, err := runtime.SelectJobFromRuntimeConfig(parent.runtimeConfig, patterns)
	if err != nil {
		return err
	}

	currentJob := selected.Job

	runtime.LogInheritedFields(currentJob.Name, selected.Inherited)

	if len(r.Tags) > 0 && currentJob.Framework.Name != "rspec" {
		return fmt.Errorf("--tag is only supported for rspec (current framework: %s)", currentJob.Framework.Name)
	}

	targetPatterns, _ := currentJob.TargetPatterns()
	logger.Logger.Debug("SpecCmd.Run", "job", currentJob.Name, "framework", currentJob.Framework.Name, "patterns", patterns, "target_patterns", targetPatterns, "reason", selected.Reason)

	excludes := slices.Concat(currentJob.ExcludePatterns, r.ExcludePatterns)
	testFiles, err := fileset.Discover(currentJob, patterns, excludes)
	if err != nil {
		return err
	}
	if len(testFiles) == 0 {
		switch {
		case len(excludes) > 0:
			return errors.New("no test files remain after applying exclude patterns")
		case len(patterns) > 0:
			return errors.New("no test files found matching provided patterns")
		case len(targetPatterns) > 0:
			return fmt.Errorf("no test files found (looking for %s)", strings.Join(targetPatterns, ", "))
		}
		return errors.New("no test files found")
	}
	logger.Logger.Debug("discovered test files", "count", len(testFiles), "exclude_patterns", excludes, "files", testFiles)

	if r.Auto {
		depManager := runner.NewDependencyManager(cfg.DryRun)
		if err := depManager.InstallDependencies(); err != nil {
			return err
		}
	}

	cfg.RspecTrace = r.RspecTrace

	extraArgs := buildTagArgs(r.Tags)
	extraArgs = append(extraArgs, parent.passthroughArgs...)

	run, err := runner.NewRunner(cfg, testFiles, currentJob, extraArgs)
	if err != nil {
		return err
	}
	results, wallTime, err := run.Run()
	if err != nil {
		return err
	}

	if cfg.DryRun {
		return nil
	}

	summary := runner.BuildTestSummary(results, wallTime)

	// Save runtime data from full runs unless a worker terminated abnormally.
	runKind := testruntime.ClassifyRunKind(patterns, r.Tags, parent.passthroughArgs)
	if summary.ExitCode != runner.WorkerErrorExitCode && summary.TotalExamples > 0 && runKind.IsAggregateEligible() {
		if err := run.Tracker().SaveToFile(); err != nil {
			fmt.Fprintf(os.Stderr, "Warning: Failed to save runtime data: %v\n", err)
		} else {
			logger.Logger.Debug("Runtime data saved", "runtime_path", run.Tracker().RuntimeFilePath())
		}
	}

	runner.PrintResults(summary, cfg.ColorOutput, currentJob)

	if summary.ExitCode != 0 {
		return runner.ExitCode{Code: summary.ExitCode}
	}

	return nil
}

func normalizeSpecPatterns(patterns []string) []string {
	normalized := make([]string, len(patterns))
	for i, pattern := range patterns {
		normalized[i] = filepath.ToSlash(filepath.Clean(pattern))
	}
	return normalized
}

func buildTagArgs(tags []string) []string {
	if len(tags) == 0 {
		return nil
	}
	args := make([]string, 0, len(tags)*2)
	for _, tag := range tags {
		args = append(args, "--tag", tag)
	}
	return args
}

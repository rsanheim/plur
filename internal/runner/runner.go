package runner

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rsanheim/plur/internal/config"
	"github.com/rsanheim/plur/internal/framework"
	"github.com/rsanheim/plur/internal/logger"
	"github.com/rsanheim/plur/internal/term"
	"github.com/rsanheim/plur/internal/testruntime"
)

const (
	EnvTestEnvNumber      = "TEST_ENV_NUMBER"
	EnvParallelTestGroups = "PARALLEL_TEST_GROUPS"
	EnvSplit              = "PLUR_SPLIT"
	DefaultWorkerCount    = 4
)

// Handles grouping files into worker assignments and building the commands to run.
// - Phase 1 (PLAN): Single-threaded - load runtime data, group files, build commands
// - Phase 2 (EXECUTE): The dry-run seam - either print commands or spawn workers
type Runner struct {
	config    *config.GlobalConfig
	files     []string
	job       framework.Job
	tracker   *testruntime.RuntimeTracker
	extraArgs []string
}

func NewRunner(cfg *config.GlobalConfig, files []string, j framework.Job, extraArgs []string) (*Runner, error) {
	var tracker *testruntime.RuntimeTracker
	if len(files) > 0 {
		var err error
		tracker, err = testruntime.NewRuntimeTracker(cfg.RuntimeDir)
		if err != nil {
			return nil, fmt.Errorf("failed to create runtime tracker: %w", err)
		}
	}
	return &Runner{
		config:    cfg,
		files:     files,
		job:       j,
		tracker:   tracker,
		extraArgs: extraArgs,
	}, nil
}

// Group files, build the commands, then either print them for dry-run or execute them
func (r *Runner) Run() ([]WorkerResult, time.Duration, error) {
	// planning...
	groups, chunks := r.groupFiles()
	commands, err := r.buildCommands(groups, chunks)
	if err != nil {
		return nil, 0, err
	}

	r.printSummary(len(commands))

	// executing...
	if r.config.DryRun {
		for i, cmd := range commands {
			printDryRunWorker(r.config.DryRun, i, cmd)
		}
		return nil, 0, nil
	}

	results, wallTime := r.executeWorkers(commands)
	if len(chunks) > 0 {
		if err := checkSplit(results); err != nil {
			return nil, 0, err
		}
	}
	for _, result := range results {
		if !result.AbnormalExit && !result.Incomplete {
			for _, test := range result.Tests {
				r.tracker.AddTestNotification(test)
				r.tracker.AddSplitSeconds(test)
			}
		}
	}

	return results, wallTime, nil
}

func (r *Runner) RunArgsPerWorker(args []string) error {
	commands, err := r.buildArgsPerWorkerCommands(context.Background(), args)
	if err != nil {
		return err
	}

	toStdErr(r.config.DryRun, "Running %s command '%s' %s\n", r.job.Name, strings.Join(args, " "), workerCountPhrase(r.config, len(commands)))

	if r.config.DryRun {
		for i, cmd := range commands {
			printDryRunWorker(r.config.DryRun, i, cmd)
		}
		return nil
	}

	results, _ := r.executeWorkers(commands)
	for workerIdx, result := range results {
		if result.Error != nil {
			fmt.Fprintf(os.Stderr, "Error: %s worker %d: %v\n", r.job.Name, workerIdx, result.Error)
		}
	}
	if code := selectExitCode(results); code != 0 {
		return ExitCode{Code: code}
	}

	return nil
}

// groupFiles assigns files to workers. With --rspec-split, the groups also hold
// chunk targets, which the returned map resolves to their file and chunk.
func (r *Runner) groupFiles() ([]testruntime.FileGroup, map[string]splitChunk) {
	if len(r.files) == 0 {
		return nil, nil
	}
	runtimeData := r.tracker.LoadedData()

	files := r.files
	var chunks map[string]splitChunk
	if r.shouldSplit() {
		files, chunks = r.splitFiles(runtimeData)
	}

	var groups []testruntime.FileGroup
	if len(runtimeData) > 0 {
		groups = testruntime.GroupSpecFilesByRuntime(files, r.config.WorkerCount, runtimeData)
		logger.Logger.Debug("Using runtime-based grouped execution", "group_count", len(groups))
	} else {
		groups = testruntime.GroupSpecFilesBySize(files, r.config.WorkerCount)
		logger.Logger.Debug("Using size-based grouping (no runtime data available)")
	}
	return groups, chunks
}

// shouldSplit reports whether long-running RSpec files may be split across
// workers. A user's -e/--example filter overrides RSpec exclusion filters, so
// every chunk would run every match; such runs are not split.
func (r *Runner) shouldSplit() bool {
	if r.job.Framework.Name != "rspec" || r.config.WorkerCount <= 1 || !r.config.RspecSplit {
		return false
	}
	for _, arg := range r.extraArgs {
		if strings.HasPrefix(arg, "-e") || strings.HasPrefix(arg, "-E") || strings.HasPrefix(arg, "--example") {
			return false
		}
	}
	return true
}

// splitChunk is one share of a split file: the hash buckets a worker runs.
type splitChunk struct {
	file    string
	buckets []int
}

// splitFiles replaces each file whose recorded runtime exceeds the per-worker
// budget with min(workers, ceil(runtime / budget), occupied buckets) chunk
// targets, and records each chunk's share of the runtime in fileRuntimes so
// the grouper balances chunks like files. A file that would get fewer than two
// chunks is not split.
//
// Chunks are built from the file's testruntime.SplitBuckets hash buckets: each
// bucket, heaviest first, goes to the lightest chunk. Bucket weights come from
// the file's recorded bucket seconds; without them every bucket weighs the same.
func (r *Runner) splitFiles(fileRuntimes map[string]float64) ([]string, map[string]splitChunk) {
	budget := perWorkerBudget(fileRuntimes, r.files, r.config.WorkerCount)
	files := make([]string, 0, len(r.files))
	chunks := make(map[string]splitChunk)

	for _, file := range r.files {
		runtime, ok := fileRuntimes[file]
		if !ok {
			runtime = 1.0 // the grouper's default, so idle workers share files with no recorded runtime
		}
		if runtime <= budget {
			files = append(files, file)
			continue
		}

		weights := r.tracker.SplitWeights(file)
		buckets := make([]int, testruntime.SplitBuckets)
		occupied := 0
		for b := range buckets {
			buckets[b] = b
			if weights[b] > 0 {
				occupied++
			}
		}
		count := min(r.config.WorkerCount, int(math.Ceil(runtime/budget)), occupied)
		if count < 2 {
			files = append(files, file)
			continue
		}
		r.tracker.TrackSplit(file)
		slices.SortStableFunc(buckets, func(a, b int) int { return cmp.Compare(weights[b], weights[a]) })

		chunkBuckets := make([][]int, count)
		chunkWeights := make([]float64, count)
		for i, b := range buckets {
			lightest := slices.Index(chunkWeights, slices.Min(chunkWeights))
			if weights[b] == 0 {
				lightest = i % count // spread empty buckets, where examples added since may land
			}
			chunkBuckets[lightest] = append(chunkBuckets[lightest], b)
			chunkWeights[lightest] += weights[b]
		}

		logger.Logger.Debug("rspec-split applied", "file", file, "chunks", count, "runtime", runtime, "budget", budget)
		for c := range count {
			target := fmt.Sprintf("%s (chunk %d of %d)", file, c, count)
			files = append(files, target)
			fileRuntimes[target] = runtime * chunkWeights[c]
			chunks[target] = splitChunk{file: file, buckets: chunkBuckets[c]}
		}
	}

	return files, chunks
}

// workerSplit replaces a worker's chunk targets with their file paths, once
// each, and returns the worker's PLUR_SPLIT plan: file -> [bucket count, [this
// worker's buckets]], e.g. {"spec/slow_spec.rb":[64,[0,2,5]]}. The plan is
// empty when the worker has no split files.
func workerSplit(targets []string, chunks map[string]splitChunk) ([]string, string) {
	files := make([]string, 0, len(targets))
	buckets := make(map[string][]int)
	for _, target := range targets {
		chunk, ok := chunks[target]
		if !ok {
			files = append(files, target)
			continue
		}
		if _, seen := buckets[chunk.file]; !seen {
			files = append(files, chunk.file)
		}
		buckets[chunk.file] = append(buckets[chunk.file], chunk.buckets...)
	}
	if len(buckets) == 0 {
		return files, ""
	}

	plan := make(map[string][2]any, len(buckets))
	for file, mine := range buckets {
		slices.Sort(mine)
		plan[file] = [2]any{testruntime.SplitBuckets, mine}
	}
	data, _ := json.Marshal(plan)
	return files, string(data)
}

// checkSplit fails a split run whose workers loaded different examples from a
// split file, or that ran an example more than once. Either means the chunks
// did not partition the file. Workers that errored outside examples report
// what they managed to load, so they are not compared.
func checkSplit(results []WorkerResult) error {
	firstWorker := make(map[string]int)
	for i, result := range results {
		if result.AbnormalExit || result.ErrorCount > 0 {
			continue
		}
		for file, ids := range result.SplitIDs {
			w, ok := firstWorker[file]
			if !ok {
				firstWorker[file] = i
				continue
			}
			if other := results[w].SplitIDs[file]; other != ids {
				return fmt.Errorf("rspec-split: workers loaded different examples from %s: worker %d loaded %d (digest %s), worker %d loaded %d (digest %s); a split file must define the same examples in every worker; rerun without --rspec-split to see test results",
					file, w, other.Count, other.Digest, i, ids.Count, ids.Digest)
			}
		}
	}

	ran := make(map[string]bool)
	for _, result := range results {
		for _, test := range result.Tests {
			if ran[test.TestID] {
				return fmt.Errorf("rspec-split: example %s ran more than once; rerun without --rspec-split to see test results", test.TestID)
			}
			ran[test.TestID] = true
		}
	}
	return nil
}

// perWorkerBudget returns the target per-worker runtime (seconds) used as the
// splitter threshold. Uses the historical sum of runtimes for the files in
// this run, divided by worker count. Files without recorded runtime fall back
// to a 1-second default to match the grouper's miss behavior.
func perWorkerBudget(fileRuntimes map[string]float64, files []string, workerCount int) float64 {
	if workerCount <= 0 {
		return 0
	}
	var total float64
	for _, f := range files {
		if rt, ok := fileRuntimes[f]; ok {
			total += rt
		} else {
			total += 1.0
		}
	}
	return total / float64(workerCount)
}

// buildCommands sets PLUR_SPLIT on every worker, empty when the worker has no
// split files, so a nested plur or rspec never inherits an outer plan.
func (r *Runner) buildCommands(groups []testruntime.FileGroup, chunks map[string]splitChunk) ([]*exec.Cmd, error) {
	commands := make([]*exec.Cmd, len(groups))

	for i, group := range groups {
		files, split := workerSplit(group.Files, chunks)
		args, err := r.job.BuildRunArgs(files, r.config, r.extraArgs)
		if err != nil {
			return nil, err
		}

		cmd := exec.Command(args[0], args[1:]...)
		cmd.Env = append(r.buildEnv(i, len(groups)), EnvSplit+"="+split)
		commands[i] = cmd
	}

	return commands, nil
}

func (r *Runner) buildArgsPerWorkerCommands(ctx context.Context, args []string) ([]*exec.Cmd, error) {
	if len(args) == 0 {
		return nil, fmt.Errorf("%s command requires at least one argument", r.job.Name)
	}
	if len(r.job.Cmd) == 0 {
		return nil, fmt.Errorf("job %q must define a command", r.job.Name)
	}

	commands := make([]*exec.Cmd, r.config.WorkerCount)
	for i := range r.config.WorkerCount {
		cmdArgs := make([]string, 0, len(r.job.Cmd)+len(args))
		cmdArgs = append(cmdArgs, r.job.Cmd...)
		cmdArgs = append(cmdArgs, args...)

		cmd := exec.CommandContext(ctx, cmdArgs[0], cmdArgs[1:]...)
		cmd.Env = r.buildEnv(i, r.config.WorkerCount)
		commands[i] = cmd
	}

	return commands, nil
}

func (r *Runner) buildEnv(workerIndex, totalGroups int) []string {
	env := os.Environ()
	env = append(env, fmt.Sprintf("%s=%d", EnvParallelTestGroups, totalGroups))

	if !r.config.IsSerial() {
		testEnvNumber := GetTestEnvNumber(workerIndex, r.config)
		env = append(env, EnvTestEnvNumber+"="+testEnvNumber)
	}

	env = append(env, r.job.Env...)

	return env
}

func (r *Runner) printSummary(workerCount int) {
	label := r.testLabel()
	toStdErr(r.config.DryRun, "Running %d %s [%s] %s\n",
		len(r.files), label, r.frameworkLabel(), workerCountPhrase(r.config, workerCount))
}

func (r *Runner) testLabel() string {
	if r.job.Framework.Name == "rspec" {
		return pluralize(len(r.files), "spec", "specs")
	}
	return pluralize(len(r.files), "test", "tests")
}

func (r *Runner) frameworkLabel() string {
	if r.shouldSplit() {
		return r.job.Framework.Name + ", split"
	}
	return r.job.Framework.Name
}

func (r *Runner) executeWorkers(commands []*exec.Cmd) ([]WorkerResult, time.Duration) {
	start := time.Now()

	results := make([]WorkerResult, len(commands))
	outputChan := make(chan OutputMessage, len(commands)*10)

	progress := r.config.Formatter == term.FormatterProgress

	var outputWg sync.WaitGroup
	outputWg.Go(func() {
		outputAggregator(outputChan, progress, r.config.ColorOutput, r.config.RspecTrace)
	})

	var wg sync.WaitGroup
	for i, cmd := range commands {
		workerIdx := i
		workerCmd := cmd
		wg.Go(func() {
			results[workerIdx] = r.runCommand(workerIdx, workerCmd, outputChan)
		})
	}

	wg.Wait()

	close(outputChan)
	outputWg.Wait()

	if progress {
		fmt.Println() // ends the marker line
	}

	return results, time.Since(start)
}

func (r *Runner) runCommand(workerIdx int, cmd *exec.Cmd, outputChan chan<- OutputMessage) WorkerResult {
	logger.Logger.Info("running", "cmd", dryRunString(cmd), "worker", workerIdx)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return errorResult(fmt.Errorf("failed to create stdout pipe: %w", err))
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return errorResult(fmt.Errorf("failed to create stderr pipe: %w", err))
	}
	started := time.Now()
	if err := cmd.Start(); err != nil {
		return errorResult(err)
	}

	parser := r.job.Framework.Parser()
	collector := NewTestCollector()
	streamTestOutput(stdout, stderr, parser, collector, outputChan, workerIdx)
	err = cmd.Wait()
	result := collector.BuildResult()

	var testSeconds float64
	for _, test := range result.Tests {
		testSeconds += test.Duration.Seconds()
	}
	logger.Logger.Debug("finished", "worker", workerIdx, "success", err == nil,
		"wall", time.Since(started).Seconds(), "load", result.FileLoadTime.Seconds(), "tests", testSeconds)

	exitCode, isExit := processExitCode(err)
	result.ExitCode = exitCode
	result.Error = err
	missingSummary := r.job.Framework.Name == "rspec" && !collector.suiteFinished
	result.AbnormalExit = missingSummary || exitCode < 0 || (err != nil && !isExit)

	if result.AbnormalExit {
		result.ExitCode = WorkerErrorExitCode
		if err != nil {
			result.Error = fmt.Errorf("worker %d terminated abnormally: %w", workerIdx, err)
		} else {
			result.Error = fmt.Errorf("worker %d exited without an RSpec completion report", workerIdx)
		}
	}
	return result
}

// processExitCode preserves process exit codes, including -1 for signal termination.
// Non-exit errors use status 1; nil uses 0. The boolean identifies *exec.ExitError.
func processExitCode(err error) (int, bool) {
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		return exitErr.ExitCode(), true
	}
	if err != nil {
		return 1, false
	}
	return 0, false
}

func (r *Runner) Tracker() *testruntime.RuntimeTracker {
	return r.tracker
}

// GetTestEnvNumber returns the TEST_ENV_NUMBER for a given worker index
func GetTestEnvNumber(workerIndex int, config *config.GlobalConfig) string {
	if config.FirstIs1 {
		return strconv.Itoa(workerIndex + 1)
	}

	// if first-is-1 is false, the first worker gets "", others get 2,3,4...
	if workerIndex == 0 {
		return ""
	}
	return strconv.Itoa(workerIndex + 1)
}

// outputAggregator handles all output from workers to avoid lock contention.
// Summary mode prints failure identities instead of progress markers.
func outputAggregator(outputChan <-chan OutputMessage, progress bool, colorOutput bool, traceOutput bool) {
	for msg := range outputChan {
		switch msg.Type {
		case "dot", "failure", "pending", "error_progress":
			if !progress {
				if msg.Content != "" {
					fmt.Fprintln(os.Stdout, msg.Content)
				}
				continue
			}
		}
		switch msg.Type {
		case "dot":
			if colorOutput {
				os.Stdout.Write(greenDot)
			} else {
				os.Stdout.Write(plainDot)
			}
		case "failure":
			if colorOutput {
				os.Stdout.Write(redF)
			} else {
				os.Stdout.Write(plainF)
			}
		case "pending":
			if colorOutput {
				os.Stdout.Write(yellowStar)
			} else {
				os.Stdout.Write(plainStar)
			}
		case "error_progress":
			if colorOutput {
				os.Stdout.Write(redE)
			} else {
				os.Stdout.Write(plainE)
			}
		case "stderr":
			fmt.Fprintln(os.Stderr, msg.Content)
		case "error":
			// For JSON parse errors or other output
			fmt.Fprintln(os.Stderr, msg.Content)
		case "stdout":
			// Raw stdout from tests (puts/pp output)
			if traceOutput && msg.CurrentFile != "" {
				fmt.Fprintf(os.Stdout, "\n[%s]: %s", msg.CurrentFile, msg.Content)
				if !progress {
					fmt.Fprintln(os.Stdout)
				}
			} else {
				fmt.Fprintln(os.Stdout, msg.Content)
			}
		}
	}
}

func errorResult(err error) WorkerResult {
	return WorkerResult{
		ExitCode:     WorkerErrorExitCode,
		AbnormalExit: true,
		Error:        err,
	}
}

// ExitCode is returned by commands to exit with a specific status without
// logging an error.
type ExitCode struct {
	Code int
}

func (e ExitCode) Error() string {
	return fmt.Sprintf("exit code %d", e.Code)
}

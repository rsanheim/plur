package runner

import (
	"io"
	"maps"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/rsanheim/plur/internal/config"
	"github.com/rsanheim/plur/internal/framework"
	"github.com/rsanheim/plur/internal/testruntime"
	"github.com/rsanheim/plur/internal/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPerWorkerBudget(t *testing.T) {
	files := []string{"spec/a.rb", "spec/b.rb", "spec/c.rb"}
	runtimes := map[string]float64{
		"spec/a.rb": 6.0,
		"spec/b.rb": 2.0,
		// c missing → 1.0 default
	}
	assert.InDelta(t, 3.0, perWorkerBudget(runtimes, files, 3), 0.001)
}

func TestPerWorkerBudget_ZeroWorkers(t *testing.T) {
	assert.Zero(t, perWorkerBudget(nil, []string{"a"}, 0))
}

func TestSplitFiles_SplitsFilesOverBudgetIntoChunks(t *testing.T) {
	files := []string{"spec/slow_spec.rb", "spec/medium_spec.rb", "spec/fast_spec.rb", "spec/new_spec.rb"}
	runner := newSplitRunner(t, 4, files, nil)

	// Budget = (14 + 5 + 0.5 + 1 default) / 4 = 5.125 s.
	runtimes := map[string]float64{"spec/slow_spec.rb": 14.0, "spec/medium_spec.rb": 5.0, "spec/fast_spec.rb": 0.5}
	targets, chunks := runner.splitFiles(runtimes)

	assert.Equal(t, []string{
		"spec/slow_spec.rb (chunk 0 of 3)",
		"spec/slow_spec.rb (chunk 1 of 3)",
		"spec/slow_spec.rb (chunk 2 of 3)",
		"spec/medium_spec.rb",
		"spec/fast_spec.rb",
		"spec/new_spec.rb",
	}, targets)
	assertBucketsPartitioned(t, chunks)
	for target := range chunks {
		assert.Equal(t, "spec/slow_spec.rb", chunks[target].file)
		assert.InDelta(t, 14.0/3, runtimes[target], 14.0/testruntime.SplitBuckets)
	}
}

func TestSplitFiles_SplitsLoneFileAcrossEveryWorker(t *testing.T) {
	runner := newSplitRunner(t, 3, []string{"spec/slow_spec.rb"}, nil)

	_, chunks := runner.splitFiles(map[string]float64{"spec/slow_spec.rb": 10.0})
	assert.Len(t, chunks, 3)
	assertBucketsPartitioned(t, chunks)
}

func TestSplitFiles_BalancesChunksByRecordedBucketSeconds(t *testing.T) {
	seconds := make([]float64, testruntime.SplitBuckets)
	seconds[10] = 6.0
	for b := range 6 {
		seconds[b] = 1.0
	}
	runner := newSplitRunner(t, 2, []string{"spec/slow_spec.rb"}, map[string]testruntime.FileEntry{
		"spec/slow_spec.rb": {RuntimeSeconds: 12.0, SplitSeconds: seconds},
	})

	runtimes := map[string]float64{"spec/slow_spec.rb": 12.0}
	_, chunks := runner.splitFiles(runtimes)

	require.Len(t, chunks, 2)
	assertBucketsPartitioned(t, chunks)
	for target, chunk := range chunks {
		assert.InDelta(t, 6.0, runtimes[target], 0.001)
		if slices.Contains(chunk.buckets, 10) {
			for light := range 6 {
				assert.NotContains(t, chunk.buckets, light)
			}
		}
	}
}

func TestSplitFiles_DoesNotSplitFileWithOneOccupiedBucket(t *testing.T) {
	seconds := make([]float64, testruntime.SplitBuckets)
	seconds[3] = 12.0
	runner := newSplitRunner(t, 2, []string{"spec/slow_spec.rb"}, map[string]testruntime.FileEntry{
		"spec/slow_spec.rb": {RuntimeSeconds: 12.0, SplitSeconds: seconds},
	})

	targets, chunks := runner.splitFiles(map[string]float64{"spec/slow_spec.rb": 12.0})
	assert.Equal(t, []string{"spec/slow_spec.rb"}, targets)
	assert.Empty(t, chunks)
}

func TestWorkerSplit(t *testing.T) {
	chunks := map[string]splitChunk{
		"slow (0)": {file: "spec/slow_spec.rb", buckets: []int{5, 0}},
		"slow (2)": {file: "spec/slow_spec.rb", buckets: []int{63, 2}},
		"big (1)":  {file: "spec/big_spec.rb", buckets: []int{1}},
	}

	files, plan := workerSplit([]string{"slow (2)", "spec/a_spec.rb", "big (1)", "slow (0)"}, chunks)
	assert.Equal(t, []string{"spec/slow_spec.rb", "spec/a_spec.rb", "spec/big_spec.rb"}, files)
	assert.JSONEq(t, `{"spec/slow_spec.rb": [64, [0, 2, 5, 63]], "spec/big_spec.rb": [64, [1]]}`, plan)

	files, plan = workerSplit([]string{"spec/a_spec.rb"}, chunks)
	assert.Equal(t, []string{"spec/a_spec.rb"}, files)
	assert.Empty(t, plan)
}

// newSplitRunner returns an --rspec-split runner whose runtime cache holds entries.
func newSplitRunner(t *testing.T, workers int, files []string, entries map[string]testruntime.FileEntry) *Runner {
	t.Helper()
	cfg := &config.GlobalConfig{WorkerCount: workers, RuntimeDir: t.TempDir(), RspecSplit: true}
	rspecJob := resolveJob(t, framework.Job{Name: "rspec", FrameworkName: "rspec"})
	runner, err := NewRunner(cfg, files, rspecJob, nil)
	require.NoError(t, err)
	if entries == nil {
		return runner
	}

	cache := testruntime.NewCache()
	maps.Copy(cache.Files, entries)
	require.NoError(t, testruntime.SaveCache(cache, runner.tracker.RuntimeFilePath(), "test", "", time.Now()))
	runner, err = NewRunner(cfg, files, rspecJob, nil)
	require.NoError(t, err)
	return runner
}

// assertBucketsPartitioned checks that the chunks hold every bucket exactly once.
func assertBucketsPartitioned(t *testing.T, chunks map[string]splitChunk) {
	t.Helper()
	var all []int
	for _, chunk := range chunks {
		all = append(all, chunk.buckets...)
	}
	slices.Sort(all)
	want := make([]int, testruntime.SplitBuckets)
	for b := range want {
		want[b] = b
	}
	assert.Equal(t, want, all)
}

func TestCheckSplit(t *testing.T) {
	ids := map[string]types.SplitIDs{"spec/slow_spec.rb": {Count: 6, Digest: "abc"}}
	other := map[string]types.SplitIDs{"spec/slow_spec.rb": {Count: 7, Digest: "def"}}
	test := func(id string) []types.TestCaseNotification {
		return []types.TestCaseNotification{{TestID: id}}
	}

	require.NoError(t, checkSplit([]WorkerResult{
		{SplitIDs: ids, Tests: test("./spec/slow_spec.rb[1:1]")},
		{SplitIDs: ids, Tests: test("./spec/slow_spec.rb[1:2]")},
		{SplitIDs: other, ErrorCount: 1},
	}))

	err := checkSplit([]WorkerResult{{SplitIDs: ids}, {SplitIDs: other}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "workers loaded different examples from spec/slow_spec.rb: worker 0 loaded 6 (digest abc), worker 1 loaded 7 (digest def)")

	err = checkSplit([]WorkerResult{
		{SplitIDs: ids, Tests: test("./spec/slow_spec.rb[1:1]")},
		{SplitIDs: ids, Tests: test("./spec/slow_spec.rb[1:1]")},
	})
	require.EqualError(t, err, "rspec-split: example ./spec/slow_spec.rb[1:1] ran more than once; rerun without --rspec-split to see test results")
}

func TestShouldSplit(t *testing.T) {
	tempDir := t.TempDir()
	rspecJob := resolveJob(t, framework.Job{Name: "rspec", FrameworkName: "rspec"})
	minitestJob := resolveJob(t, framework.Job{Name: "minitest", FrameworkName: "minitest"})
	splitCfg := &config.GlobalConfig{WorkerCount: 4, RspecSplit: true, RuntimeDir: tempDir}

	cases := []struct {
		name      string
		cfg       *config.GlobalConfig
		j         framework.Job
		extraArgs []string
		want      bool
	}{
		{"flag off", &config.GlobalConfig{WorkerCount: 4, RuntimeDir: tempDir}, rspecJob, nil, false},
		{"single worker", &config.GlobalConfig{WorkerCount: 1, RspecSplit: true, RuntimeDir: tempDir}, rspecJob, nil, false},
		{"non-rspec job", splitCfg, minitestJob, nil, false},
		{"example filter", splitCfg, rspecJob, []string{"-e", "adds"}, false},
		{"long example filter", splitCfg, rspecJob, []string{"--example=adds"}, false},
		{"example regex filter", splitCfg, rspecJob, []string{"-E", "add.*"}, false},
		{"attached example filter", splitCfg, rspecJob, []string{"-eadds"}, false},
		{"attached example regex filter", splitCfg, rspecJob, []string{"-Eadd.*"}, false},
		{"tag filter", splitCfg, rspecJob, []string{"--tag", "slow"}, true},
		{"all conditions met", splitCfg, rspecJob, nil, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			runner, err := NewRunner(tc.cfg, nil, tc.j, tc.extraArgs)
			require.NoError(t, err)
			assert.Equal(t, tc.want, runner.shouldSplit())
		})
	}
}

func TestPrintSummary_IncludesSplitInFrameworkLabel(t *testing.T) {
	tempDir := t.TempDir()
	cfg := &config.GlobalConfig{WorkerCount: 8, RuntimeDir: tempDir, RspecSplit: true}
	rspecJob := resolveJob(t, framework.Job{Name: "rspec", FrameworkName: "rspec"})
	runner, err := NewRunner(cfg, []string{"spec/project_spec.rb", "spec/rubocop/target_finder_spec.rb"}, rspecJob, nil)
	require.NoError(t, err)

	output := captureStderr(t, func() {
		runner.printSummary(8)
	})

	assert.Equal(t, "Running 2 specs [rspec, split] in parallel using 8 workers\n", output)
}

func TestPrintSummary_LeavesFrameworkLabelAloneWithoutSplit(t *testing.T) {
	tempDir := t.TempDir()
	cfg := &config.GlobalConfig{WorkerCount: 8, RuntimeDir: tempDir}
	rspecJob := resolveJob(t, framework.Job{Name: "rspec", FrameworkName: "rspec"})
	runner, err := NewRunner(cfg, []string{"spec/project_spec.rb", "spec/rubocop/target_finder_spec.rb"}, rspecJob, nil)
	require.NoError(t, err)

	output := captureStderr(t, func() {
		runner.printSummary(8)
	})

	assert.Equal(t, "Running 2 specs [rspec] in parallel using 8 workers\n", output)
}

func captureStderr(t *testing.T, fn func()) string {
	t.Helper()

	original := os.Stderr
	reader, writer, err := os.Pipe()
	require.NoError(t, err)
	defer reader.Close()

	os.Stderr = writer
	defer func() {
		os.Stderr = original
	}()

	fn()

	require.NoError(t, writer.Close())
	output, err := io.ReadAll(reader)
	require.NoError(t, err)
	return string(output)
}

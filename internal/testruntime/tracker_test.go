package testruntime

import (
	"maps"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/rsanheim/plur/internal/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRuntimeTracker(t *testing.T) {
	t.Run("AddRuntime accumulates runtimes for same file", func(t *testing.T) {
		tempDir := t.TempDir()
		rt, err := NewRuntimeTracker(tempDir)
		require.NoError(t, err)

		rt.AddRuntime("spec/foo_spec.rb", 1.5)
		rt.AddRuntime("spec/bar_spec.rb", 2.0)
		rt.AddRuntime("spec/foo_spec.rb", 0.5)

		pending := rt.fileRuntimes
		assert.Equal(t, 2.0, pending["spec/foo_spec.rb"])
		assert.Equal(t, 2.0, pending["spec/bar_spec.rb"])
	})

	t.Run("AddTestNotification extracts runtime from test notification", func(t *testing.T) {
		tempDir := t.TempDir()
		rt, err := NewRuntimeTracker(tempDir)
		require.NoError(t, err)

		notification := types.TestCaseNotification{
			FilePath: "spec/test_spec.rb",
			Duration: 123 * time.Millisecond,
		}

		rt.AddTestNotification(notification)

		assert.InDelta(t, 0.123, rt.fileRuntimes["spec/test_spec.rb"], 0.001)
	})

	t.Run("SaveToFile creates runtime file under returned path", func(t *testing.T) {
		tempDir := t.TempDir()
		specPath := writeFixtureSpec(t, tempDir, "foo_spec.rb")

		rt, err := NewRuntimeTracker(tempDir)
		require.NoError(t, err)
		rt.AddRuntime(specPath, 1.5)

		require.NoError(t, rt.SaveToFile())

		runtimeFile := rt.RuntimeFilePath()
		_, err = os.Stat(runtimeFile)
		require.NoError(t, err)

		reloaded := LoadCache(runtimeFile)
		assert.Equal(t, SchemaVersion, reloaded.Meta.SchemaVersion)
		assert.NotEmpty(t, reloaded.Meta.PlurVersion)
		assert.NotEmpty(t, reloaded.Run.Cwd)
		assert.NotEmpty(t, reloaded.Run.LastRunAt)
		_, err = time.Parse(time.RFC3339, reloaded.Run.LastRunAt)
		require.NoError(t, err)
		entry, ok := reloaded.Files[specPath]
		require.True(t, ok)
		assert.Equal(t, 1.5, entry.RuntimeSeconds)
	})

	t.Run("LoadedData reflects loaded cache", func(t *testing.T) {
		tempDir := t.TempDir()
		specPath := writeFixtureSpec(t, tempDir, "foo_spec.rb")

		rt1, err := NewRuntimeTracker(tempDir)
		require.NoError(t, err)
		rt1.AddRuntime(specPath, 7.0)
		require.NoError(t, rt1.SaveToFile())

		rt2, err := NewRuntimeTracker(tempDir)
		require.NoError(t, err)
		assert.Equal(t, 7.0, rt2.LoadedData()[specPath])
	})

	t.Run("SaveToFile skips files that no longer exist", func(t *testing.T) {
		tempDir := t.TempDir()
		rt, err := NewRuntimeTracker(tempDir)
		require.NoError(t, err)
		rt.AddRuntime(filepath.Join(tempDir, "deleted_spec.rb"), 1.0)
		require.NoError(t, rt.SaveToFile())

		assert.Empty(t, LoadCache(rt.RuntimeFilePath()).Files)
	})
}

func TestOwningFile(t *testing.T) {
	cases := []struct {
		name     string
		input    types.TestCaseNotification
		wantFile string
	}{
		{
			name: "plain example uses rerun argument",
			input: types.TestCaseNotification{
				FilePath:              "spec/foo_spec.rb",
				LineNumber:            42,
				LocationRerunArgument: "./spec/foo_spec.rb:42",
			},
			wantFile: "spec/foo_spec.rb",
		},
		{
			name: "shared example attributes to owning spec",
			input: types.TestCaseNotification{
				FilePath:              "spec/support/shared_examples/user_role.rb",
				LineNumber:            8,
				LocationRerunArgument: "./spec/models/user_spec.rb:42",
			},
			wantFile: "spec/models/user_spec.rb",
		},
		{
			name: "empty rerun argument falls back to file_path",
			input: types.TestCaseNotification{
				FilePath:              "spec/foo_spec.rb",
				LineNumber:            12,
				LocationRerunArgument: "",
			},
			wantFile: "spec/foo_spec.rb",
		},
		{
			name: "malformed rerun argument falls back",
			input: types.TestCaseNotification{
				FilePath:              "spec/foo_spec.rb",
				LineNumber:            12,
				LocationRerunArgument: "no-colon-here",
			},
			wantFile: "spec/foo_spec.rb",
		},
		{
			name: "non-numeric line in rerun argument falls back",
			input: types.TestCaseNotification{
				FilePath:              "spec/foo_spec.rb",
				LineNumber:            12,
				LocationRerunArgument: "./spec/foo_spec.rb:not-a-number",
			},
			wantFile: "spec/foo_spec.rb",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.wantFile, owningFile(tc.input))
		})
	}
}

func TestAddTestNotification_AttributesSharedExampleToOwner(t *testing.T) {
	tempDir := t.TempDir()
	rt, err := NewRuntimeTracker(tempDir)
	require.NoError(t, err)

	rt.AddTestNotification(types.TestCaseNotification{
		TestID:                "./spec/models/user_spec.rb[1:5:1]",
		FilePath:              "spec/support/shared_examples/user_role.rb",
		LineNumber:            8,
		LocationRerunArgument: "./spec/models/user_spec.rb:42",
		Duration:              500 * time.Millisecond,
	})

	pending := rt.fileRuntimes
	assert.Equal(t, 0.5, pending["spec/models/user_spec.rb"])
	_, supportFilePresent := pending["spec/support/shared_examples/user_role.rb"]
	assert.False(t, supportFilePresent, "shared support file must not accumulate phantom runtime")
}

// Ruby's plur formatter keeps an example when Zlib.crc32(scoped_id) % 64 is
// in its worker's buckets; these values come from Ruby.
func TestSplitBucketMatchesRubyZlibCrc32(t *testing.T) {
	assert.Equal(t, 54, SplitBucket("1:1"))
	assert.Equal(t, 12, SplitBucket("1:2"))
	assert.Equal(t, 0, SplitBucket("1:10"))
	assert.Equal(t, 52, SplitBucket("2:3:1"))
}

func TestSplitWeights(t *testing.T) {
	seconds := make([]float64, SplitBuckets)
	seconds[3] = 3.0
	seconds[7] = 1.0
	rt := trackerWithCache(t, map[string]FileEntry{
		"spec/split_spec.rb": {RuntimeSeconds: 4.0, SplitSeconds: seconds},
		"spec/other_spec.rb": {RuntimeSeconds: 4.0},
	})

	weights := rt.SplitWeights("spec/split_spec.rb")
	assert.Len(t, weights, SplitBuckets)
	assert.Equal(t, 0.75, weights[3])
	assert.Equal(t, 0.25, weights[7])
	assert.Zero(t, weights[0])

	for _, w := range rt.SplitWeights("spec/other_spec.rb") {
		assert.Equal(t, 1.0/SplitBuckets, w)
	}
}

func TestSaveToFile_SplitSeconds(t *testing.T) {
	tempDir := t.TempDir()
	split := writeFixtureSpec(t, tempDir, "split_spec.rb")
	resplit := writeFixtureSpec(t, tempDir, "resplit_spec.rb")
	plain := writeFixtureSpec(t, tempDir, "plain_spec.rb")
	recorded := make([]float64, SplitBuckets)
	recorded[0] = 9.0
	rt := trackerWithCache(t, map[string]FileEntry{resplit: {RuntimeSeconds: 9.0, SplitSeconds: recorded}})

	rt.TrackSplit(split)
	for _, file := range []string{split, resplit, plain} {
		rt.AddRuntime(file, 1.0)
		rt.AddSplitSeconds(types.TestCaseNotification{
			FilePath:              file,
			LocationRerunArgument: file + ":3",
			ScopedID:              "1:1",
			Duration:              500 * time.Millisecond,
		})
	}
	require.NoError(t, rt.SaveToFile())

	files := LoadCache(rt.RuntimeFilePath()).Files
	want := make([]float64, SplitBuckets)
	want[SplitBucket("1:1")] = 0.5
	assert.Equal(t, want, files[split].SplitSeconds, "saved for a file split this run")
	assert.Equal(t, want, files[resplit].SplitSeconds, "refreshed for a file that already has them")
	assert.Nil(t, files[plain].SplitSeconds, "omitted for a file never split")
}

func TestAddSplitSeconds_AttributesSharedExampleToOwner(t *testing.T) {
	rt, err := NewRuntimeTracker(t.TempDir())
	require.NoError(t, err)

	rt.AddSplitSeconds(types.TestCaseNotification{
		FilePath:              "spec/support/shared_examples/user_role.rb",
		LocationRerunArgument: "./spec/models/user_spec.rb:42",
		ScopedID:              "1:5:1",
		Duration:              500 * time.Millisecond,
	})

	assert.Equal(t, 0.5, rt.splitSeconds["spec/models/user_spec.rb"][SplitBucket("1:5:1")])
	assert.NotContains(t, rt.splitSeconds, "spec/support/shared_examples/user_role.rb")
}

// trackerWithCache returns a tracker whose loaded runtime cache holds entries.
func trackerWithCache(t *testing.T, entries map[string]FileEntry) *RuntimeTracker {
	t.Helper()
	dir := t.TempDir()
	rt, err := NewRuntimeTracker(dir)
	require.NoError(t, err)
	cache := NewCache()
	maps.Copy(cache.Files, entries)
	require.NoError(t, SaveCache(cache, rt.RuntimeFilePath(), "test", "", time.Now()))

	rt, err = NewRuntimeTracker(dir)
	require.NoError(t, err)
	return rt
}

func writeFixtureSpec(t *testing.T, dir, name string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	require.NoError(t, os.WriteFile(path, []byte("# fixture\n"), 0644))
	return path
}

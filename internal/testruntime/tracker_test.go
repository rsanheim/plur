package testruntime

import (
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

func writeFixtureSpec(t *testing.T, dir, name string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	require.NoError(t, os.WriteFile(path, []byte("# fixture\n"), 0644))
	return path
}

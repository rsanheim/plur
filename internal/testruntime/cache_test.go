package testruntime

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCache_LoadEmptyOrMissing(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "missing.json")

	cache := LoadCache(path)
	require.NotNil(t, cache)
	assert.Equal(t, SchemaVersion, cache.Meta.SchemaVersion)
	assert.Empty(t, cache.Files)
}

func TestCache_IgnoresV1Cache(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cache.json")

	v1 := map[string]float64{
		"spec/foo_spec.rb": 1.234,
		"spec/bar_spec.rb": 2.5,
	}
	data, err := json.Marshal(v1)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, data, 0644))

	cache := LoadCache(path)
	assert.Equal(t, SchemaVersion, cache.Meta.SchemaVersion)
	assert.Empty(t, cache.Files, "v1 caches must be ignored, not migrated")
}

func TestCache_IgnoresCorruptCache(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cache.json")
	require.NoError(t, os.WriteFile(path, []byte("not json {{{"), 0644))

	cache := LoadCache(path)
	assert.Equal(t, SchemaVersion, cache.Meta.SchemaVersion)
	assert.Empty(t, cache.Files)
}

func TestCache_IgnoresNullCache(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cache.json")
	require.NoError(t, os.WriteFile(path, []byte("null"), 0644))

	cache := LoadCache(path)
	require.NotNil(t, cache)
	assert.Equal(t, SchemaVersion, cache.Meta.SchemaVersion)
	assert.Empty(t, cache.Files)
}

func TestCache_IgnoresUnknownSchemaVersion(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cache.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"meta": {"schema_version": 99}, "files": {"spec/x.rb": {"runtime_seconds": 1.0}}}`), 0644))

	cache := LoadCache(path)
	assert.Equal(t, SchemaVersion, cache.Meta.SchemaVersion)
	assert.Empty(t, cache.Files)
}

func TestCache_SaveAndReload(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cache.json")

	splitSeconds := make([]float64, SplitBuckets)
	splitSeconds[5] = 1.25
	cache := NewCache()
	cache.Files["spec/foo_spec.rb"] = FileEntry{RuntimeSeconds: 2.5}
	cache.Files["spec/split_spec.rb"] = FileEntry{RuntimeSeconds: 1.25, SplitSeconds: splitSeconds}

	savedAt := time.Date(2026, 5, 22, 15, 4, 5, 0, time.UTC)
	require.NoError(t, SaveCache(cache, path, "plur-test", "/Users/example/project", savedAt))

	reloaded := LoadCache(path)
	assert.Equal(t, SchemaVersion, reloaded.Meta.SchemaVersion)
	assert.Equal(t, "plur-test", reloaded.Meta.PlurVersion)
	assert.Equal(t, "/Users/example/project", reloaded.Run.Cwd)
	assert.Equal(t, "2026-05-22T15:04:05Z", reloaded.Run.LastRunAt)

	assert.Equal(t, map[string]FileEntry{
		"spec/foo_spec.rb":   {RuntimeSeconds: 2.5},
		"spec/split_spec.rb": {RuntimeSeconds: 1.25, SplitSeconds: splitSeconds},
	}, reloaded.Files)
}

// Caches written with per-example records and source stamps keep their file
// runtimes and drop the rest on the next save.
func TestCache_LoadsRuntimesFromCachesWithExampleRecords(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cache.json")

	oldShape := `{
	  "meta": {"schema_version": 5, "plur_version": "v0"},
	  "run": {"cwd": "/tmp/project", "last_run_at": "2026-05-22T01:02:03Z"},
	  "files": {
	    "spec/foo_spec.rb": {
	      "source_cwd": "/tmp/project",
	      "mtime_unix_nano": 1,
	      "size_bytes": 2,
	      "runtime_seconds": 1.0,
	      "examples": {
	        "id": ["./spec/foo_spec.rb[1:1]"],
	        "line_number": [12],
	        "location_rerun_argument": ["./spec/foo_spec.rb:12"],
	        "runtime_seconds": [0.5],
	        "scoped_id": ["1:1"],
	        "status": ["passed"]
	      }
	    }
	  }
	}`
	require.NoError(t, os.WriteFile(path, []byte(oldShape), 0644))

	cache := LoadCache(path)
	assert.Equal(t, map[string]FileEntry{"spec/foo_spec.rb": {RuntimeSeconds: 1.0}}, cache.Files)

	require.NoError(t, SaveCache(cache, path, "plur-test", "/tmp/project", time.Now()))
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(data), `"files":{"spec/foo_spec.rb":{"runtime_seconds":1}}`)
}

func TestCache_SaveWritesCompactJSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cache.json")

	cache := NewCache()
	cache.Files["spec/foo_spec.rb"] = FileEntry{RuntimeSeconds: 1.0}

	require.NoError(t, SaveCache(cache, path, "plur-test", "/tmp/project", time.Date(2026, 5, 22, 1, 2, 3, 0, time.UTC)))

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.NotContains(t, string(data), "\n  \"", "runtime cache should avoid pretty-print indentation")
	assert.Contains(t, string(data), `"meta":{"schema_version":5,"plur_version":"plur-test"}`)
	assert.Contains(t, string(data), `"run":{"cwd":"/tmp/project","last_run_at":"2026-05-22T01:02:03Z"}`)
}

func TestCache_SaveDoesNotEscapeHTML(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cache.json")

	cache := NewCache()
	cache.Files["spec/html_<tag>&other=>_spec.rb"] = FileEntry{RuntimeSeconds: 1.0}

	require.NoError(t, SaveCache(cache, path, "plur-test", "/tmp/project", time.Date(2026, 5, 22, 1, 2, 3, 0, time.UTC)))

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(data), `<tag>&other=>`)
	assert.NotContains(t, string(data), `\u003c`)
	assert.NotContains(t, string(data), `\u0026`)
	assert.NotContains(t, string(data), `\u003e`)
}

func TestCache_SaveIsAtomic(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cache.json")

	cache := NewCache()
	cache.Files["spec/foo_spec.rb"] = FileEntry{RuntimeSeconds: 1.0}
	require.NoError(t, SaveCache(cache, path, "v1", "/tmp/project", time.Now()))

	// No leftover temp files in the directory.
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	for _, e := range entries {
		assert.NotContains(t, e.Name(), ".tmp", "atomic write must clean up temp files")
	}
}

func TestCache_LoadDuplicateNames(t *testing.T) {
	path := filepath.Join(t.TempDir(), "runtime.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"meta":{"plur_version":"duplicate-names","schema_version":0,"schema_version":5},"files":{}}`), 0644))

	cache := LoadCache(path)
	assert.Equal(t, SchemaVersion, cache.Meta.SchemaVersion)
	assert.Equal(t, "duplicate-names", cache.Meta.PlurVersion)
}

func TestCache_InvalidUTF8(t *testing.T) {
	path := filepath.Join(t.TempDir(), "runtime.json")
	require.NoError(t, os.WriteFile(path, []byte("{\"meta\":{\"schema_version\":5,\"plur_version\":\"v\xff\"},\"files\":{}}"), 0644))
	assert.Equal(t, "v\ufffd", LoadCache(path).Meta.PlurVersion)

	require.NoError(t, SaveCache(NewCache(), path, "v\xff", "/project", time.Now()))
	assert.Equal(t, "v\ufffd", LoadCache(path).Meta.PlurVersion)
}

func TestCache_SaveEncodingErrorPreservesExistingCache(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "runtime.json")
	require.NoError(t, SaveCache(NewCache(), path, "original", "/project", time.Now()))
	cache := NewCache()
	cache.Files["spec/invalid_spec.rb"] = FileEntry{RuntimeSeconds: math.Inf(1)}

	require.Error(t, SaveCache(cache, path, "replacement", "/project", time.Now()))
	assert.Equal(t, "original", LoadCache(path).Meta.PlurVersion)
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	assert.Equal(t, "runtime.json", entries[0].Name())
}

func TestCache_FileRuntimesSkipsZero(t *testing.T) {
	cache := NewCache()
	cache.Files["spec/has_runtime.rb"] = FileEntry{RuntimeSeconds: 3.14}
	cache.Files["spec/no_runtime.rb"] = FileEntry{}

	rt := cache.FileRuntimes()
	assert.Equal(t, 3.14, rt["spec/has_runtime.rb"])
	_, present := rt["spec/no_runtime.rb"]
	assert.False(t, present, "files with no recorded runtime should be omitted")
}

package testruntime

import (
	"bufio"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"time"
)

// SchemaVersion is the on-disk schema version Plur reads and writes.
// Older caches with an unsupported schema_version are ignored and replaced on
// the next full run.
const SchemaVersion = 5

// Cache is the persisted runtime cache. The schema shape and lifecycle rules
// are covered by the cache tests in this package.
type Cache struct {
	Meta  CacheMeta            `json:"meta"`
	Run   CacheRun             `json:"run"`
	Files map[string]FileEntry `json:"files"`
}

// CacheMeta stores cache metadata intended to be readable near the top
// of the JSON file.
type CacheMeta struct {
	SchemaVersion int    `json:"schema_version"`
	PlurVersion   string `json:"plur_version,omitempty"`
}

// CacheRun stores metadata about the most recent cache write.
type CacheRun struct {
	Cwd       string `json:"cwd,omitempty"`
	LastRunAt string `json:"last_run_at,omitempty"`
}

// FileEntry is the per-file record in the runtime cache. RuntimeSeconds is the
// runtime from the most recent full run. SplitSeconds is kept only for files
// --rspec-split has split: the example seconds in each of the SplitBuckets
// hash buckets, used to balance the file's chunks.
type FileEntry struct {
	RuntimeSeconds float64   `json:"runtime_seconds"`
	SplitSeconds   []float64 `json:"split_seconds,omitempty"`
}

// NewCache returns an empty runtime cache.
func NewCache() *Cache {
	return &Cache{
		Meta:  CacheMeta{SchemaVersion: SchemaVersion},
		Files: make(map[string]FileEntry),
	}
}

// LoadCache reads a runtime cache from disk. It returns an empty cache for
// missing files, v1 caches (map[string]float64), corrupt JSON, and entries
// with an unsupported schema_version.
func LoadCache(path string) *Cache {
	data, err := os.ReadFile(path)
	if err != nil {
		return NewCache()
	}

	var cache *Cache
	if err := json.Unmarshal(data, &cache, jsontext.AllowDuplicateNames(true), jsontext.AllowInvalidUTF8(true)); err != nil {
		return NewCache()
	}
	if cache == nil {
		return NewCache()
	}
	if cache.Meta.SchemaVersion != SchemaVersion {
		return NewCache()
	}
	if cache.Files == nil {
		cache.Files = make(map[string]FileEntry)
	}
	return cache
}

// SaveCache writes the cache atomically: temp file in the same
// directory + rename into place. The caller supplies the current plur version
// to record.
func SaveCache(cache *Cache, path, plurVersion, cwd string, lastRunAt time.Time) error {
	if cache.Meta.SchemaVersion == 0 {
		cache.Meta.SchemaVersion = SchemaVersion
	}
	cache.Meta.PlurVersion = plurVersion
	cache.Run.Cwd = cwd
	cache.Run.LastRunAt = lastRunAt.UTC().Format(time.RFC3339)
	if cache.Files == nil {
		cache.Files = make(map[string]FileEntry)
	}

	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".runtime-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	success := false
	defer func() {
		if !success {
			os.Remove(tmpPath)
		}
	}()

	writer := bufio.NewWriterSize(tmp, 64*1024)
	if err := json.MarshalWrite(writer, cache, jsontext.AllowInvalidUTF8(true)); err != nil {
		tmp.Close()
		return err
	}
	if err := writer.Flush(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	success = true

	return nil
}

// FileRuntimes returns a map of project-relative file paths to total file
// runtime in seconds. Used by file-level worker grouping. Entries with no
// recorded aggregate runtime (RuntimeSeconds == 0) are skipped so the grouper
// can apply its default-runtime fallback.
func (c *Cache) FileRuntimes() map[string]float64 {
	out := make(map[string]float64, len(c.Files))
	for path, entry := range c.Files {
		if entry.RuntimeSeconds == 0 {
			continue
		}
		out[path] = entry.RuntimeSeconds
	}
	return out
}

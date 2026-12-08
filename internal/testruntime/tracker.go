package testruntime

import (
	"hash/crc32"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/rsanheim/plur/internal/buildinfo"
	"github.com/rsanheim/plur/internal/types"
)

// RuntimeTracker collects timings after workers finish; no mutex is needed.
type RuntimeTracker struct {
	cache        *Cache
	fileRuntimes map[string]float64   // collected this run, by project-relative file path
	splitSeconds map[string][]float64 // collected this run, per file and hash bucket
	split        map[string]bool      // files split this run
	runtimeFile  string
	cwd          string
}

// NewRuntimeTracker loads this project's runtime cache.
func NewRuntimeTracker(runtimeDir string) (*RuntimeTracker, error) {
	runtimeFile, cwd, err := computeRuntimeFilePath(runtimeDir)
	if err != nil {
		return nil, err
	}

	return &RuntimeTracker{
		cache:        LoadCache(runtimeFile),
		fileRuntimes: make(map[string]float64),
		splitSeconds: make(map[string][]float64),
		split:        make(map[string]bool),
		runtimeFile:  runtimeFile,
		cwd:          cwd,
	}, nil
}

// RuntimeFilePath returns the path where runtime data is stored.
func (rt *RuntimeTracker) RuntimeFilePath() string {
	return rt.runtimeFile
}

// LoadedData returns cached file totals for worker grouping.
func (rt *RuntimeTracker) LoadedData() map[string]float64 {
	return rt.cache.FileRuntimes()
}

// AddRuntime accumulates per-file runtime collected during the current run.
func (rt *RuntimeTracker) AddRuntime(filePath string, runtime float64) {
	rt.fileRuntimes[filePath] += runtime
}

// AddTestNotification adds a test's duration to its file's runtime, for
// frameworks that don't report whole-file runtimes.
func (rt *RuntimeTracker) AddTestNotification(notification types.TestCaseNotification) {
	if notification.FilePath == "" || notification.Duration <= 0 {
		return
	}
	rt.AddRuntime(notification.FilePath, notification.Duration.Seconds())
}

// Shared examples belong to their rerunnable spec, not the support file.
func owningFile(n types.TestCaseNotification) string {
	s := strings.TrimPrefix(n.LocationRerunArgument, "./")
	if i := strings.LastIndex(s, ":"); i > 0 {
		if line, err := strconv.Atoi(s[i+1:]); err == nil && line > 0 {
			return s[:i]
		}
	}
	return n.FilePath
}

// SplitBuckets is the number of hash buckets a split file's examples fall into.
const SplitBuckets = 64

// SplitBucket returns the hash bucket of an RSpec scoped id. plur's RSpec
// formatter computes the same value: Zlib.crc32(scoped_id) % SplitBuckets.
func SplitBucket(scopedID string) int {
	return int(crc32.ChecksumIEEE([]byte(scopedID)) % SplitBuckets)
}

// SplitWeights returns each hash bucket's share of a file's runtime, from the
// bucket seconds of its last run. Without them every bucket weighs the same.
func (rt *RuntimeTracker) SplitWeights(filePath string) []float64 {
	seconds := rt.cache.Files[filePath].SplitSeconds
	var total float64
	for _, s := range seconds {
		total += s
	}

	weights := make([]float64, SplitBuckets)
	for b := range weights {
		if len(seconds) == SplitBuckets && total > 0 {
			weights[b] = seconds[b] / total
		} else {
			weights[b] = 1.0 / SplitBuckets
		}
	}
	return weights
}

// TrackSplit marks a file as split this run, so its bucket seconds are saved.
func (rt *RuntimeTracker) TrackSplit(filePath string) {
	rt.split[filePath] = true
}

// AddSplitSeconds adds an RSpec example's runtime to its file's hash bucket.
func (rt *RuntimeTracker) AddSplitSeconds(notification types.TestCaseNotification) {
	if notification.ScopedID == "" {
		return
	}
	file := owningFile(notification)
	if rt.splitSeconds[file] == nil {
		rt.splitSeconds[file] = make([]float64, SplitBuckets)
	}
	rt.splitSeconds[file][SplitBucket(notification.ScopedID)] += notification.Duration.Seconds()
}

// SaveToFile replaces the cached runtime of every file that ran and still
// exists. Bucket seconds are saved for files split this run, and refreshed for
// files that already have them.
func (rt *RuntimeTracker) SaveToFile() error {
	for filePath, runtime := range rt.fileRuntimes {
		if _, err := os.Stat(filePath); err != nil {
			continue
		}
		entry := FileEntry{RuntimeSeconds: runtime}
		if rt.split[filePath] || rt.cache.Files[filePath].SplitSeconds != nil {
			entry.SplitSeconds = rt.splitSeconds[filePath]
		}
		rt.cache.Files[filePath] = entry
	}

	return SaveCache(rt.cache, rt.runtimeFile, buildinfo.GetVersionInfo(), rt.cwd, time.Now().UTC())
}

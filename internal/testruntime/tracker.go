package testruntime

import (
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
	fileRuntimes map[string]float64 // collected this run, by project-relative file path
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

// AddTestNotification records timings under the rerunnable owning spec.
func (rt *RuntimeTracker) AddTestNotification(notification types.TestCaseNotification) {
	if notification.FilePath == "" || notification.Duration <= 0 {
		return
	}
	rt.AddRuntime(owningFile(notification), notification.Duration.Seconds())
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

// SaveToFile replaces the cached runtime of every file that ran and still
// exists.
func (rt *RuntimeTracker) SaveToFile() error {
	for filePath, runtime := range rt.fileRuntimes {
		if _, err := os.Stat(filePath); err != nil {
			continue
		}
		rt.cache.Files[filePath] = FileEntry{RuntimeSeconds: runtime}
	}

	return SaveCache(rt.cache, rt.runtimeFile, buildinfo.GetVersionInfo(), rt.cwd, time.Now().UTC())
}

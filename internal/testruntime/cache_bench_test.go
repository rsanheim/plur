package testruntime

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/rsanheim/plur/internal/buildinfo"
	"github.com/rsanheim/plur/internal/testutil"
	"github.com/stretchr/testify/require"
)

const benchFileCount = 745

func BenchmarkCache_LoadLargeRspecCache(b *testing.B) {
	cache := buildRspecCache(benchFileCount)
	dir := b.TempDir()
	path := filepath.Join(dir, "runtime.json")
	savedAt := time.Date(2026, 5, 22, 20, 48, 43, 0, time.UTC)

	requireBenchmarkNoError(b, SaveCache(cache, path, "bench", "/Users/example/rubocop", savedAt))
	stat, err := os.Stat(path)
	requireBenchmarkNoError(b, err)
	b.SetBytes(stat.Size())
	b.ReportAllocs()

	b.ResetTimer()
	for range b.N {
		loaded := LoadCache(path)
		if len(loaded.Files) != benchFileCount {
			b.Fatalf("loaded %d files, want %d", len(loaded.Files), benchFileCount)
		}
	}
}

// TestCacheLoadBudget enforces the runtime-cache load budget. The cache is read
// on every plur run against a large suite, so a regression here slows everyone.
func TestCacheLoadBudget(t *testing.T) {
	if buildinfo.RaceEnabled {
		t.Skip("skipping cache load budget under race detector")
	}

	budgetMS := 30.0
	if testutil.IsCI() {
		budgetMS = 45.0
	}
	if v, ok := os.LookupEnv("PLUR_CACHE_LOAD_BUDGET_MS"); ok {
		parsed, err := strconv.ParseFloat(v, 64)
		if err != nil {
			t.Fatalf("invalid PLUR_CACHE_LOAD_BUDGET_MS=%q: %v", v, err)
		}
		budgetMS = parsed
	}

	// best of 3 runs
	bestMS := 0.0
	for i := range 3 {
		res := testing.Benchmark(BenchmarkCache_LoadLargeRspecCache)
		ms := float64(res.NsPerOp()) / 1e6
		if i == 0 || ms < bestMS {
			bestMS = ms
		}
	}

	t.Logf("runtime cache load = %.1fms (budget %.0fms)", bestMS, budgetMS)
	if bestMS > budgetMS {
		t.Fatalf("runtime cache load %.1fms exceeds %.0fms budget", bestMS, budgetMS)
	}
}

func BenchmarkCache_Scale(b *testing.B) {
	for _, size := range []struct {
		name  string
		files int
	}{
		{"Empty", 0},
		{"Small", 25},
		{"Medium", 250},
		{"RuboCop", benchFileCount},
		{"ExtraLarge", 3000},
		{"Huge", 20000},
	} {
		b.Run(size.name, func(b *testing.B) {
			cache := buildRspecCache(size.files)
			path := filepath.Join(b.TempDir(), "runtime.json")
			savedAt := time.Date(2026, 5, 22, 20, 48, 43, 0, time.UTC)
			requireBenchmarkNoError(b, SaveCache(cache, path, "bench", "/Users/example/rubocop", savedAt))
			require.Equal(b, cache, LoadCache(path))
			stat, err := os.Stat(path)
			requireBenchmarkNoError(b, err)

			b.Run("Load", func(b *testing.B) {
				b.SetBytes(stat.Size())
				b.ReportAllocs()
				for b.Loop() {
					loaded := LoadCache(path)
					if len(loaded.Files) != size.files {
						b.Fatalf("loaded %d files, want %d", len(loaded.Files), size.files)
					}
				}
			})
			b.Run("Save", func(b *testing.B) {
				b.SetBytes(stat.Size())
				b.ReportAllocs()
				for b.Loop() {
					requireBenchmarkNoError(b, SaveCache(cache, path, "bench", "/Users/example/rubocop", savedAt))
				}
			})
		})
	}
}

func buildRspecCache(fileCount int) *Cache {
	cache := NewCache()
	for fileIndex := range fileCount {
		filePath := fmt.Sprintf("spec/rubocop/cop/generated_%03d_spec.rb", fileIndex)
		cache.Files[filePath] = FileEntry{RuntimeSeconds: 0.1 + float64(fileIndex%97)/100}
	}
	return cache
}

func requireBenchmarkNoError(b *testing.B, err error) {
	b.Helper()
	if err != nil {
		b.Fatal(err)
	}
}

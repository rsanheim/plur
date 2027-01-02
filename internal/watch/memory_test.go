package watch

import (
	"io"
	"os"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
)

// A long watch session on one file should retain a fixed amount of state.
// Keep the controller alive across samples. No rules match, so each batch
// reaches the planner without launching a subprocess.
func TestControllerRun_RetainedHeap(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		watcher := newFakeWatcher()
		signals := make(chan os.Signal, 1)
		done := make(chan error, 1)
		controller := NewController(ControllerConfig{
			Watcher:       watcher,
			DebounceDelay: 250 * time.Millisecond,
			Signals:       signals,
			Stdin:         strings.NewReader(""),
			Stdout:        io.Discard,
		})
		go func() { done <- controller.Run() }()
		defer func() {
			signals <- syscall.SIGTERM
			require.NoError(t, <-done)
		}()

		write := func(count int, interval time.Duration) {
			const path = "app/javascript/controllers/navigation/menu_controller.js"
			for range count {
				// Decoding each watcher event allocates a fresh path string.
				watcher.events <- Event{EffectType: "modify", PathName: strings.Clone(path)}
				time.Sleep(interval) // synctest advances virtual time
			}
			synctest.Wait()
		}

		// Warm up before measuring. HeapAlloc includes the entire test process,
		// so leave room for runtime noise and keep this test serial.
		write(1_000, time.Second)
		baseline := liveHeapBytes()
		const budget int64 = 512 << 10

		// One write per second lets every batch finish before the next write.
		const sampleEvery = 10_000
		for n := sampleEvery; n <= 50_000; n += sampleEvery {
			write(sampleEvery, time.Second)
			require.Less(t, liveHeapBytes()-baseline, budget, "retained bytes after %d completed batches", n)
		}

		// Sample before the debounce timer fires to catch duplicate paths
		// that would be released as soon as writes stop.
		write(10_000, 10*time.Millisecond)
		require.Less(t, liveHeapBytes()-baseline, budget, "retained bytes during a continuous burst")
	})
}

func liveHeapBytes() int64 {
	runtime.GC()
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	return int64(stats.HeapAlloc)
}

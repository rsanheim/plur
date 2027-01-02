package watch

import (
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/rsanheim/plur/internal/framework"
	"github.com/stretchr/testify/require"
)

func TestWatchRetainedHeap(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	writeFileTree(t, root, "lib/user.rb", "spec/user_spec.rb")

	// Vary filenames reproducibly while keeping the working set bounded.
	rng := rand.New(rand.NewPCG(1, 2))
	paths := make([]string, 32)
	for i := range paths {
		paths[i] = filepath.Join(root, "lib/services/notifications", fmt.Sprintf("%x_delivery.rb", rng.Uint64()))
	}

	synctest.Test(t, func(t *testing.T) {
		feed := startWatchReplay(t, root)
		const runEvery = 1_000
		send := func(count int, interval time.Duration) {
			effects := [...]string{"create", "modify", "modify", "modify", "rename", "destroy"}
			for i := range count {
				event := Event{
					PathType:   "file",
					PathName:   paths[rng.IntN(len(paths))],
					EffectType: effects[i%len(effects)],
				}
				// Most files have no matching spec. Periodically trigger a real job.
				if i%runEvery == 0 {
					event.PathName = filepath.Join(root, "lib/user.rb")
					event.EffectType = "modify"
				}
				require.NoError(t, feed.Encode(event))
				time.Sleep(interval) // virtual time
			}
			synctest.Wait()
		}

		// Warm up before measuring. HeapAlloc includes the entire test process,
		// so leave room for runtime noise and keep this test serial.
		send(runEvery, time.Second)
		baseline := liveHeapBytes()
		const budget int64 = 512 << 10

		// One event per second lets the debounce timer expire between edits.
		const sampleEvery = 10_000
		for n := sampleEvery; n <= 50_000; n += sampleEvery {
			send(sampleEvery, time.Second)
			require.Less(t, liveHeapBytes()-baseline, budget, "retained bytes after %d events", n)

			runs, err := os.ReadFile(filepath.Join(root, "runs"))
			require.NoError(t, err)
			require.Equal(t, strings.Repeat("spec/user_spec.rb\n", 1+n/runEvery), string(runs))
		}

		// Sample while the burst is still pending. A flush can hide duplicates.
		send(10_000, 10*time.Millisecond)
		require.Less(t, liveHeapBytes()-baseline, budget, "retained bytes during a continuous burst")
	})
}

func liveHeapBytes() int64 {
	runtime.GC()
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	return int64(stats.HeapAlloc)
}

// Replace the native process with a pipe so virtual time controls the event
// rate. The real watcher decodes its JSON stream.
type replayWatcher struct {
	*Watcher
	stdout io.Reader
}

func (w replayWatcher) Start() error {
	go w.readEvents(w.stdout)
	return nil
}

func startWatchReplay(t *testing.T, root string) *json.Encoder {
	t.Helper()
	events, feed := io.Pipe()
	stdin, commands := io.Pipe()
	job := framework.Job{
		Name: "rspec",
		Cmd:  []string{"sh", "-c", `echo "running $1" >&2; echo "$1"; echo "$1" >> runs`, "spec"},
	}
	controller := NewController(ControllerConfig{
		Planner: Planner{
			CWD:            root,
			Watches:        []WatchMapping{libToSpec()},
			Jobs:           map[string]framework.Job{job.Name: job},
			IgnorePatterns: DefaultIgnorePatterns,
		},
		RunAllJob:     JobRun{Job: job},
		DebounceDelay: 250 * time.Millisecond,
		Watcher:       replayWatcher{NewWatcher(&WatcherConfig{Directory: root}, ""), events},
		Stdin:         stdin,
		Stdout:        os.Stdout,
	})
	done := make(chan error, 1)
	go func() { done <- controller.Run() }()
	t.Cleanup(func() {
		defer feed.Close()
		defer commands.Close()
		_, err := fmt.Fprintln(commands, "exit")
		require.NoError(t, err)
		require.NoError(t, <-done)
	})
	return json.NewEncoder(feed)
}

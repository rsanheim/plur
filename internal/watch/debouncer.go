package watch

import (
	"sync"
	"time"
)

type Debouncer struct {
	mu      sync.Mutex
	delay   time.Duration
	timer   *time.Timer
	pending []string
}

func NewDebouncer(delay time.Duration) *Debouncer {
	return &Debouncer{delay: delay}
}

// Debounce calls the function after the delay, resetting if called again
func (d *Debouncer) Debounce(files []string, fn func(TargetSet)) {
	d.mu.Lock()
	defer d.mu.Unlock()

	// NewTargetSet drops repeats when the timer fires.
	d.pending = append(d.pending, files...)

	if d.timer != nil {
		d.timer.Stop()
	}

	d.timer = time.AfterFunc(d.delay, func() {
		d.mu.Lock()

		pending := NewTargetSet(d.pending...)
		d.pending = nil

		d.mu.Unlock()

		if pending.Len() > 0 {
			fn(pending)
		}
	})
}

package ui

import (
	"context"
	"slices"
	"testing"
	"time"
)

// fakeStopper ends work after it was stopped; work < 0: never.
type fakeStopper struct {
	work    time.Duration
	stopped time.Time
	ended   bool // Wait saw the end
}

func (f *fakeStopper) Stop() { f.stopped = time.Now() }

func (f *fakeStopper) Wait(d time.Duration) {
	left := f.work - time.Since(f.stopped)
	if f.work < 0 || left > d {
		time.Sleep(d)
		return
	}
	time.Sleep(left)
	f.ended = true
}

// Workers that hang share one time limit; those that end are waited for.
func TestStopAll(t *testing.T) {
	const ms = time.Millisecond
	for _, c := range []struct {
		name           string
		first, last    []time.Duration
		jobs           time.Duration
		min, max       time.Duration
		ended, endLast []bool
	}{
		{"idle", []time.Duration{0, 0}, []time.Duration{0}, 0, 0, 300 * ms, []bool{true, true}, []bool{true}},
		{"all hang", []time.Duration{-1, -1}, []time.Duration{-1}, 0, 380 * ms, 700 * ms, []bool{false, false}, []bool{false}},
		{"one hangs", []time.Duration{-1, 200 * ms}, []time.Duration{200 * ms}, 0, 380 * ms, 700 * ms, []bool{false, true}, []bool{true}},
		// The time of the jobs counts for the others, the file operations
		// still get their own.
		{"long jobs", []time.Duration{-1, 300 * ms}, []time.Duration{-1}, 500 * ms, 580 * ms, 850 * ms, []bool{false, true}, []bool{false}},
		{"work after long jobs", nil, []time.Duration{50 * ms}, 500 * ms, 540 * ms, 850 * ms, nil, []bool{true}},
	} {
		t.Run(c.name, func(t *testing.T) {
			var first, last []*fakeStopper
			stoppers := func(to *[]*fakeStopper, ds []time.Duration) (ws []stopper) {
				for _, d := range ds {
					f := &fakeStopper{work: d}
					*to = append(*to, f)
					ws = append(ws, f)
				}
				return ws
			}
			t0 := time.Now()
			var jobsEnd time.Time
			stopAll(stoppers(&first, c.first), func() {
				time.Sleep(c.jobs)
				jobsEnd = time.Now()
			}, func() []stopper {
				if jobsEnd.IsZero() {
					t.Error("file operations end while the jobs run")
				}
				return stoppers(&last, c.last)
			}, 400*ms, 100*ms)
			if d := time.Since(t0); d < c.min || d > c.max {
				t.Errorf("took %v, want %v to %v", d, c.min, c.max)
			}
			for _, f := range first {
				if f.stopped.IsZero() || f.stopped.Sub(t0) > 300*ms {
					t.Errorf("stopped %v, started %v", f.stopped, t0)
				}
			}
			for _, f := range last {
				if f.stopped.IsZero() {
					t.Error("file operations not stopped")
				}
			}
			ended := func(fs []*fakeStopper) (b []bool) {
				for _, f := range fs {
					b = append(b, f.ended)
				}
				return b
			}
			if got := ended(first); !slices.Equal(got, c.ended) {
				t.Errorf("ended %v, want %v", got, c.ended)
			}
			if got := ended(last); !slices.Equal(got, c.endLast) {
				t.Errorf("file operations ended %v, want %v", got, c.endLast)
			}
		})
	}
}

// A watcher of the recycle bin that hangs in the shell does not keep the
// program from ending.
func TestWatchBinHangs(t *testing.T) {
	if !hasRecycleBin {
		t.Skip("no recycle bin on this platform")
	}
	release, started := make(chan struct{}), make(chan struct{})
	old := watchRecycleBin
	watchRecycleBin = func(context.Context, func()) error {
		close(started)
		<-release
		return nil
	}
	t.Cleanup(func() { watchRecycleBin = old })
	defer close(release)
	stop := newDriver(t).u.watchBin()
	<-started
	done := make(chan struct{})
	go func() { stop(); close(done) }()
	select {
	case <-done:
	case <-time.After(binStopWait + 3*time.Second):
		t.Fatal("stop waits for the watcher")
	}
}

package job

import (
	"context"
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

// threeFiles creates three files to recycle.
func threeFiles(t *testing.T) (srcs []string) {
	t.Helper()
	root := t.TempDir()
	for _, n := range []string{"a", "b", "c"} {
		p := filepath.Join(root, n)
		write(t, p, n)
		srcs = append(srcs, p)
	}
	return srcs
}

// After a cancel nothing is tried again one by one, whatever the call says:
// the one given up may still be at work. The next job runs.
func TestRecycleCancelOnce(t *testing.T) {
	for _, late := range []error{context.Canceled, errors.New("shell")} {
		var calls atomic.Int32
		started := make(chan struct{})
		q := newQueue(t, Config{Recycle: func(ctx context.Context, ps []string, done func(string, string)) error {
			if calls.Add(1) > 1 {
				done(ps[0], "bin")
				return nil
			}
			done(ps[0], "bin")
			close(started)
			<-ctx.Done()
			return late
		}})
		srcs := threeFiles(t)
		id := q.Add(Spec{Kind: Recycle, Sources: srcs})
		<-started
		q.Cancel(id)
		i := wait(t, q, id)
		if n := calls.Load(); n != 1 || i.State != Cancelled || len(i.Errors) != 0 || i.Failure != nil {
			t.Errorf("%v: %d calls, state %v, errors %v", late, n, i.State, i.Errors)
		}
		if len(i.Undo) != 1 || i.Undo[0].From != srcs[0] {
			t.Errorf("undo %v", i.Undo)
		}
		noErrors(t, run(t, q, Spec{Kind: Recycle, Sources: srcs[:1]}))
	}
}

// Without progress for a while a job says that it waits for the system;
// progress, an answer and an error that is asked about end that.
func TestRecycleSystemBusy(t *testing.T) {
	old := sysWaitShown
	if old < 5*time.Second || old > 15*time.Second {
		t.Errorf("shown after %v", old)
	}
	sysWaitShown = 300 * time.Millisecond
	t.Cleanup(func() { sysWaitShown = old })
	step := make(chan string)
	var calls atomic.Int32
	q := newQueue(t, Config{Recycle: func(_ context.Context, ps []string, done func(string, string)) error {
		calls.Add(1)
		for {
			switch <-step {
			case "done":
				done(ps[0], "bin")
			case "fail":
				return errors.New("shell")
			case "end":
				return nil
			}
		}
	}})
	busy := func() bool { return snapshot(q, 1).SystemBusy }
	until := func(what string, f func() bool) {
		t.Helper()
		for t0 := time.Now(); !f(); time.Sleep(5 * time.Millisecond) {
			if time.Since(t0) > 5*time.Second {
				t.Fatal(what)
			}
		}
	}
	t0 := time.Now()
	id := q.Add(Spec{Kind: Recycle, Sources: threeFiles(t)[:1], AskErrors: true})
	if id != 1 {
		t.Fatal(id)
	}
	until("first call", func() bool { return calls.Load() == 1 })
	until("not busy", busy)
	if d := time.Since(t0); d < 250*time.Millisecond {
		t.Errorf("busy after %v", d)
	}
	step <- "done"
	until("busy after progress", func() bool { return !busy() })
	until("not busy again", busy)
	step <- "fail" // now one by one
	until("second call", func() bool { return calls.Load() == 2 })
	if busy() {
		t.Error("the time counts on in the next call")
	}
	until("not busy in the second call", busy)
	step <- "fail"
	until("no question", func() bool { return snapshot(q, id).Failure != nil })
	time.Sleep(sysWaitShown + 100*time.Millisecond)
	if busy() {
		t.Error("busy while it asks")
	}
	q.Answer(id, Retry)
	until("third call", func() bool { return calls.Load() == 3 })
	step <- "end"
	if i := wait(t, q, id); i.SystemBusy || i.State != Done {
		t.Errorf("ended: busy %v, state %v", i.SystemBusy, i.State)
	}
}

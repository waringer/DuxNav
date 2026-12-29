package job

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/testtemp"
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

// Entries without a recycle bin are deleted unasked only with DeleteNoBin:
// else each is asked about, "all" answers for the rest. The others are
// recycled.
func TestRecycleNoBin(t *testing.T) {
	for _, c := range []struct {
		name    string
		noAsk   bool
		del     bool // DeleteNoBin
		answers []ErrorAction
		left    []string // of a, b, c; ok can be recycled
		errs    int
	}{
		{"one by one", false, false, []ErrorAction{DeletePermanently, SkipError, DeletePermanently}, []string{"b"}, 1},
		{"delete all", false, false, []ErrorAction{SkipError, DeleteAll}, []string{"a"}, 1},
		{"skip all", false, false, []ErrorAction{DeletePermanently, SkipAllErrors}, []string{"b", "c"}, 2},
		{"unasked", true, false, nil, []string{"a", "b", "c"}, 3},
		{"DeleteNoBin", false, true, nil, nil, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			var srcs []string
			for _, n := range []string{"a", "ok", "b", "c"} {
				write(t, filepath.Join(root, n, "f"), n)
				srcs = append(srcs, filepath.Join(root, n))
			}
			var recycled []string
			q := newQueue(t, Config{Recycle: func(_ context.Context, ps []string, done func(string, string)) error {
				for _, p := range ps {
					if filepath.Base(p) != "ok" {
						return ErrNoBin
					}
					recycled = append(recycled, filepath.Base(p))
					testtemp.RemoveAll(p)
					done(p, "")
				}
				return nil
			}})
			id := q.Add(Spec{Kind: Recycle, AskErrors: !c.noAsk, DeleteNoBin: c.del, Sources: srcs})
			for k, a := range c.answers {
				f := failure(t, q, id)
				if !f.CanDelete || f.CanDeleteAll != (k < 2) || f.CanForce || f.CanRetry {
					t.Errorf("question %d: %+v", k, f)
				}
				q.Answer(id, a)
				waitAnswered(t, q, id, f)
			}
			i := wait(t, q, id)
			var left []string
			for _, n := range []string{"a", "b", "c", "ok"} {
				if _, err := os.Stat(filepath.Join(root, n, "f")); err == nil {
					left = append(left, n)
				}
			}
			if !slices.Equal(left, c.left) || len(i.Errors) != c.errs || i.Files != i.FilesDone {
				t.Errorf("left %q, errors %v, %d of %d", left, i.Errors, i.FilesDone, i.Files)
			}
			if !slices.Equal(recycled, []string{"ok"}) {
				t.Errorf("recycled %q", recycled)
			}
		})
	}
}

// DeleteNoBin holds for an Undo too, and for what RetryFailed repeats.
func TestDeleteNoBinRetry(t *testing.T) {
	for _, kind := range []Kind{Recycle, Undo} {
		for _, del := range []bool{false, true} {
			p := filepath.Join(t.TempDir(), "a")
			write(t, p, "a")
			var broken atomic.Bool
			broken.Store(true)
			q := newQueue(t, Config{Recycle: func(context.Context, []string, func(string, string)) error {
				if broken.Load() {
					return errors.New("shell")
				}
				return ErrNoBin
			}})
			s := Spec{Kind: Recycle, Sources: []string{p}}
			if kind == Undo {
				s, _ = UndoSpec([]UndoStep{{Op: UndoRecycle, To: p}})
			}
			s.DeleteNoBin = del
			i := run(t, q, s)
			if _, err := os.Stat(p); err != nil || len(i.Errors) != 1 {
				t.Fatalf("%v: %v, errors %v", kind, err, i.Errors)
			}
			broken.Store(false)
			id, ok := q.RetryFailed(i.ID)
			if !ok {
				t.Fatalf("%v: not repeated", kind)
			}
			i = wait(t, q, id)
			if _, err := os.Stat(p); (err != nil) != del || (len(i.Errors) == 0) != del {
				t.Errorf("%v, DeleteNoBin %v: %v, errors %v", kind, del, err, i.Errors)
			}
		}
	}
}

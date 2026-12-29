package job

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/testtemp"
)

// undoAsked runs an Undo of steps that asks about errors. Each question
// gets the next of answers; a question beyond them fails the test. It
// returns the Undo job and the questions asked.
func undoAsked(t *testing.T, q *Queue, steps []UndoStep, answers ...ErrorAction) (Info, []*Failure) {
	t.Helper()
	s, ok := UndoSpec(steps)
	if !ok {
		t.Fatalf("nothing to undo")
	}
	s.AskErrors = true
	id := q.Add(s)
	var asked []*Failure
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		for _, i := range q.Snapshot() {
			if i.ID != id {
				continue
			}
			if i.State.Finished() {
				return i, asked
			}
			if i.Failure != nil {
				if len(asked) == len(answers) {
					t.Fatalf("asked unexpectedly: %v", i.Failure.Error)
				}
				asked = append(asked, i.Failure)
				q.Answer(id, answers[len(asked)-1])
				for q.find(id).info().Failure == i.Failure { // taken up
					time.Sleep(time.Millisecond)
				}
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("undo %d did not finish", id)
	return Info{}, nil
}

// TestUndoAsksWhenChanged: an Undo asks before it takes back an entry
// changed since the job; Skip keeps it (with an error to retry), Undo
// anyway takes it back, an unchanged entry is taken back unasked.
func TestUndoAsksWhenChanged(t *testing.T) {
	old := time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC)
	changes := []struct {
		name   string
		change func(t *testing.T, p string)
		want   string
	}{
		{"unchanged", nil, "data"},
		{"written", func(t *testing.T, p string) {
			if err := os.WriteFile(p, []byte("data+more"), 0o644); err != nil {
				t.Fatal(err)
			}
		}, "data+more"},
		{"touched", func(t *testing.T, p string) {
			if err := os.Chtimes(p, old.Add(time.Hour), old.Add(time.Hour)); err != nil {
				t.Fatal(err)
			}
		}, "data"},
		{"replaced", func(t *testing.T, p string) {
			tmp := p + ".tmp"
			os.WriteFile(tmp, []byte("data"), 0o644)
			os.Chtimes(tmp, old, old)
			if err := testtemp.Rename(tmp, p); err != nil {
				t.Fatal(err)
			}
		}, "data"},
	}
	for _, kind := range []Kind{Copy, Move} {
		for _, c := range changes {
			for _, force := range []bool{false, true} {
				if c.change == nil && force {
					continue
				}
				name := kind.String() + "/" + c.name
				if force {
					name += "/force"
				}
				t.Run(name, func(t *testing.T) {
					root := t.TempDir()
					src, dest := filepath.Join(root, "a", "x.txt"), filepath.Join(root, "b")
					write(t, src, "data")
					os.Chtimes(src, old, old)
					os.MkdirAll(dest, 0o755)
					q := newQueue(t, Config{Recycle: removeRecycle})
					i := run(t, q, Spec{Kind: kind, Sources: []string{src}, Dest: dest})
					noErrors(t, i)
					dst := filepath.Join(dest, "x.txt")
					if c.change != nil {
						c.change(t, dst)
					}
					var answers []ErrorAction
					if c.change != nil {
						answers = []ErrorAction{SkipError}
						if force {
							answers[0] = Force
						}
					}
					u, asked := undoAsked(t, q, i.Undo, answers...)
					if len(asked) != len(answers) {
						t.Fatalf("asked %d times, want %d", len(asked), len(answers))
					}
					if len(asked) > 0 && (!asked[0].CanForce || !errors.Is(asked[0].Err, errChangedSince)) {
						t.Fatalf("question %+v", asked[0])
					}
					switch {
					case c.change != nil && !force: // kept where the job left it
						if len(u.Errors) != 1 || !errors.Is(u.Errors[0].Err, errChangedSince) || u.Errors[0].Redo == nil {
							t.Fatalf("errors %+v", u.Errors)
						}
						if kind == Copy {
							wantTree(t, root, "a/", "a/x.txt=data", "b/", "b/x.txt="+c.want)
						} else {
							wantTree(t, root, "a/", "b/", "b/x.txt="+c.want)
						}
					default: // taken back
						noErrors(t, u)
						if kind == Copy {
							wantTree(t, root, "a/", "a/x.txt=data", "b/")
						} else {
							wantTree(t, root, "a/", "a/x.txt="+c.want, "b/")
						}
					}
				})
			}
		}
	}
}

// TestUndoFolderStamp: a new folder is taken back with what was put into
// it since; a folder replaced by another of the same name is asked about.
func TestUndoFolderStamp(t *testing.T) {
	for _, replace := range []bool{false, true} {
		root := t.TempDir()
		src, dest := filepath.Join(root, "a", "dir"), filepath.Join(root, "b")
		write(t, filepath.Join(src, "f.txt"), "f")
		os.MkdirAll(dest, 0o755)
		q := newQueue(t, Config{Recycle: removeRecycle})
		i := run(t, q, Spec{Kind: Copy, Sources: []string{src}, Dest: dest})
		noErrors(t, i)
		dir := filepath.Join(dest, "dir")
		var answers []ErrorAction
		if replace {
			gone := func() error { return testtemp.RemoveAll(dir) }
			if runtime.GOOS != "windows" {
				// Linux gives the inode of a removed folder to the next one.
				gone = func() error { return testtemp.Rename(dir, filepath.Join(t.TempDir(), "dir")) }
			}
			if err := gone(); err != nil {
				t.Fatal(err)
			}
			write(t, filepath.Join(dir, "g.txt"), "g")
			answers = []ErrorAction{SkipError}
		} else {
			time.Sleep(20 * time.Millisecond) // a later write time of the folder
			write(t, filepath.Join(dir, "new.txt"), "n")
		}
		u, asked := undoAsked(t, q, i.Undo, answers...)
		if len(asked) != len(answers) {
			t.Fatalf("replace %v: asked %d times", replace, len(asked))
		}
		if replace {
			wantTree(t, root, "a/", "a/dir/", "a/dir/f.txt=f", "b/", "b/dir/", "b/dir/g.txt=g")
		} else {
			noErrors(t, u)
			wantTree(t, root, "a/", "a/dir/", "a/dir/f.txt=f", "b/")
		}
	}
}

// TestUndoOverwriteInJob: a job that writes a target twice (two sources of
// the same name, Overwrite) takes back its last copy unasked.
func TestUndoOverwriteInJob(t *testing.T) {
	root := t.TempDir()
	a, c, dest := filepath.Join(root, "a", "x.txt"), filepath.Join(root, "c", "x.txt"), filepath.Join(root, "b")
	write(t, a, "first")
	write(t, c, "second, longer")
	os.MkdirAll(dest, 0o755)
	q := newQueue(t, Config{Recycle: removeRecycle})
	i := run(t, q, Spec{Kind: Copy, Sources: []string{a, c}, Dest: dest, Policy: Overwrite})
	noErrors(t, i)
	u, _ := undoAsked(t, q, i.Undo)
	noErrors(t, u)
	wantTree(t, root, "a/", "a/x.txt=first", "b/", "c/", "c/x.txt=second, longer")
}

// TestRetryFailedUndo: a step of an Undo that failed is repeated by Retry
// failed, alone.
func TestRetryFailedUndo(t *testing.T) {
	root := t.TempDir()
	src, dest := filepath.Join(root, "a"), filepath.Join(root, "b")
	write(t, filepath.Join(src, "x.txt"), "x")
	write(t, filepath.Join(src, "y.txt"), "y")
	os.MkdirAll(dest, 0o755)
	fail := filepath.Join(dest, "x.txt")
	broken := true
	recycle := func(ctx context.Context, ps []string, done func(orig, bin string)) error {
		for _, p := range ps {
			if broken && samePath(p, fail) {
				return errors.New("locked")
			}
			if err := removeRecycle(ctx, []string{p}, done); err != nil {
				return err
			}
		}
		return nil
	}
	q := newQueue(t, Config{Recycle: recycle})
	i := run(t, q, Spec{Kind: Copy, Sources: []string{filepath.Join(src, "x.txt"), filepath.Join(src, "y.txt")}, Dest: dest})
	noErrors(t, i)
	s, _ := UndoSpec(i.Undo)
	u := run(t, q, s)
	if len(u.Errors) != 1 || u.Errors[0].Redo == nil || !samePath(u.Errors[0].Path, fail) {
		t.Fatalf("errors %+v", u.Errors)
	}
	wantTree(t, root, "a/", "a/x.txt=x", "a/y.txt=y", "b/", "b/x.txt=x")
	broken = false
	id, ok := q.RetryFailed(u.ID)
	if !ok {
		t.Fatal("no retry")
	}
	r := wait(t, q, id)
	noErrors(t, r)
	if r.RetryOf != u.ID || !r.RetryAll {
		t.Fatalf("retry of %d, all %v", r.RetryOf, r.RetryAll)
	}
	if r.Spec.Kind != Undo || len(r.Spec.Undo) != 1 || !samePath(r.Spec.Undo[0].To, fail) || r.Spec.Undo[0].Stamp == nil {
		t.Fatalf("retried %+v", r.Spec.Undo)
	}
	wantTree(t, root, "a/", "a/x.txt=x", "a/y.txt=y", "b/")
}

// TestRedoSteps: an entry within a step's folder becomes a step of its own.
func TestRedoSteps(t *testing.T) {
	p := testtemp.Path
	steps := []UndoStep{{Op: UndoMove, From: p(`C:\a\d`), To: p(`D:\b\d`)}, {Op: UndoRecycle, To: p(`D:\b\x`)}}
	got := redoSteps(steps, []Item{{Src: p(`D:\b\d\f`), Dst: p(`C:\a\d\f`)}, {Src: p(`D:\b\x`)}})
	want := []UndoStep{{Op: UndoMove, From: p(`C:\a\d\f`), To: p(`D:\b\d\f`)}, {Op: UndoRecycle, To: p(`D:\b\x`)}}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("got %+v", got)
	}
}

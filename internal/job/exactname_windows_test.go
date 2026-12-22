//go:build windows

package job

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// Jobs on "foo." must not touch or read foo next to it, which Win32 takes
// it for.
func TestExactNames(t *testing.T) {
	for _, kind := range []Kind{Copy, Move, Delete} {
		t.Run(kind.String(), func(t *testing.T) {
			dir := t.TempDir()
			long := `\\?\` + dir + `\`
			t.Cleanup(func() { os.RemoveAll(`\\?\` + dir) }) // TempDir cannot remove these names
			for _, n := range []string{"foo", "foo.", "dst"} {
				if err := os.Mkdir(long+n, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			for _, n := range []string{`foo\plain`, `foo.\dot`, `foo.\dot.`} {
				if err := os.WriteFile(long+n, []byte(n), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			q := newQueue(t, Config{})
			s := Spec{Kind: kind, Sources: []string{filepath.Join(dir, "foo.")}}
			if kind != Delete {
				s.Dest = filepath.Join(dir, "dst")
			}
			noErrors(t, run(t, q, s))

			names := func(p string) (out []string) {
				des, err := os.ReadDir(long + p)
				if err != nil && !errors.Is(err, fs.ErrNotExist) {
					t.Error(err)
				}
				for _, de := range des {
					out = append(out, de.Name())
				}
				return out
			}
			both := []string{"dot", "dot."}
			var src, dst []string
			if kind == Copy {
				src = both
			}
			if kind != Delete {
				dst = both
			}
			if got := names("foo"); !slices.Equal(got, []string{"plain"}) {
				t.Errorf("foo holds %q", got)
			}
			if got := names("foo."); !slices.Equal(got, src) {
				t.Errorf("foo. holds %q, want %q", got, src)
			}
			if got := names(`dst\foo.`); !slices.Equal(got, dst) {
				t.Errorf(`dst\foo. holds %q, want %q`, got, dst)
			}
		})
	}
}

// The recycle bin cannot take "foo.": the job asks and deletes exactly it
// permanently if told so; the other sources go to the bin unasked.
func TestRecycleInexact(t *testing.T) {
	for _, act := range []ErrorAction{DeletePermanently, SkipError} {
		dir := t.TempDir()
		long := `\\?\` + dir + `\`
		t.Cleanup(func() { os.RemoveAll(`\\?\` + dir) })
		for _, n := range []string{"foo", "foo.", "bar"} {
			if err := os.Mkdir(long+n, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(long+n+`\f`, []byte(n), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		var got []string
		q := newQueue(t, Config{Recycle: func(_ context.Context, ps []string, done func(string, string)) error {
			got = append(got, ps...)
			for _, p := range ps {
				done(p, "")
			}
			return nil
		}})
		id := q.Add(Spec{Kind: Recycle, AskErrors: true, Sources: []string{filepath.Join(dir, "foo."), filepath.Join(dir, "bar")}})
		if f := failure(t, q, id); !f.CanDelete || f.CanDeleteAll || f.CanRetry || !errors.Is(f.Err, winpath.ErrInexact) {
			t.Errorf("failure %+v", f)
		}
		q.Answer(id, act)
		i := wait(t, q, id)
		if !slices.Equal(got, []string{filepath.Join(dir, "bar")}) {
			t.Errorf("recycled %q", got)
		}
		if _, err := os.Lstat(long + "foo."); (err == nil) != (act == SkipError) {
			t.Errorf("answer %v: foo. %v", act, err)
		}
		if _, err := os.Lstat(long + `foo\f`); err != nil {
			t.Errorf("answer %v: foo: %v", act, err)
		}
		if (len(i.Errors) == 0) != (act == DeletePermanently) || i.FilesDone != i.Files {
			t.Errorf("answer %v: errors %v, %d of %d", act, i.Errors, i.FilesDone, i.Files)
		}
	}
}

// Undo gives back names that end with a dot or a space, which nobody could
// type as new ones.
func TestUndoRenameInexact(t *testing.T) {
	for _, kind := range []Kind{Rename, BulkRename} {
		dir := t.TempDir()
		long := `\\?\` + dir + `\`
		t.Cleanup(func() { os.RemoveAll(`\\?\` + dir) })
		for _, n := range []string{"foo", "foo "} {
			if err := os.WriteFile(long+n, []byte(n), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		q := newQueue(t, Config{})
		i := run(t, q, Spec{Kind: kind, Sources: []string{filepath.Join(dir, "foo ")}, Names: []string{"bar"}})
		noErrors(t, i)
		if b, err := os.ReadFile(long + "bar"); err != nil || string(b) != "foo " {
			t.Errorf("%v: bar holds %q, %v", kind, b, err)
		}
		undo, ok := UndoSpec(i.Undo)
		if !ok {
			t.Fatalf("%v: nothing to undo", kind)
		}
		noErrors(t, run(t, q, undo))
		if b, err := os.ReadFile(long + "foo "); err != nil || string(b) != "foo " {
			t.Errorf("%v undone: %q, %v", kind, b, err)
		}
	}
}

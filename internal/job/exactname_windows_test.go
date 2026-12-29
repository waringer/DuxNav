//go:build windows

package job

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/platform/winpath"
	"github.com/waringer/DuxNav/internal/testtemp"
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

// New names may end with a dot or a space, beside the entry without it, and
// Undo takes them back.
func TestNewNamesExact(t *testing.T) {
	for _, kind := range []Kind{Rename, BulkRename, Mkdir, Create} {
		for _, name := range []string{"foo.", "foo ", " foo", "..."} {
			dir := t.TempDir()
			long := `\\?\` + dir + `\`
			t.Cleanup(func() { os.RemoveAll(`\\?\` + dir) })
			for _, n := range []string{"foo", "bar"} {
				if err := os.WriteFile(long+n, []byte(n), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			s := Spec{Kind: kind, Names: []string{name}, Dest: dir}
			if kind == Rename || kind == BulkRename {
				s.Sources = []string{filepath.Join(dir, "bar")}
			}
			q := newQueue(t, Config{})
			i := run(t, q, s)
			noErrors(t, i)
			if _, err := os.Lstat(long + name); err != nil {
				t.Errorf("%v %q: %v", kind, name, err)
			}
			if b, err := os.ReadFile(long + "foo"); err != nil || string(b) != "foo" {
				t.Errorf("%v %q: foo holds %q, %v", kind, name, b, err)
			}
			if kind == Create {
				continue // its undo uses the recycle bin
			}
			undo, ok := UndoSpec(i.Undo)
			if !ok {
				t.Fatalf("%v %q: nothing to undo", kind, name)
			}
			noErrors(t, run(t, q, undo))
			if _, err := os.Lstat(long + name); err == nil {
				t.Errorf("%v %q: still there after Undo", kind, name)
			}
		}
	}
}

// Undo gives back names that end with a dot or a space.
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

// A shortcut to "foo." would point to foo, one in "x." land in x: the job
// refuses them without offering a retry, which could not help, and goes on
// with the other sources.
func TestLinkInexact(t *testing.T) {
	dir := t.TempDir()
	long := `\\?\` + dir + `\`
	t.Cleanup(func() { os.RemoveAll(`\\?\` + dir) })
	for _, n := range []string{"foo", "foo.", "bar", "dst", "x", "x."} {
		if err := os.Mkdir(long+n, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	var got []string
	q := newQueue(t, Config{Link: func(_ context.Context, lnk, target string) error {
		got = append(got, filepath.Base(lnk)+" -> "+filepath.Base(target))
		return nil
	}})
	dot, bar := filepath.Join(dir, "foo."), filepath.Join(dir, "bar")
	want := []string{"bar - Shortcut.lnk -> bar"}
	for _, ask := range []bool{true, false} {
		got = nil
		id := q.Add(Spec{Kind: Link, AskErrors: ask, Sources: []string{dot, bar}, Dest: filepath.Join(dir, "dst")})
		if ask {
			if f := failure(t, q, id); f.CanRetry || f.CanElevate || f.CanDelete || f.Path != dot || !errors.Is(f.Err, winpath.ErrInexact) {
				t.Errorf("failure %+v", f)
			}
			q.Answer(id, SkipError)
		}
		i := wait(t, q, id)
		if !slices.Equal(got, want) || len(i.Results) != 1 || len(i.Undo) != 1 {
			t.Errorf("ask %v: created %q, results %q, undo %v", ask, got, i.Results, i.Undo)
		}
		if len(i.Errors) != 1 || i.Errors[0].Redo != nil || !errors.Is(i.Errors[0].Err, winpath.ErrInexact) {
			t.Errorf("ask %v: errors %v", ask, i.Errors)
		}
	}

	got = nil
	dest := filepath.Join(dir, "x.")
	i := run(t, q, Spec{Kind: Link, Sources: []string{bar, filepath.Join(dir, "foo")}, Dest: dest})
	if len(got) != 0 || len(i.Errors) != 1 || i.Errors[0].Path != dest || i.Errors[0].Redo != nil || !errors.Is(i.Errors[0].Err, winpath.ErrInexact) {
		t.Errorf("in x.: created %q, errors %v", got, i.Errors)
	}
}

// The shell fails with "not found" for a folder with "foo." somewhere in it:
// the job asks to delete the folder permanently, naming that entry. Other
// errors, and folders without such names, can be tried again as ever.
func TestRecycleInexactInside(t *testing.T) {
	notFound := &fs.PathError{Op: "recycle", Err: syscall.ERROR_FILE_NOT_FOUND}
	for _, c := range []struct {
		name, entry string
		err         error
		noBin, ask  bool // DeleteNoBin, AskErrors
		answer      ErrorAction
		inside      bool // the entry is the reason
		left        bool
	}{
		{"delete", `sub\foo.`, notFound, false, true, DeletePermanently, true, false},
		{"skip", `sub\foo `, notFound, false, true, SkipError, true, true},
		{"unasked", `foo.`, notFound, false, false, 0, true, true},
		{"DeleteNoBin", `foo.`, notFound, true, true, 0, true, false},
		{"plain", `foo`, notFound, true, true, SkipError, false, true},
		{"in use", `foo.`, windows.ERROR_SHARING_VIOLATION, true, true, SkipError, false, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Cleanup(func() { os.RemoveAll(`\\?\` + dir) })
			src, bar := filepath.Join(dir, "src"), filepath.Join(dir, "bar")
			if err := os.MkdirAll(filepath.Join(src, "sub"), 0o755); err != nil {
				t.Fatal(err)
			}
			for _, p := range []string{src + `\` + c.entry, bar} {
				if err := os.WriteFile(`\\?\`+p, nil, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			var got []string
			q := newQueue(t, Config{Recycle: func(_ context.Context, ps []string, done func(string, string)) error {
				if slices.Contains(ps, src) {
					return c.err
				}
				got = append(got, ps...)
				for _, p := range ps {
					testtemp.Remove(p)
					done(p, "")
				}
				return nil
			}})
			id := q.Add(Spec{Kind: Recycle, AskErrors: c.ask, DeleteNoBin: c.noBin, Sources: []string{src, bar}})
			if c.answer != 0 {
				f := failure(t, q, id)
				if f.Path != src || f.CanDelete != c.inside || f.CanRetry == c.inside {
					t.Errorf("failure %+v", f)
				}
				var in *InsideError
				if errors.As(f.Err, &in) != c.inside || c.inside && in.Name != c.entry {
					t.Errorf("reason %v", f.Err)
				}
				q.Answer(id, c.answer)
			}
			i := wait(t, q, id)
			if !slices.Equal(got, []string{bar}) {
				t.Errorf("recycled %q", got)
			}
			if exists(src) != c.left || (len(i.Errors) != 0) != c.left || i.FilesDone != i.Files {
				t.Errorf("left %v, errors %v, %d of %d", exists(src), i.Errors, i.FilesDone, i.Files)
			}
		})
	}
}

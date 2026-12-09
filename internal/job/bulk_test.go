package job

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/waringer/DuxNav/internal/vfs/local"
)

// bulkFS counts renames and lets a test fail or watch them.
type bulkFS struct {
	local.FS
	mu    sync.Mutex
	calls []string // "from>to" by base name
	fail  func(from, to string) error
	hook  func(n int) // after the n-th successful rename (1-based)
}

func (f *bulkFS) Rename(from, to string) error {
	if f.fail != nil {
		if err := f.fail(filepath.Base(from), filepath.Base(to)); err != nil {
			return err
		}
	}
	if err := f.FS.Rename(from, to); err != nil {
		return err
	}
	f.mu.Lock()
	f.calls = append(f.calls, filepath.Base(from)+">"+filepath.Base(to))
	n := len(f.calls)
	f.mu.Unlock()
	if f.hook != nil {
		f.hook(n)
	}
	return nil
}

// temps is the number of renames to a temporary name.
func (f *bulkFS) temps() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, c := range f.calls {
		if _, to, _ := strings.Cut(c, ">"); strings.HasPrefix(to, ".duxnav-rename-") {
			n++
		}
	}
	return n
}

// bulkSpec renames the files old (base names in dir) to names.
func bulkSpec(dir string, old, names []string) Spec {
	s := Spec{Kind: BulkRename, Dest: dir, Names: names}
	for _, o := range old {
		s.Sources = append(s.Sources, filepath.Join(dir, o))
	}
	return s
}

// files writes each name with its name as content.
func files(t *testing.T, dir string, names ...string) {
	for _, n := range names {
		write(t, filepath.Join(dir, n), n)
	}
}

func hasErr(i Info, target error) bool {
	for _, e := range i.Errors {
		if errors.Is(e.Err, target) {
			return true
		}
	}
	return false
}

func TestBulkRenameChain(t *testing.T) {
	dir := t.TempDir()
	files(t, dir, "a", "b", "c")
	fsys := &bulkFS{}
	q := newQueue(t, Config{FS: fsys})
	i := run(t, q, bulkSpec(dir, []string{"a", "b", "c"}, []string{"b", "c", "d"}))
	noErrors(t, i)
	if got, want := tree(t, dir), []string{"b=a", "c=b", "d=c"}; !slices.Equal(got, want) {
		t.Fatalf("tree %v, want %v", got, want)
	}
	if n := fsys.temps(); n != 0 {
		t.Errorf("%d temporary names for a chain, want 0 (%v)", n, fsys.calls)
	}
	if len(i.Undo) != 3 || len(i.Results) != 3 || i.FilesDone != 3 {
		t.Errorf("undo %v, results %v, done %d", i.Undo, i.Results, i.FilesDone)
	}
}

func TestBulkRenameRings(t *testing.T) {
	for _, tc := range []struct {
		old, names, want []string
	}{
		{[]string{"a", "b"}, []string{"b", "a"}, []string{"a=b", "b=a"}},
		{[]string{"a", "b", "c"}, []string{"b", "c", "a"}, []string{"a=c", "b=a", "c=b"}},
		// two rings and a chain at once
		{[]string{"a", "b", "c", "d", "e"}, []string{"b", "a", "d", "c", "f"}, []string{"a=b", "b=a", "c=d", "d=c", "f=e"}},
	} {
		dir := t.TempDir()
		files(t, dir, tc.old...)
		fsys := &bulkFS{}
		q := newQueue(t, Config{FS: fsys})
		i := run(t, q, bulkSpec(dir, tc.old, tc.names))
		noErrors(t, i)
		if got := tree(t, dir); !slices.Equal(got, tc.want) {
			t.Fatalf("%v→%v: tree %v, want %v", tc.old, tc.names, got, tc.want)
		}
		rings := 1
		if len(tc.old) == 5 {
			rings = 2
		}
		if n := fsys.temps(); n != rings {
			t.Errorf("%v→%v: %d temporary names, want %d (%v)", tc.old, tc.names, n, rings, fsys.calls)
		}
	}
}

func TestBulkRenameCaseOnly(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("names differing in case are the same entry on Windows only")
	}
	dir := t.TempDir()
	files(t, dir, "a.txt", "b.txt", "c.txt", "d.txt")
	fsys := &bulkFS{}
	q := newQueue(t, Config{FS: fsys})
	// a.txt only changes its case; b and c swap, spelled in upper case,
	// which is a ring only when case is ignored.
	i := run(t, q, bulkSpec(dir, []string{"a.txt", "b.txt", "c.txt"}, []string{"A.txt", "C.txt", "B.txt"}))
	noErrors(t, i)
	if got, want := tree(t, dir), []string{"A.txt=a.txt", "B.txt=c.txt", "C.txt=b.txt", "d.txt=d.txt"}; !slices.Equal(got, want) {
		t.Fatalf("tree %v, want %v", got, want)
	}
	if n := fsys.temps(); n != 1 {
		t.Errorf("%d temporary names, want 1 (%v)", n, fsys.calls)
	}
}

func TestBulkRenameExistingTarget(t *testing.T) {
	dir := t.TempDir()
	files(t, dir, "a", "b", "y")
	q := newQueue(t, Config{FS: &bulkFS{}})
	// y appeared after the preview: b cannot take its name.
	i := run(t, q, bulkSpec(dir, []string{"a", "b"}, []string{"x", "y"}))
	if got, want := tree(t, dir), []string{"a=a", "b=b", "y=y"}; !slices.Equal(got, want) {
		t.Fatalf("tree %v, want %v: not rolled back", got, want)
	}
	if !hasErr(i, os.ErrExist) || !hasErr(i, ErrRolledBack) {
		t.Errorf("errors %v: want the existing target and the rollback note", i.Errors)
	}
	if len(i.Undo) != 0 || len(i.Results) != 0 {
		t.Errorf("undo %v, results %v after a rollback", i.Undo, i.Results)
	}
}

func TestBulkRenameFailInRing(t *testing.T) {
	dir := t.TempDir()
	files(t, dir, "a", "b", "c")
	fsys := &bulkFS{fail: func(from, to string) error {
		if to == "a" && from == "c" {
			return os.ErrPermission
		}
		return nil
	}}
	q := newQueue(t, Config{FS: fsys})
	i := run(t, q, bulkSpec(dir, []string{"a", "b", "c"}, []string{"b", "c", "a"}))
	if got, want := tree(t, dir), []string{"a=a", "b=b", "c=c"}; !slices.Equal(got, want) {
		t.Fatalf("tree %v, want %v (temporary name left?)", got, want)
	}
	if !hasErr(i, os.ErrPermission) || !hasErr(i, ErrRolledBack) {
		t.Errorf("errors %v", i.Errors)
	}
	if len(i.Undo) != 0 {
		t.Errorf("undo %v after a rollback", i.Undo)
	}
}

func TestBulkRenameCancel(t *testing.T) {
	dir := t.TempDir()
	files(t, dir, "a", "b", "c")
	fsys := &bulkFS{}
	q := newQueue(t, Config{FS: fsys})
	var id int
	var once sync.Once
	ready := make(chan struct{})
	fsys.hook = func(n int) {
		if n == 2 {
			once.Do(func() { <-ready; q.Cancel(id) })
		}
	}
	id = q.Add(bulkSpec(dir, []string{"a", "b", "c"}, []string{"x", "y", "z"}))
	close(ready)
	i := wait(t, q, id)
	if got, want := tree(t, dir), []string{"a=a", "b=b", "c=c"}; !slices.Equal(got, want) {
		t.Fatalf("tree %v, want %v: cancel did not roll back", got, want)
	}
	if i.State != Cancelled || len(i.Undo) != 0 || len(i.Errors) != 0 {
		t.Errorf("state %v, undo %v, errors %v", i.State, i.Undo, i.Errors)
	}
}

// TestBulkRenameAskRollBack: asked about an error, SkipError (the button
// "Roll back") keeps the error, marked as asked, and rolls back.
func TestBulkRenameAskRollBack(t *testing.T) {
	dir := t.TempDir()
	files(t, dir, "a", "b", "y")
	q := newQueue(t, Config{FS: &bulkFS{}})
	s := bulkSpec(dir, []string{"a", "b"}, []string{"x", "y"})
	s.AskErrors = true
	id := q.Add(s)
	f := failure(t, q, id)
	if !f.NoSkip || !errors.Is(f.Error.Err, os.ErrExist) {
		t.Fatalf("failure %+v", f)
	}
	q.Answer(id, SkipError)
	i := wait(t, q, id)
	if got, want := tree(t, dir), []string{"a=a", "b=b", "y=y"}; !slices.Equal(got, want) {
		t.Fatalf("tree %v, want %v", got, want)
	}
	if i.State != Done || len(i.Errors) != 2 || !i.Errors[0].Asked || !errors.Is(i.Errors[1].Err, ErrRolledBack) {
		t.Fatalf("state %v, errors %+v", i.State, i.Errors)
	}
}

func TestBulkRenameRollbackError(t *testing.T) {
	dir := t.TempDir()
	files(t, dir, "a", "b", "y")
	fsys := &bulkFS{fail: func(from, to string) error {
		if from == "x" && to == "a" { // the way back
			return os.ErrPermission
		}
		return nil
	}}
	q := newQueue(t, Config{FS: fsys})
	i := run(t, q, bulkSpec(dir, []string{"a", "b"}, []string{"x", "y"}))
	if got, want := tree(t, dir), []string{"b=b", "x=a", "y=y"}; !slices.Equal(got, want) {
		t.Fatalf("tree %v, want %v", got, want)
	}
	if !hasErr(i, os.ErrPermission) || hasErr(i, ErrRolledBack) {
		t.Errorf("errors %v: want the failed restore, no rollback note", i.Errors)
	}
}

func TestBulkRenameTempTaken(t *testing.T) {
	dir := t.TempDir()
	files(t, dir, "a", "b", ".duxnav-rename-1")
	n := 0
	defer func(f func() string) { tempName = f }(tempName)
	tempName = func() string { n++; return ".duxnav-rename-" + string(rune('0'+n)) }
	q := newQueue(t, Config{FS: &bulkFS{}})
	i := run(t, q, bulkSpec(dir, []string{"a", "b"}, []string{"b", "a"}))
	noErrors(t, i)
	if got, want := tree(t, dir), []string{".duxnav-rename-1=.duxnav-rename-1", "a=b", "b=a"}; !slices.Equal(got, want) {
		t.Fatalf("tree %v, want %v", got, want)
	}
	if n != 2 {
		t.Errorf("%d temporary names drawn, want 2", n)
	}
}

func TestBulkRenameUndo(t *testing.T) {
	dir := t.TempDir()
	files(t, dir, "a", "b", "c")
	fsys := &bulkFS{}
	q := newQueue(t, Config{FS: fsys})
	i := run(t, q, bulkSpec(dir, []string{"a", "b", "c"}, []string{"b", "a", "d"}))
	noErrors(t, i)
	s, ok := UndoSpec(i.Undo)
	if !ok {
		t.Fatal("no undo")
	}
	u := run(t, q, s)
	noErrors(t, u)
	if got, want := tree(t, dir), []string{"a=a", "b=b", "c=c"}; !slices.Equal(got, want) {
		t.Fatalf("after undo %v, want %v", got, want)
	}
}

func TestBulkRenameInvalidName(t *testing.T) {
	for _, bad := range []string{"..", "x/y", ""} {
		dir := t.TempDir()
		files(t, dir, "a", "b")
		fsys := &bulkFS{}
		q := newQueue(t, Config{FS: fsys})
		i := run(t, q, bulkSpec(dir, []string{"a", "b"}, []string{"c", bad}))
		if len(i.Errors) == 0 || len(fsys.calls) != 0 {
			t.Errorf("%q: errors %v, renames %v", bad, i.Errors, fsys.calls)
		}
		if got, want := tree(t, dir), []string{"a=a", "b=b"}; !slices.Equal(got, want) {
			t.Errorf("%q: tree %v", bad, got)
		}
	}
}

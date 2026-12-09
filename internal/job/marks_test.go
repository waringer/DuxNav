package job

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs"
)

// roles lists what the paths (relative to root, with /) are to q: s copy
// source, m move source, t target, - nothing; a letter per role.
func roles(q *Queue, root string, paths ...string) string {
	var out []string
	for _, p := range paths {
		r := q.MarkOf(filepath.Join(root, filepath.FromSlash(p)))
		s := ""
		if r&CopySource != 0 {
			s += "s"
		}
		if r&MoveSource != 0 {
			s += "m"
		}
		if r&Target != 0 {
			s += "t"
		}
		if s == "" {
			s = "-"
		}
		out = append(out, s)
	}
	return strings.Join(out, " ")
}

// waitRoles waits for the roles of paths to be want.
func waitRoles(t *testing.T, q *Queue, root, want string, paths ...string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	got := ""
	for time.Now().Before(deadline) {
		if got = roles(q, root, paths...); got == want {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("roles of %v: %q, want %q", paths, got, want)
}

func oneSlot(platform.VolumeKind) int { return 1 }

// TestMarks: a copy marks its tops from the start, while it waits for the
// copies too; a file is done as soon as it is copied, a folder once
// everything below it is; the marks change their sequence number.
func TestMarks(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "a", "f1.txt"), "1")
	write(t, filepath.Join(root, "a", "f2.txt"), "2")
	write(t, filepath.Join(root, "a", "dir", "x.txt"), "x")
	write(t, filepath.Join(root, "a", "dir", "y.txt"), "y")
	os.Mkdir(filepath.Join(root, "b"), 0o755)
	fsys := &gateFS{open: make(chan struct{})}
	q := newQueue(t, Config{FS: fsys, Volume: byTop(root), Slots: oneSlot})
	seq := q.MarksSeq()
	a := func(n string) string { return filepath.Join(root, "a", n) }
	id := q.Add(Spec{Kind: Copy, Sources: []string{a("f1.txt"), a("f2.txt"), a("dir")}, Dest: filepath.Join(root, "b")})
	paths := []string{"a/f1.txt", "b/f1.txt", "a/f2.txt", "b/f2.txt", "a/dir", "b/dir", "a/dir/y.txt", "b/dir/y.txt", "a"}
	waitRoles(t, q, root, "s t s t s t s t -", paths...)
	if q.MarksSeq() == seq || !q.HasMarks() {
		t.Error("MarksSeq unchanged or no marks")
	}
	fsys.open <- struct{}{}
	waitRoles(t, q, root, "- - s t s t s t -", paths...)
	fsys.open <- struct{}{}
	fsys.open <- struct{}{}
	waitRoles(t, q, root, "- - - - s t s t -", paths...) // y.txt is left
	fsys.open <- struct{}{}
	waitRoles(t, q, root, "- - - - - - - - -", paths...)
	noErrors(t, wait(t, q, id))
	if q.HasMarks() {
		t.Error("marks after the end")
	}
}

// TestMarksNames: the target is the name the job really creates: a copy
// next to itself, a conflict resolved with Keep both; staged sources have
// no source.
func TestMarksNames(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "a", "x.txt"), "new")
	write(t, filepath.Join(root, "b", "x.txt"), "old")
	fsys := &gateFS{open: make(chan struct{})}
	q := newQueue(t, Config{FS: fsys, Volume: byTop(root), Slots: oneSlot})
	src := filepath.Join(root, "a", "x.txt")

	id := q.Add(Spec{Kind: Copy, Sources: []string{src}, Dest: filepath.Join(root, "a")})
	waitRoles(t, q, root, "s t", "a/x.txt", "a/x - Copy.txt")
	fsys.open <- struct{}{}
	noErrors(t, wait(t, q, id))

	id = q.Add(Spec{Kind: Copy, Sources: []string{src}, Dest: filepath.Join(root, "b")})
	waitConflict(t, q, id)
	if got := roles(q, root, "b/x.txt", "b/x (2).txt"); got != "t -" {
		t.Fatalf("before the answer: %q", got)
	}
	q.Resolve(id, Resolution{Policy: KeepBoth})
	waitRoles(t, q, root, "- t", "b/x.txt", "b/x (2).txt")
	fsys.open <- struct{}{}
	noErrors(t, wait(t, q, id))

	staged := filepath.Join(root, "s")
	write(t, filepath.Join(staged, "z.txt"), "z")
	id = q.Add(Spec{Kind: Copy, Sources: []string{filepath.Join(staged, "z.txt")}, Dest: filepath.Join(root, "b"), Staged: staged})
	waitRoles(t, q, root, "- t", "s/z.txt", "b/z.txt")
	fsys.open <- struct{}{}
	noErrors(t, wait(t, q, id))
}

// TestMarksCancelAndRename: a cancelled job has no marks at once, before it
// ends; a move by renaming leaves none.
func TestMarksCancelAndRename(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "a", "x.txt"), "x")
	os.Mkdir(filepath.Join(root, "b"), 0o755)
	fsys := &gateFS{open: make(chan struct{})}
	q := newQueue(t, Config{FS: fsys, Volume: byTop(root), Slots: oneSlot})
	id := q.Add(Spec{Kind: Copy, Sources: []string{filepath.Join(root, "a", "x.txt")}, Dest: filepath.Join(root, "b")})
	waitRoles(t, q, root, "s t", "a/x.txt", "b/x.txt")
	seq := q.MarksSeq()
	q.Cancel(id)
	if got := roles(q, root, "a/x.txt", "b/x.txt"); got != "- -" || q.MarksSeq() == seq {
		t.Fatalf("cancelled: %q, sequence changed %v", got, q.MarksSeq() != seq)
	}
	wait(t, q, id)

	q2 := newQueue(t, Config{FS: fsys, Volume: sameVolume})
	id = q2.Add(Spec{Kind: Move, Sources: []string{filepath.Join(root, "a", "x.txt")}, Dest: filepath.Join(root, "b")})
	noErrors(t, wait(t, q2, id))
	if j := q2.find(id); len(j.marks.tops) != 0 {
		t.Fatal("a rename left its top")
	}
}

// TestMarksInFolders: in a folder that is moved, only what is still to do
// is marked, on both sides; a file that is only in the target folder is
// not; a folder is done with its contents.
func TestMarksInFolders(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "a", "d", "sub", "z.txt"), "z")
	write(t, filepath.Join(root, "a", "d", "x.txt"), "new")
	write(t, filepath.Join(root, "b", "d", "x.txt"), "old")
	write(t, filepath.Join(root, "b", "d", "only.txt"), "o")
	fsys := &gateFS{open: make(chan struct{})}
	q := newQueue(t, Config{FS: fsys, Volume: byTop(root), Slots: oneSlot})
	id := q.Add(Spec{Kind: Move, Sources: []string{filepath.Join(root, "a", "d")}, Dest: filepath.Join(root, "b"), Policy: Overwrite})
	paths := []string{"a/d/x.txt", "b/d/x.txt", "b/d/only.txt", "a/d/sub", "b/d/sub", "a/d/sub/z.txt", "b/d/sub/z.txt", "b/d"}
	waitRoles(t, q, root, "m t - m t m t t", paths...)
	fsys.open <- struct{}{} // sub/z.txt comes first
	waitRoles(t, q, root, "m t - - - - - t", paths...)
	fsys.open <- struct{}{}
	waitRoles(t, q, root, "- - - - - - - -", paths...)
	noErrors(t, wait(t, q, id))
}

// stallFS holds listing folder list until listOpen is closed, and creating
// a folder named "e" until a value on mkdirOpen (reported on mkdirs).
type stallFS struct {
	*gateFS
	list      string
	listOpen  chan struct{}
	mkdirOpen chan struct{}
	mkdirs    chan string
}

func (f *stallFS) List(ctx context.Context, dir string, out func([]vfs.Entry)) error {
	if f.listOpen != nil && samePath(dir, f.list) {
		<-f.listOpen
	}
	return f.gateFS.List(ctx, dir, out)
}

func (f *stallFS) Mkdir(path string) error {
	if f.mkdirOpen != nil && filepath.Base(path) == "e" {
		f.mkdirs <- path
		<-f.mkdirOpen
	}
	return f.gateFS.Mkdir(path)
}

// TestMarksNotListed: a source folder the scan has not listed yet is
// pending as a whole; the same target folder shows nothing in it yet.
func TestMarksNotListed(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "a", "d", "sub", "z.txt"), "z")
	os.Mkdir(filepath.Join(root, "b"), 0o755)
	fsys := &stallFS{gateFS: &gateFS{open: make(chan struct{})}, list: filepath.Join(root, "a", "d", "sub"), listOpen: make(chan struct{})}
	q := newQueue(t, Config{FS: fsys, Volume: byTop(root), Slots: oneSlot})
	id := q.Add(Spec{Kind: Copy, Sources: []string{filepath.Join(root, "a", "d")}, Dest: filepath.Join(root, "b")})
	waitRoles(t, q, root, "s t s -", "a/d/sub", "b/d/sub", "a/d/sub/z.txt", "b/d/sub/z.txt")
	close(fsys.listOpen)
	waitRoles(t, q, root, "s t", "a/d/sub/z.txt", "b/d/sub/z.txt")
	close(fsys.open)
	noErrors(t, wait(t, q, id))
}

// TestMarksKeepBothInFolder: Keep both below a top marks the new name, no
// longer the existing one.
func TestMarksKeepBothInFolder(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "a", "d", "x.txt"), "new")
	write(t, filepath.Join(root, "b", "d", "x.txt"), "old")
	fsys := &gateFS{open: make(chan struct{})}
	q := newQueue(t, Config{FS: fsys, Volume: byTop(root), Slots: oneSlot})
	id := q.Add(Spec{Kind: Copy, Sources: []string{filepath.Join(root, "a", "d")}, Dest: filepath.Join(root, "b")})
	waitConflict(t, q, id)
	if got := roles(q, root, "b/d/x.txt", "b/d/x (2).txt"); got != "t -" {
		t.Fatalf("before the answer: %q", got)
	}
	q.Resolve(id, Resolution{Policy: KeepBoth})
	waitRoles(t, q, root, "- t s", "b/d/x.txt", "b/d/x (2).txt", "a/d/x.txt")
	close(fsys.open)
	noErrors(t, wait(t, q, id))
}

// pending lists Pending(dir) sorted, a folder with "/", a file with ":size".
func pending(q *Queue, dir string) string {
	var out []string
	for _, e := range q.Pending(dir) {
		if e.IsDir() {
			out = append(out, e.Name+"/")
		} else {
			out = append(out, fmt.Sprintf("%s:%d", e.Name, e.Size))
		}
	}
	slices.Sort(out)
	return strings.Join(out, " ")
}

// waitPending waits for Pending(dir) to be want.
func waitPending(t *testing.T, q *Queue, dir, want string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	got := ""
	for time.Now().Before(deadline) {
		if got = pending(q, dir); got == want {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("pending in %s: %q, want %q", dir, got, want)
}

// TestMarksPending: Pending lists the entries still to create directly in a
// folder, with their names as in the source (or after Keep both) and their
// sizes; nothing in a target folder not listed yet.
func TestMarksPending(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "a", "D", "X.txt"), "xx")
	write(t, filepath.Join(root, "a", "D", "y", "z.txt"), "z")
	os.Mkdir(filepath.Join(root, "b"), 0o755)
	b := func(p string) string { return filepath.Join(root, "b", filepath.FromSlash(p)) }
	fsys := &stallFS{gateFS: &gateFS{open: make(chan struct{})}, list: filepath.Join(root, "a", "D", "y"), listOpen: make(chan struct{})}
	q := newQueue(t, Config{FS: fsys, Volume: byTop(root), Slots: oneSlot})
	id := q.Add(Spec{Kind: Copy, Sources: []string{filepath.Join(root, "a", "D")}, Dest: b("")})
	waitPending(t, q, b(""), "D/")
	waitPending(t, q, b("D"), "X.txt:2 y/")
	if got := pending(q, b("D/y")); got != "" {
		t.Errorf("in the folder not listed yet: %q", got)
	}
	close(fsys.listOpen)
	waitPending(t, q, b("D/y"), "z.txt:1")
	fsys.open <- struct{}{}
	fsys.open <- struct{}{}
	noErrors(t, wait(t, q, id))
	if got := pending(q, b("")) + pending(q, b("D")); got != "" {
		t.Errorf("after the end: %q", got)
	}

	// Keep both in a folder: the new name.
	write(t, filepath.Join(root, "c", "D", "X.txt"), "new")
	id = q.Add(Spec{Kind: Copy, Sources: []string{filepath.Join(root, "c", "D")}, Dest: b("")})
	waitConflict(t, q, id)
	if got := pending(q, b("D")); got != "X.txt:3" {
		t.Errorf("before the answer: %q", got)
	}
	q.Resolve(id, Resolution{Policy: KeepBoth})
	waitPending(t, q, b("D"), "X (2).txt:3")
	fsys.open <- struct{}{}
	noErrors(t, wait(t, q, id))

	// A copy next to itself: the name it gets.
	id = q.Add(Spec{Kind: Copy, Sources: []string{b("D/X.txt")}, Dest: b("D")})
	waitPending(t, q, b("D"), "X - Copy.txt:2")
	fsys.open <- struct{}{}
	noErrors(t, wait(t, q, id))

	q.Add(Spec{Kind: Delete, Sources: []string{b("D")}})
	if got := pending(q, b("")); got != "" {
		t.Errorf("a delete: %q", got)
	}
}

// TestMarksFolderMade: an empty folder, at the top or below, is done only
// once its target exists (a file still to copy keeps the job running); a
// delete marks nothing.
func TestMarksFolderMade(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "a", "e"), 0o755)
	os.MkdirAll(filepath.Join(root, "a", "d", "e"), 0o755)
	write(t, filepath.Join(root, "a", "f.txt"), "f")
	os.Mkdir(filepath.Join(root, "b"), 0o755)
	fsys := &stallFS{gateFS: &gateFS{open: make(chan struct{})}, mkdirOpen: make(chan struct{}), mkdirs: make(chan string, 1)}
	q := newQueue(t, Config{FS: fsys, Volume: byTop(root), Slots: oneSlot})
	a := func(n string) string { return filepath.Join(root, "a", n) }
	id := q.Add(Spec{Kind: Copy, Sources: []string{a("e"), a("d"), a("f.txt")}, Dest: filepath.Join(root, "b")})
	paths := []string{"a/e", "b/e", "a/d", "a/d/e", "b/d/e", "a/f.txt"}
	<-fsys.mkdirs                     // b/e
	time.Sleep(20 * time.Millisecond) // the scan has listed the empty folders
	if got := roles(q, root, paths...); got != "s t s s t s" {
		t.Fatalf("before mkdir b/e: %q", got)
	}
	fsys.mkdirOpen <- struct{}{}
	<-fsys.mkdirs // b/d/e
	if got := roles(q, root, paths...); got != "- - s s t s" {
		t.Fatalf("before mkdir b/d/e: %q", got)
	}
	fsys.mkdirOpen <- struct{}{}
	waitRoles(t, q, root, "- - - - - s", paths...)
	close(fsys.open)
	noErrors(t, wait(t, q, id))

	write(t, filepath.Join(root, "c", "d", "f.txt"), "f")
	noErrors(t, run(t, q, Spec{Kind: Delete, Sources: []string{filepath.Join(root, "c")}}))
	if q.HasMarks() {
		t.Error("a delete has marks")
	}
}

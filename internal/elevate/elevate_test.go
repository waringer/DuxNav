package elevate

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// testRoot is the root the test paths lie in (tp), leased by pair.
var testRoot = map[bool]string{true: `C:\`, false: "/"}[windowsPaths]

// tp returns the test path name: in testRoot.
func tp(name string) string { return testRoot + name }

// asNamed takes every path as it is: the test paths need not exist, and
// those of a server are not looked for.
func asNamed(p string) (string, error) {
	n, _ := normalize(p)
	return n, nil
}

// testAccount is the account pair serves.
const testAccount = "S-1-5-32-546"

// pair connects a client to Serve(fsys) over an in-memory pipe and returns
// a lease on testRoot and the temp folder.
func pair(t *testing.T, fsys FS) *Lease {
	t.Helper()
	a, b := net.Pipe()
	served := make(chan struct{})
	go func() {
		defer close(served)
		serve(b, fsys, testAccount, asNamed, nil)
		b.Close()
	}()
	c := NewClient(a)
	t.Cleanup(func() {
		c.Close()
		<-served
	})
	l, err := c.Lease(FixRoots(nil, []string{testRoot, os.TempDir()}))
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestRoundTrip(t *testing.T) {
	dir := t.TempDir()
	for i := range 3 {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("f%d.txt", i)), []byte("abc"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	c := pair(t, local.FS{Batch: 1}) // one entry per batch: several parts
	e, err := c.Stat(dir, "f1.txt")
	if err != nil || e.Name != "f1.txt" || e.Size != 3 {
		t.Fatalf("Stat = %+v, %v", e, err)
	}
	var names []string
	if err := c.List(context.Background(), dir, func(b []vfs.Entry) {
		for _, e := range b {
			names = append(names, e.Name)
		}
	}); err != nil {
		t.Fatal(err)
	}
	sort.Strings(names)
	if fmt.Sprint(names) != "[f0.txt f1.txt f2.txt]" {
		t.Fatalf("List = %v", names)
	}
	if err := c.Remove(filepath.Join(dir, "f0.txt")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "f0.txt")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("f0.txt still there: %v", err)
	}
}

// errFS fails every call with err.
type errFS struct {
	local.FS
	err error
}

func (f errFS) Remove(string) error      { return f.err }
func (f errFS) RemoveExact(string) error { return f.err }

func TestErrorIdentity(t *testing.T) {
	dir := t.TempDir()
	c := pair(t, local.FS{})
	_, err := c.Stat(dir, "missing")
	var pe *fs.PathError
	if !errors.Is(err, fs.ErrNotExist) || !errors.As(err, &pe) {
		t.Fatalf("Stat missing = %v (%T), want ErrNotExist as PathError", err, err)
	}
	for _, want := range []error{fs.ErrPermission, fs.ErrExist, vfs.ErrCrossVolume, errors.ErrUnsupported} {
		c := pair(t, errFS{err: &fs.PathError{Op: "remove", Path: tp("x"), Err: want}})
		err := c.Remove(tp("x"))
		if !errors.Is(err, want) {
			t.Errorf("Remove = %v, want %v", err, want)
		}
	}
	noPlace := fmt.Errorf("%w (odd)", platform.ErrNoPlace)
	c = pair(t, errFS{err: &fs.PathError{Op: "remove", Path: tp("x"), Err: noPlace}})
	if err := c.Remove(tp("x")); !errors.Is(err, platform.ErrNoPlace) || !errors.As(err, &pe) || pe.Path != tp("x") || pe.Err.Error() != noPlace.Error() {
		t.Errorf("Remove = %v, want %v with the path", err, noPlace)
	}
	c = pair(t, errFS{err: errors.New("odd")})
	if err := c.Remove(tp("x")); err == nil || err.Error() != "odd" {
		t.Errorf("Remove = %v, want odd", err)
	}
}

// blockFS lists until its context is cancelled.
type blockFS struct {
	local.FS
	started chan struct{}
}

func (f blockFS) ListChecked(ctx context.Context, dir string, _ func(string) error, out func([]vfs.Entry)) error {
	close(f.started)
	<-ctx.Done()
	return ctx.Err()
}

func TestCancel(t *testing.T) {
	f := blockFS{started: make(chan struct{})}
	c := pair(t, f)
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		<-f.started
		cancel()
	}()
	done := make(chan error, 1)
	go func() { done <- c.List(ctx, testRoot, func([]vfs.Entry) {}) }()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("List = %v, want Canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the cancel did not reach the server")
	}
}

// slowStatFS answers Stat after a delay that depends on the name.
type slowStatFS struct{ local.FS }

func (slowStatFS) Stat(dir, name string) (vfs.Entry, error) {
	time.Sleep(time.Duration(len(name)) * 5 * time.Millisecond)
	return vfs.Entry{Name: name}, nil
}

func TestParallel(t *testing.T) {
	c := pair(t, slowStatFS{})
	var wg sync.WaitGroup
	errs := make(chan error, 20)
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			name := fmt.Sprintf("%0*d", 20-i, i) // later ones answer sooner
			e, err := c.Stat(tp("d"), name)
			if err != nil || e.Name != name {
				errs <- fmt.Errorf("Stat %s = %q, %v", name, e.Name, err)
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

func TestGone(t *testing.T) {
	a, b := net.Pipe()
	c := NewClient(a)
	b.Close()
	<-c.Done()
	if _, err := c.Lease(FixRoots(nil, []string{testRoot})); !errors.Is(err, ErrGone) {
		t.Fatalf("Lease after the end = %v, want ErrGone", err)
	}
	if err := (&Lease{c: c}).Remove(tp("x")); !errors.Is(err, ErrGone) {
		t.Fatalf("Remove after the end = %v, want ErrGone", err)
	}
}

// recordFS records the writer calls it gets.
type recordFS struct {
	local.FS
	mu    sync.Mutex
	calls []string
}

func (f *recordFS) add(s string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, s)
	return nil
}

func (f *recordFS) Mkdir(p string) error            { return f.add("mkdir " + p) }
func (f *recordFS) Rename(a, b string) error        { return f.add("rename " + a + " " + b) }
func (f *recordFS) RenameReplace(a, b string) error { return f.add("replace " + a + " " + b) }
func (f *recordFS) CopyDirLink(a, b string) error   { return f.add("link " + a + " " + b) }
func (f *recordFS) CopyMeta(a, b string) error      { return f.add("meta " + a + " " + b) }
func (f *recordFS) HardLink(a, b string) error      { return f.add("hardlink " + a + " " + b) }
func (f *recordFS) Symlink(a, b string, dir bool) error {
	return f.add(fmt.Sprintf("symlink %s %s %v", a, b, dir))
}
func (f *recordFS) Flush(p string) error       { return f.add("flush " + p) }
func (f *recordFS) Junction(a, b string) error { return f.add("junction " + a + " " + b) }
func (f *recordFS) Create(p string, data []byte) error {
	return f.add("create " + p + " " + string(data))
}

func TestWriterCalls(t *testing.T) {
	f := &recordFS{}
	c := pair(t, f)
	for _, err := range []error{
		c.Mkdir(tp("a")), c.Rename(tp("a"), tp("b")), c.RenameReplace(tp("c"), tp("d")),
		c.CopyDirLink(tp("e"), tp("f")), c.CopyMeta(tp("g"), tp("h")), c.Create(tp("i"), []byte("data")), c.HardLink(tp("j"), tp("k")), c.Symlink("l", tp("m"), true), c.Junction("n", tp("o")),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	want := strings.NewReplacer("A", tp("a"), "B", tp("b"), "C", tp("c"), "D", tp("d"), "E", tp("e"), "F", tp("f"), "G", tp("g"), "H", tp("h"), "I", tp("i"), "J", tp("j"), "K", tp("k"), "M", tp("m"), "O", tp("o")).
		Replace("[mkdir A rename A B replace C D link E F meta G H create I data hardlink J K symlink l M true junction n O]")
	if got := fmt.Sprint(f.calls); got != want {
		t.Fatalf("calls %s, want %s", got, want)
	}
}

func TestCopyFile(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "a.bin"), filepath.Join(dir, "b.bin")
	data := make([]byte, 3<<20)
	for i := range data {
		data[i] = byte(i)
	}
	if err := os.WriteFile(src, data, 0o644); err != nil {
		t.Fatal(err)
	}
	old := progressEvery
	progressEvery = 0
	defer func() { progressEvery = old }()
	c := pair(t, local.FS{})
	var last int64
	if err := c.CopyFile(context.Background(), src, dst, false, func(done, total int64) { last = done }); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dst)
	if err != nil || len(got) != len(data) || got[12345] != data[12345] {
		t.Fatalf("copy: %d bytes, %v", len(got), err)
	}
	if last == 0 {
		t.Error("no progress")
	}
	// Onto an existing file without overwrite: a conflict.
	err = c.CopyFile(context.Background(), src, dst, false, nil)
	if !errors.Is(err, fs.ErrExist) {
		t.Fatalf("copy onto an existing file = %v, want ErrExist", err)
	}
}

// linkErrFS fails CopyFile with a LinkError.
type linkErrFS struct{ local.FS }

func (linkErrFS) CopyFile(ctx context.Context, src, dst string, ow bool, pr func(int64, int64)) error {
	return &os.LinkError{Op: "copy", Old: src, New: dst, Err: fs.ErrPermission}
}

func TestLinkErrorIdentity(t *testing.T) {
	c := pair(t, linkErrFS{})
	err := c.CopyFile(context.Background(), tp("a"), tp("b"), false, nil)
	var le *os.LinkError
	if !errors.Is(err, fs.ErrPermission) || !errors.As(err, &le) || le.Old != tp("a") || le.New != tp("b") {
		t.Fatalf("CopyFile = %v (%T), want a LinkError with ErrPermission", err, err)
	}
}

// stepFS copies in steps, reporting progress after each and counting them.
type stepFS struct {
	local.FS
	steps atomic.Int32
}

func (f *stepFS) CopyFile(ctx context.Context, src, dst string, ow bool, pr func(int64, int64)) error {
	for i := range 5 {
		f.steps.Add(1)
		pr(int64(i+1), 5)
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	return nil
}

func TestCopyFilePause(t *testing.T) {
	old := progressEvery
	progressEvery = 0
	defer func() { progressEvery = old }()
	f := &stepFS{}
	c := pair(t, f)
	hold := make(chan struct{})
	first := make(chan struct{})
	var calls int
	done := make(chan error, 1)
	go func() {
		done <- c.CopyFile(context.Background(), tp("a"), tp("b"), false, func(d, t int64) {
			calls++
			if calls == 1 {
				close(first)
				<-hold // paused
			}
		})
	}()
	<-first
	time.Sleep(200 * time.Millisecond)
	if n := f.steps.Load(); n != 1 {
		t.Fatalf("the helper copied on while paused: %d steps", n)
	}
	close(hold)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if n := f.steps.Load(); n != 5 || calls != 5 {
		t.Fatalf("%d steps, %d progress calls; want 5, 5", n, calls)
	}
}

func TestCopyFileCancelWhilePaused(t *testing.T) {
	old := progressEvery
	progressEvery = 0
	defer func() { progressEvery = old }()
	f := &stepFS{}
	c := pair(t, f)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- c.CopyFile(ctx, tp("a"), tp("b"), false, func(d, t int64) {
			cancel()     // Skip while paused:
			<-ctx.Done() // the job's pause gate returns on the file's context
		})
	}()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("CopyFile = %v, want Canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the copy did not stop")
	}
	if n := f.steps.Load(); n != 1 {
		t.Errorf("%d steps after the cancel, want 1", n)
	}
}

// TestLink: the contents of a shortcut are made on this side, the helper only
// writes the new file.
func TestLink(t *testing.T) {
	was := linkData
	t.Cleanup(func() { linkData = was })
	dir := t.TempDir()
	lnk := filepath.Join(dir, "a.lnk")
	linkData = func(_ context.Context, l, target string) ([]byte, error) { return []byte(l + " -> " + target), nil }
	c := pair(t, local.FS{})
	if err := c.Link(t.Context(), lnk, "target"); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(lnk); err != nil || string(b) != lnk+" -> target" {
		t.Fatalf("%q, %v", b, err)
	}
	if err := c.Link(t.Context(), lnk, "other"); !errors.Is(err, fs.ErrExist) {
		t.Errorf("over a file: %v, want ErrExist", err)
	}
	if b, _ := os.ReadFile(lnk); string(b) != lnk+" -> target" {
		t.Errorf("the file was replaced: %q", b)
	}
	bad := errors.New("bad")
	linkData = func(context.Context, string, string) ([]byte, error) { return nil, bad }
	if err := c.Link(t.Context(), filepath.Join(dir, "b.lnk"), "target"); err != bad {
		t.Errorf("%v, want %v", err, bad)
	}
	if _, err := os.Lstat(filepath.Join(dir, "b.lnk")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a file without contents: %v", err)
	}
}

// recycleFS recycles by reporting each path as moved to bin\<name>; "no"
// declines, "block" waits for the cancel.
type recycleFS struct {
	local.FS
	owner chan uintptr
}

func (f recycleFS) Recycle(ctx context.Context, paths []string, owner uintptr, done func(orig, bin string)) error {
	f.owner <- owner
	for _, p := range paths {
		p = strings.TrimPrefix(p, testRoot)
		switch p {
		case "no":
			return fmt.Errorf("shell: %w", ErrDeclined)
		case "nobin":
			return fmt.Errorf("shell: %w", ErrNoBin)
		case "another":
			return &fs.PathError{Op: "recycle", Path: tp(p), Err: platform.ErrOtherEntry}
		case "block":
			<-ctx.Done()
			return ctx.Err()
		}
		done(p, `bin\`+p)
	}
	return nil
}

func TestRecycle(t *testing.T) {
	f := recycleFS{owner: make(chan uintptr, 5)}
	c := pair(t, f)
	var got []string
	err := c.Recycle(context.Background(), []string{tp("a"), tp("b")}, 42, func(orig, bin string) { got = append(got, orig+">"+bin) })
	if err != nil || fmt.Sprint(got) != `[a>bin\a b>bin\b]` {
		t.Fatalf("Recycle = %v, done %v", err, got)
	}
	if o := <-f.owner; o != 42 {
		t.Errorf("owner %d, want 42", o)
	}
	if err := c.Recycle(context.Background(), []string{tp("no")}, 0, nil); !errors.Is(err, ErrDeclined) {
		t.Errorf("declined: Recycle = %v, want ErrDeclined", err)
	}
	<-f.owner
	var pe *fs.PathError
	if err := c.Recycle(context.Background(), []string{tp("another")}, 0, nil); !errors.Is(err, platform.ErrOtherEntry) || !errors.As(err, &pe) || pe.Path != tp("another") {
		t.Errorf("another entry: Recycle = %v, want ErrOtherEntry with the path", err)
	}
	if err := c.Recycle(context.Background(), []string{tp("nobin")}, 0, nil); !errors.Is(err, ErrNoBin) {
		t.Errorf("no recycle bin: Recycle = %v, want ErrNoBin", err)
	}
	<-f.owner
	ctx, cancel := context.WithCancel(context.Background())
	go func() { <-f.owner; cancel() }()
	if err := c.Recycle(ctx, []string{tp("block")}, 0, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: Recycle = %v, want Canceled", err)
	}
	// A helper whose file system has no recycle bin.
	c = pair(t, local.FS{})
	if err := c.Recycle(context.Background(), []string{tp("a")}, 0, nil); !errors.Is(err, errors.ErrUnsupported) {
		t.Fatalf("Recycle = %v, want ErrUnsupported", err)
	}
}

// aclFS records the paths of InheritACL.
type aclFS struct {
	local.FS
	got chan string
}

func (f aclFS) InheritACL(path string) error {
	f.got <- path
	return nil
}

func TestInheritACL(t *testing.T) {
	f := aclFS{got: make(chan string, 1)}
	c := pair(t, f)
	if err := c.InheritACL(tp("a")); err != nil {
		t.Fatal(err)
	}
	if got := <-f.got; got != tp("a") {
		t.Fatalf("InheritACL(%s)", got)
	}
	// A helper whose file system cannot.
	c = pair(t, struct{ FS }{local.FS{}})
	if err := c.InheritACL(tp("a")); !errors.Is(err, errors.ErrUnsupported) {
		t.Fatalf("InheritACL = %v, want ErrUnsupported", err)
	}
}

// rightsFS records CreateWithACL.
type rightsFS struct {
	local.FS
	got  *[2]string
	made bool
}

func (f rightsFS) CreateWithACL(path, model string) (bool, error) {
	*f.got = [2]string{path, model}
	return f.made, nil
}

func TestCreateWithACL(t *testing.T) {
	for _, made := range []bool{true, false} {
		var got [2]string
		c := pair(t, rightsFS{got: &got, made: made})
		if m, err := c.CreateWithACL(tp("a"), tp("b")); m != made || err != nil {
			t.Errorf("CreateWithACL = %v, %v, want %v", m, err, made)
		}
		if want := [2]string{tp("a"), tp("b")}; got != want {
			t.Errorf("called with %v, want %v", got, want)
		}
	}
	// A helper whose file system knows no rights has none to keep.
	c := pair(t, struct{ FS }{local.FS{}})
	if m, err := c.CreateWithACL(tp("a"), tp("b")); m || err != nil {
		t.Errorf("without rights: %v, %v", m, err)
	}
}

// sameFS answers SameFile and records the call.
type sameFS struct {
	local.FS
	got  *string
	same bool
	err  error
}

func (f sameFS) SameFile(src, dst string, link bool) (bool, error) {
	*f.got = fmt.Sprint(src, dst, link)
	return f.same, f.err
}

func TestSameFile(t *testing.T) {
	for _, f := range []sameFS{{same: true}, {}, {err: os.ErrPermission}} {
		for _, link := range []bool{true, false} {
			var got string
			f.got = &got
			same, err := pair(t, f).SameFile(tp("a"), tp("b"), link)
			if same != f.same || !errors.Is(err, f.err) || (err == nil) != (f.err == nil) {
				t.Errorf("SameFile = %v, %v, want %v, %v", same, err, f.same, f.err)
			}
			if want := fmt.Sprint(tp("a"), tp("b"), link); got != want {
				t.Errorf("called with %s, want %s", got, want)
			}
		}
	}
	// A helper whose file system cannot tell says so.
	if same, err := pair(t, struct{ FS }{local.FS{}}).SameFile(tp("a"), tp("b"), false); same || !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("without SameFiler: %v, %v", same, err)
	}
}

// grantFS records GrantRead and SetUserRights.
type grantFS struct {
	local.FS
	got *[]string
}

func (f grantFS) GrantRead(dir platform.Folder, sid string) (string, string, error) {
	*f.got = append(*f.got, "grant", dir.Path, dir.ID, sid)
	return "before", "after", nil
}

func (f grantFS) UserRights(dir platform.Folder, sid string) (string, error) {
	*f.got = append(*f.got, "rights", dir.Path, dir.ID, sid)
	return "now", nil
}

func (f grantFS) SetUserRights(dir platform.Folder, sid, rights string) error {
	*f.got = append(*f.got, "set", dir.Path, dir.ID, sid, rights)
	return nil
}

func TestGrantRead(t *testing.T) {
	var got []string
	c := pair(t, grantFS{got: &got})
	dir := platform.Folder{Path: tp("a"), ID: "id"}
	if b, a, err := c.GrantRead(dir, testAccount); b != "before" || a != "after" || err != nil {
		t.Errorf("GrantRead = %q, %q, %v", b, a, err)
	}
	if err := c.SetUserRights(dir, testAccount, "r"); err != nil {
		t.Error(err)
	}
	if r, err := c.UserRights(dir, testAccount); r != "now" || err != nil {
		t.Errorf("UserRights = %q, %v", r, err)
	}
	if want := []string{"grant", dir.Path, "id", testAccount, "set", dir.Path, "id", testAccount, "r", "rights", dir.Path, "id", testAccount}; !slices.Equal(got, want) {
		t.Errorf("called %v, want %v", got, want)
	}
	c = pair(t, struct{ FS }{local.FS{}})
	if _, _, err := c.GrantRead(dir, testAccount); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("GrantRead = %v, want ErrUnsupported", err)
	}
	if err := c.SetUserRights(dir, testAccount, ""); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("SetUserRights = %v, want ErrUnsupported", err)
	}
	if _, err := c.UserRights(dir, testAccount); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("UserRights = %v, want ErrUnsupported", err)
	}
}

// The helper handles the rights of the one account only, before it asks the
// file system, and of none if it does not know the account.
func TestGrantOtherAccount(t *testing.T) {
	refused := func(l *Lease, sid string) {
		t.Helper()
		dir := platform.Folder{Path: tp("a")}
		_, _, grant := l.GrantRead(dir, sid)
		_, rights := l.UserRights(dir, sid)
		for name, err := range map[string]error{"GrantRead": grant, "UserRights": rights, "SetUserRights": l.SetUserRights(dir, sid, "")} {
			if err == nil || !strings.Contains(err.Error(), errAccount.Error()) {
				t.Errorf("%s for %q = %v, want %v", name, sid, err, errAccount)
			}
		}
	}
	var got []string
	l := pair(t, grantFS{got: &got})
	for _, sid := range []string{"S-1-1-0", "WD", "S-1-5-32-545", "BG", "", testAccount + "0"} {
		refused(l, sid)
	}
	a, b := net.Pipe()
	go serve(b, grantFS{got: &got}, "", asNamed, nil)
	c := NewClient(a)
	defer c.Close()
	l, err := c.Lease(fixRoots(nil, []string{testRoot}, asNamed))
	if err != nil {
		t.Fatal(err)
	}
	refused(l, "")
	refused(l, testAccount)
	if len(got) > 0 {
		t.Errorf("called %v", got)
	}
}

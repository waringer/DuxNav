package elevate

import (
	"context"
	"sync/atomic"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs"

	"errors"
	"testing"
)

func TestHelperRejectsDevicePaths(t *testing.T) {
	if !windowsPaths {
		t.Skip("Windows paths")
	}
	f := &recordFS{}
	c := pair(t, f)
	for _, p := range []string{
		`\\.\PhysicalDrive0`, `\\.\C:\x`, `\\?\GLOBALROOT\Device\HarddiskVolume1\x`,
		`\\?\Volume{01234567-89ab-cdef-0123-456789abcdef}\x`, `\??\C:\x`,
		`rel\x`, `C:x`, `\x`, `C:\a\..\b`, `C:\a\...\b`, `\\srv`, `\\srv\..\x`, "C:\\a\x00b",
		`C:\a:stream`, `C:\a:s\b`, `\\?\C:\a::$DATA`, `\\srv\sh\a:s`,
	} {
		if err := c.Mkdir(p); !errors.Is(err, ErrDevicePath) {
			t.Errorf("Mkdir(%q) = %v, want ErrDevicePath", p, err)
		}
	}
	if len(f.calls) != 0 {
		t.Fatalf("refused paths reached the file system: %v", f.calls)
	}
	// The forms a job uses; the lease covers them all.
	l, err := c.c.Lease(FixRoots(nil, []string{`C:\`, `\\srv\sh`}))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{`C:\a`, `c:/a/b`, `\\?\C:\a`, `\\srv\sh\a`, `\\?\UNC\srv\sh\a`, `\\SRV\SH`, `C:\a.\b.`} {
		if err := l.Mkdir(p); err != nil {
			t.Errorf("Mkdir(%q) = %v", p, err)
		}
	}
	// Roots of a refused form give no lease.
	if _, err := c.c.Lease(FixRoots(nil, []string{`\\.\PhysicalDrive0`})); !errors.Is(err, ErrDevicePath) {
		t.Errorf("Lease on a device = %v, want ErrDevicePath", err)
	}
	if _, err := c.c.Lease(Roots{}); !errors.Is(err, ErrOutsideJob) {
		t.Errorf("Lease without folders = %v, want ErrOutsideJob", err)
	}
}

func TestHelperBindsPaths(t *testing.T) {
	f := &recordFS{}
	c := pair(t, f)
	l, err := c.c.Lease(FixRoots(nil, []string{tp("job")}))
	if err != nil {
		t.Fatal(err)
	}
	ok := func(name string, err error) {
		t.Helper()
		if err != nil {
			t.Errorf("%s = %v", name, err)
		}
	}
	outside := func(name string, err error) {
		t.Helper()
		if !errors.Is(err, ErrOutsideJob) {
			t.Errorf("%s = %v, want ErrOutsideJob", name, err)
		}
	}
	ok("Mkdir in the job", l.Mkdir(tp("job")+sepOf()+"x"))
	ok("Mkdir of the root", l.Mkdir(tp("job")))
	outside("Mkdir outside", l.Mkdir(tp("other")+sepOf()+"x"))
	outside("Mkdir of a name that starts like the root", l.Mkdir(tp("jobs")))
	outside("Rename out of the job", l.Rename(tp("job")+sepOf()+"x", tp("other")+sepOf()+"x"))
	outside("Rename into the job", l.Rename(tp("other")+sepOf()+"x", tp("job")+sepOf()+"x"))
	outside("HardLink to a file outside", l.HardLink(tp("other")+sepOf()+"x", tp("job")+sepOf()+"x"))
	for _, p := range [][2]string{{"job", "other"}, {"other", "job"}} {
		_, err := l.CreateWithACL(tp(p[0])+sepOf()+"x", tp(p[1])+sepOf()+"y")
		outside("CreateWithACL "+p[0]+" like "+p[1], err)
	}
	outside("Recycle with one path outside", l.Recycle(t.Context(), []string{tp("job") + sepOf() + "x", tp("other")}, 0, nil))
	// The target of a link is only written into it.
	ok("Symlink in the job to outside", l.Symlink(".."+sepOf()+"other", tp("job")+sepOf()+"s", false))
	ok("Junction in the job to outside", l.Junction(tp("other"), tp("job")+sepOf()+"j"))
	outside("Symlink outside", l.Symlink(tp("job"), tp("other")+sepOf()+"s", false))
	// Stat takes a name, not a path.
	if _, err := l.Stat(tp("job"), ".."); !errors.Is(err, ErrDevicePath) {
		t.Errorf("Stat(job, ..) = %v, want ErrDevicePath", err)
	}
	// The folders above may be looked for, not listed or changed; an entry
	// right below the root of a drive is looked for by its path.
	if _, err := l.Stat(testRoot, "job"); errors.Is(err, ErrOutsideJob) {
		t.Errorf("Stat of the root = %v", err)
	}
	deep, err := c.c.Lease(FixRoots(nil, []string{tp("up") + sepOf() + "a" + sepOf() + "b"}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := deep.Stat(testRoot, "up"); errors.Is(err, ErrOutsideJob) {
		t.Errorf("Stat above the root = %v", err)
	}
	_, err = deep.Stat(tp("up"), "other")
	outside("Stat next to the root", err)
	outside("Mkdir above the root", deep.Mkdir(tp("up")))
	outside("List above the root", deep.List(t.Context(), tp("up"), nil))
	if windowsPaths {
		ok("Mkdir in another case", l.Mkdir(`c:\JOB\y`))
	}
	if len(f.calls) != 4+map[bool]int{true: 1}[windowsPaths] {
		t.Errorf("calls %v", f.calls)
	}
}

func TestHelperUnknownLease(t *testing.T) {
	f := &recordFS{}
	c := pair(t, f)
	if err := (&Lease{c: c.c}).Mkdir(tp("a")); !errors.Is(err, ErrNotLeased) {
		t.Errorf("call without a lease = %v, want ErrNotLeased", err)
	}
	if err := (&Lease{c: c.c, id: 99}).Mkdir(tp("a")); !errors.Is(err, ErrNotLeased) {
		t.Errorf("call under an unknown lease = %v, want ErrNotLeased", err)
	}
	l, err := c.c.Lease(FixRoots(nil, []string{testRoot}))
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	if err := l.Mkdir(tp("a")); !errors.Is(err, ErrNotLeased) {
		t.Errorf("call after Close = %v, want ErrNotLeased", err)
	}
	if err := c.Mkdir(tp("a")); err != nil { // other leases stay
		t.Errorf("call under another lease = %v", err)
	}
	if len(f.calls) != 1 {
		t.Errorf("calls %v", f.calls)
	}
}

// backupFS records which calls run with the rights of WithBackup.
type backupFS struct {
	*recordFS
	in     *atomic.Bool
	listed *atomic.Int32 // List and Stat within WithBackup
	outer  *atomic.Int32 // others within it
	wraps  *atomic.Int32
}

func (f backupFS) WithBackup(g func()) {
	f.wraps.Add(1)
	f.in.Store(true)
	defer f.in.Store(false)
	g()
}

func (f backupFS) ListChecked(ctx context.Context, dir string, _ func(string) error, out func([]vfs.Entry)) error {
	if f.in.Load() {
		f.listed.Add(1)
	}
	return nil
}

func (f backupFS) Mkdir(p string) error {
	if f.in.Load() {
		f.outer.Add(1)
	}
	return f.recordFS.Mkdir(p)
}

// A lease for reading lists and stats in its folders, with the rights of
// WithBackup, and refuses everything else; the lease of a job has none of
// these rights.
func TestLeaseRead(t *testing.T) {
	f := backupFS{&recordFS{}, new(atomic.Bool), new(atomic.Int32), new(atomic.Int32), new(atomic.Int32)}
	c := pair(t, f)
	if n := f.wraps.Load(); n != 0 {
		t.Fatalf("the lease of a job ran in WithBackup")
	}
	l, err := c.c.LeaseRead([]string{tp("dir")})
	if err != nil {
		t.Fatal(err)
	}
	if n := f.wraps.Load(); n != 1 {
		t.Errorf("the folders were resolved %d times in WithBackup, want once", n)
	}
	in := tp("dir") + sepOf() + "x"
	if err := l.List(t.Context(), in, nil); err != nil || f.listed.Load() != 1 {
		t.Errorf("List = %v, %d with the rights", err, f.listed.Load())
	}
	if _, err := l.Stat(tp("dir"), "x"); errors.Is(err, ErrReadOnly) {
		t.Errorf("Stat = %v", err)
	}
	if err := l.List(t.Context(), tp("other"), nil); !errors.Is(err, ErrOutsideJob) {
		t.Errorf("List outside = %v, want ErrOutsideJob", err)
	}
	if _, err := l.ReadRange(in, 0, 1); errors.Is(err, ErrReadOnly) {
		t.Errorf("ReadRange = %v", err)
	}
	made, withACL := l.CreateWithACL(in, in)
	_, same := l.SameFile(in, in, false)
	_, into := l.Into(in, in)
	folder := platform.Folder{Path: in}
	_, _, grant := l.GrantRead(folder, "S-1")
	_, rights := l.UserRights(folder, "S-1")
	link := l.Link(t.Context(), in, in)
	if !windowsPaths && errors.Is(link, errors.ErrUnsupported) {
		link = ErrReadOnly // no shortcut files here: nothing to send
	}
	for name, err := range map[string]error{
		"Remove": l.Remove(in), "Mkdir": l.Mkdir(in), "Rename": l.Rename(in, in), "RenameReplace": l.RenameReplace(in, in),
		"Flush": l.Flush(in), "CopyDirLink": l.CopyDirLink(in, in), "CopyMeta": l.CopyMeta(in, in), "Create": l.Create(in, nil),
		"HardLink": l.HardLink(in, in), "Symlink": l.Symlink(in, in, false), "Junction": l.Junction(in, in),
		"Link": link, "Recycle": l.Recycle(t.Context(), []string{in}, 0, nil), "InheritACL": l.InheritACL(in),
		"GrantRead": grant, "UserRights": rights, "SetUserRights": l.SetUserRights(folder, "S-1", ""), "CreateWithACL": withACL, "SameFile": same, "Into": into, "CopyFile": l.CopyFile(t.Context(), in, in, false, nil),
	} {
		if !errors.Is(err, ErrReadOnly) {
			t.Errorf("%s = %v, want ErrReadOnly", name, err)
		}
	}
	if made || len(f.calls) != 0 {
		t.Errorf("calls %v, made %v", f.calls, made)
	}
	if err := c.Mkdir(tp("a")); err != nil || f.outer.Load() != 0 {
		t.Errorf("Mkdir of a job = %v, %d with the rights", err, f.outer.Load())
	}
}

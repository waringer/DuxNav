//go:build windows

package elevation

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/elevate"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// swapFS is the helper's file system under attack: right before a call, after
// its paths were checked, the folder "sub" on the way becomes a junction to
// the folder "out" beside the job's.
type swapFS struct{ local.Exact }

func swap(path string) {
	sub := filepath.Dir(path)
	if filepath.Base(sub) != "sub" {
		return
	}
	if err := os.Rename(sub, sub+"-old"); err != nil {
		panic(err)
	}
	if err := (local.FS{}).Junction(filepath.Join(sub, "..", "..", "out"), sub); err != nil {
		panic(err)
	}
}

func (f swapFS) Create(path string, data []byte) error {
	swap(path)
	return f.Exact.Create(path, data)
}

func (f swapFS) RemoveExact(path string) error {
	swap(path)
	return f.Exact.RemoveExact(path)
}

func (f swapFS) CreateWithACL(path, model string) (bool, error) {
	swap(path)
	return f.Exact.CreateWithACL(path, model)
}

func (f swapFS) Mkdir(path string) error {
	swap(path)
	return f.Exact.Mkdir(path)
}

func (f swapFS) Rename(from, to string) error {
	swap(from)
	swap(to)
	return f.Exact.Rename(from, to)
}

func (f swapFS) RenameReplace(from, to string) error {
	swap(from)
	swap(to)
	return f.Exact.RenameReplace(from, to)
}

func (f swapFS) HardLink(src, dst string) error {
	swap(src)
	swap(dst)
	return f.Exact.HardLink(src, dst)
}

func (f swapFS) Symlink(target, dst string, dir bool) error {
	swap(dst)
	return f.Exact.Symlink(target, dst, dir)
}

func (f swapFS) Junction(target, dst string) error {
	swap(dst)
	return f.Exact.Junction(target, dst)
}

func (f swapFS) CopyDirLink(src, dst string) error {
	swap(src)
	swap(dst)
	return f.Exact.CopyDirLink(src, dst)
}

func (f swapFS) CopyMeta(src, dst string) error {
	swap(src)
	swap(dst)
	return f.Exact.CopyMeta(src, dst)
}

func (f swapFS) Flush(path string) error {
	swap(path)
	return f.Exact.Flush(path)
}

func (f swapFS) InheritACL(path string) error {
	swap(path)
	return f.Exact.InheritACL(path)
}

func (f swapFS) ListChecked(ctx context.Context, dir string, check func(string) error, out func([]vfs.Entry)) error {
	swap(filepath.Join(dir, "x"))
	return f.Exact.ListChecked(ctx, dir, check, out)
}

func (f swapFS) OpenWatch(dir string, check func(string) error) (func(context.Context, func(vfs.Changes)) error, error) {
	swap(filepath.Join(dir, "x"))
	return f.Exact.OpenWatch(dir, check)
}

func (f swapFS) CopyFile(ctx context.Context, src, dst string, overwrite bool, progress func(int64, int64)) error {
	swap(src)
	swap(dst)
	return f.Exact.CopyFile(ctx, src, dst, overwrite, progress)
}

// helperMode sets the helper process up for mode: "swap" is attacked by
// swapFS, with "open" Windows does not know the protection.
func helperMode(mode string) elevate.FS {
	if strings.Contains(mode, "open") {
		blockForeignJunctions = func() error { return errors.New("not known here") }
	}
	if strings.Contains(mode, "swap") {
		return swapFS{}
	}
	return logFS{}
}

// needForeign skips t where the junctions a test makes are not foreign or
// Windows has no protection from them (TestBlockForeignJunctions tells).
func needForeign(t *testing.T) {
	t.Helper()
	if windows.GetCurrentProcessToken().IsElevated() {
		t.Skip("junctions made here are trusted")
	}
	if v := windows.RtlGetVersion(); v.BuildNumber < 22000 {
		t.Skipf("build %d may not know the protection", v.BuildNumber)
	}
}

func helperLease(t *testing.T, mode string, roots ...string) *elevate.Lease {
	t.Helper()
	return helperLeaseAt(t, mode, elevate.FixRoots(nil, roots))
}

func helperLeaseAt(t *testing.T, mode string, roots elevate.Roots) *elevate.Lease {
	t.Helper()
	l, err := helperClient(t, mode).Lease(roots)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func helperClient(t *testing.T, mode string) *elevate.Client {
	t.Helper()
	s := &started{t: t}
	c, err := launchWith(context.Background(), s.start(mode, false))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close(); s.waitExit(10 * time.Second) })
	return c
}

func names(t *testing.T, dir string) string {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range es {
		out = append(out, e.Name())
	}
	return strings.Join(out, " ")
}

// TestHelperNotRedirected: a folder that becomes a junction between the check
// of a path and the access does not redirect the helper, also without the
// protection of Windows: each call checks the place by itself.
func TestHelperNotRedirected(t *testing.T) {
	needForeign(t)
	ctx := context.Background()
	in := func(job, name string) string { return filepath.Join(job, "sub", name) }
	calls := map[string]func(l *elevate.Lease, job string) error{
		"copy to": func(l *elevate.Lease, job string) error {
			return l.CopyFile(ctx, filepath.Join(job, "src.txt"), in(job, "new"), false, nil)
		},
		"copy over": func(l *elevate.Lease, job string) error {
			return l.CopyFile(ctx, filepath.Join(job, "src.txt"), in(job, "f.txt"), true, nil)
		},
		"copy from": func(l *elevate.Lease, job string) error {
			return l.CopyFile(ctx, in(job, "f.txt"), filepath.Join(job, "got"), false, nil)
		},
		"create":      func(l *elevate.Lease, job string) error { return l.Create(in(job, "new"), nil) },
		"shortcut":    func(l *elevate.Lease, job string) error { return l.Link(ctx, in(job, "new"), job) },
		"remove":      func(l *elevate.Lease, job string) error { return l.Remove(in(job, "f.txt")) },
		"mkdir":       func(l *elevate.Lease, job string) error { return l.Mkdir(in(job, "new")) },
		"rename from": func(l *elevate.Lease, job string) error { return l.Rename(in(job, "f.txt"), filepath.Join(job, "got")) },
		"rename to": func(l *elevate.Lease, job string) error {
			return l.Rename(filepath.Join(job, "src.txt"), in(job, "new"))
		},
		"replace": func(l *elevate.Lease, job string) error {
			return l.RenameReplace(filepath.Join(job, "src.txt"), in(job, "f.txt"))
		},
		"replace from": func(l *elevate.Lease, job string) error {
			return l.RenameReplace(in(job, "f.txt"), filepath.Join(job, "src.txt"))
		},
		"hard link": func(l *elevate.Lease, job string) error {
			return l.HardLink(filepath.Join(job, "src.txt"), in(job, "new"))
		},
		"hard link of": func(l *elevate.Lease, job string) error {
			return l.HardLink(in(job, "f.txt"), filepath.Join(job, "got"))
		},
		"symlink":  func(l *elevate.Lease, job string) error { return l.Symlink("x", in(job, "new"), false) },
		"junction": func(l *elevate.Lease, job string) error { return l.Junction(job, in(job, "new")) },
		"link to": func(l *elevate.Lease, job string) error {
			return l.CopyDirLink(filepath.Join(job, "l"), in(job, "new"))
		},
		"link from": func(l *elevate.Lease, job string) error {
			return l.CopyDirLink(in(job, "l"), filepath.Join(job, "got"))
		},
		"meta to": func(l *elevate.Lease, job string) error { return l.CopyMeta(filepath.Join(job, "l"), in(job, "f.txt")) },
		"meta from": func(l *elevate.Lease, job string) error {
			return l.CopyMeta(in(job, "f.txt"), filepath.Join(job, "src.txt"))
		},
		"flush":   func(l *elevate.Lease, job string) error { return l.Flush(in(job, "f.txt")) },
		"inherit": func(l *elevate.Lease, job string) error { return l.InheritACL(in(job, "f.txt")) },
		"with rights": func(l *elevate.Lease, job string) error {
			_, err := l.CreateWithACL(in(job, "new"), filepath.Join(job, "src.txt"))
			return err
		},
	}
	for _, mode := range []string{"swap", "swap open"} {
		top := t.TempDir()
		l := helperLease(t, mode, top)
		for name, call := range calls {
			dir := filepath.Join(top, name)
			job, out := filepath.Join(dir, "job"), filepath.Join(dir, "out")
			os.MkdirAll(filepath.Join(job, "sub"), 0o755)
			os.Mkdir(out, 0o755)
			for _, p := range []string{filepath.Join(job, "src.txt"), in(job, "f.txt"), filepath.Join(out, "f.txt")} {
				os.WriteFile(p, []byte(p), 0o644)
			}
			for _, d := range []string{job, filepath.Join(job, "sub"), out} {
				if err := (local.FS{}).Junction(top, filepath.Join(d, "l")); err != nil {
					t.Fatal(err)
				}
			}
			if name == "with rights" { // only rights of its own are passed on
				protect(t, filepath.Join(job, "src.txt"))
			}
			before, _ := os.Stat(filepath.Join(out, "f.txt"))
			err := call(l, job)
			if !errors.Is(err, platform.ErrNotThere) {
				t.Errorf("%s, %s: %v, want ErrNotThere", mode, name, err)
			}
			after, serr := os.Stat(filepath.Join(out, "f.txt"))
			b, _ := os.ReadFile(filepath.Join(out, "f.txt"))
			if names(t, out) != "f.txt l" || serr != nil || !os.SameFile(before, after) || !after.ModTime().Equal(before.ModTime()) || string(b) != filepath.Join(out, "f.txt") {
				t.Errorf("%s, %s: redirected, the target has %s", mode, name, names(t, out))
			}
			if got := names(t, job); got != "l src.txt sub sub-old" {
				t.Errorf("%s, %s: the job has %s", mode, name, got)
			}
		}
	}
}

// TestHelperListsInPlace: a folder that becomes a junction right before it is
// opened shows nothing of its target, neither names nor changes, also without
// the protection of Windows.
func TestHelperListsInPlace(t *testing.T) {
	needForeign(t)
	for _, mode := range []string{"swap", "swap open"} {
		for _, how := range []string{"job", "read", "watch"} {
			dir := t.TempDir()
			job, out := filepath.Join(dir, "job"), filepath.Join(dir, "out")
			sub := filepath.Join(job, "sub")
			os.MkdirAll(sub, 0o755)
			os.Mkdir(out, 0o755)
			os.WriteFile(filepath.Join(out, "secret"), nil, 0o644)
			c := helperClient(t, mode)
			l, err := c.LeaseRead([]string{job})
			if how == "job" {
				l, err = c.Lease(elevate.FixRoots(nil, []string{job}))
			}
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			if how == "watch" {
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				time.AfterFunc(time.Second, func() { os.WriteFile(filepath.Join(out, "new"), nil, 0o644) })
				err = l.Watch(ctx, sub, func(c vfs.Changes) { got = append(got, c.Names...); cancel() })
				cancel()
			} else {
				err = l.List(context.Background(), sub, func(es []vfs.Entry) {
					for _, e := range es {
						got = append(got, e.Name)
					}
				})
			}
			if err == nil || len(got) > 0 || strings.Contains(mode, "open") && !errors.Is(err, elevate.ErrOutsideJob) {
				t.Errorf("%s, %s: %v, %v", mode, how, got, err)
			}
		}
	}
}

// TestHelperReadsBehindOwnJunction: a folder shown as administrator may be a
// junction or have one in it that stays there.
func TestHelperReadsBehindOwnJunction(t *testing.T) {
	needForeign(t)
	dir := t.TempDir()
	real := filepath.Join(dir, "real")
	os.MkdirAll(filepath.Join(real, "sub"), 0o755)
	j := filepath.Join(dir, "j")
	for link, target := range map[string]string{j: real, filepath.Join(real, "in"): filepath.Join(real, "sub")} {
		if err := (local.FS{}).Junction(target, link); err != nil {
			t.Fatal(err)
		}
	}
	l, err := helperClient(t, "open").LeaseRead([]string{j})
	if err != nil {
		t.Fatal(err)
	}
	for i, d := range []string{j, filepath.Join(j, "sub"), filepath.Join(j, "in")} {
		if err := l.List(context.Background(), d, func([]vfs.Entry) {}); err != nil {
			t.Errorf("List(%s) = %v", d, err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		stop := make(chan struct{})
		go func() { // until the watch is on and sees one
			for n := 0; ; n++ {
				select {
				case <-stop:
					return
				case <-time.After(50 * time.Millisecond):
					os.WriteFile(filepath.Join(d, strconv.Itoa(i)+"-"+strconv.Itoa(n)), nil, 0o644)
				}
			}
		}()
		seen := false
		err := l.Watch(ctx, d, func(vfs.Changes) { seen = true; cancel() })
		close(stop)
		cancel()
		if err != nil || !seen {
			t.Errorf("Watch(%s) = %v, changes %v", d, err, seen)
		}
	}
}

// protect makes the rights of path its own.
func protect(t *testing.T, path string) {
	t.Helper()
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	acl, _, err := sd.DACL()
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, acl, nil); err != nil {
		t.Fatal(err)
	}
}

// TestHelperBehindOwnJunction: folders behind junctions of the user work in
// the helper, which does not follow them itself: the main process resolved
// them. A junction that is a root is worked with itself, too.
func TestHelperBehindOwnJunction(t *testing.T) {
	needForeign(t)
	ctx := context.Background()
	dir := t.TempDir()
	real := filepath.Join(dir, "real")
	os.MkdirAll(filepath.Join(real, "sub"), 0o755)
	src := filepath.Join(dir, "src.txt")
	os.WriteFile(src, []byte("new"), 0o644)
	j := filepath.Join(dir, "j")
	if err := (local.FS{}).Junction(real, j); err != nil {
		t.Fatal(err)
	}
	for _, root := range []string{j, filepath.Join(j, "sub"), filepath.Join(j, "a", "b")} {
		l := helperLease(t, "ok", root, src)
		if filepath.Base(root) == "b" { // as a job creates missing folders
			for _, p := range []string{filepath.Dir(root), root} {
				if _, err := l.Stat(filepath.Dir(p), filepath.Base(p)); !errors.Is(err, os.ErrNotExist) {
					t.Errorf("Stat(%s) = %v, want not found", p, err)
				}
				os.Mkdir(filepath.Dir(root), 0o755)
			}
			if err := l.Mkdir(root); err != nil {
				t.Errorf("Mkdir(%s) = %v", root, err)
			}
		}
		if e, err := l.Stat(dir, "j"); err != nil || e.Attr&vfs.AttrLink == 0 {
			t.Errorf("%s: Stat of the junction = %+v, %v", root, e, err)
		}
		p, p2 := filepath.Join(root, "f.txt"), filepath.Join(root, "f2.txt")
		if err := l.CopyFile(ctx, src, p, false, nil); err != nil {
			t.Errorf("CopyFile(%s) = %v", p, err)
		}
		var got []string
		if err := l.List(ctx, root, func(es []vfs.Entry) {
			for _, e := range es {
				got = append(got, e.Name)
			}
		}); err != nil || !slices.Contains(got, "f.txt") {
			t.Errorf("List(%s) = %v, %v", root, got, err)
		}
		if err := l.Rename(p, p2); err != nil {
			t.Errorf("Rename(%s) = %v", p, err)
		}
		if err := l.Remove(p2); err != nil {
			t.Errorf("Remove(%s) = %v", p2, err)
		}
		// The caller finds its own path in errors.
		var pe *os.PathError
		if err := l.Remove(p2); !errors.As(err, &pe) || pe.Path != p2 {
			t.Errorf("Remove(%s) again = %v", p2, err)
		}
	}
	l := helperLease(t, "ok", j, j+"2")
	if err := l.Rename(j, j+"2"); err != nil {
		t.Errorf("Rename of the junction = %v", err)
	}
	l = helperLease(t, "ok", j+"2")
	if err := l.Remove(j + "2"); err != nil {
		t.Errorf("Remove of the junction = %v", err)
	}
	if got := names(t, real); got != "a sub" {
		t.Errorf("behind the junction: %s", got)
	}
}

// TestHelperNestedJunction: a junction of the user inside the folders of a job
// is not followed, wherever it leads; the junction itself is part of the job.
func TestHelperNestedJunction(t *testing.T) {
	needForeign(t)
	dir := t.TempDir()
	os.Mkdir(filepath.Join(dir, "in"), 0o755)
	j := filepath.Join(dir, "j")
	if err := (local.FS{}).Junction(filepath.Join(dir, "in"), j); err != nil {
		t.Fatal(err)
	}
	l := helperLease(t, "ok", dir)
	if err := l.Create(filepath.Join(j, "f.txt"), nil); !errors.Is(err, elevate.ErrForeignLink) {
		t.Errorf("Create = %v, want ErrForeignLink", err)
	}
	if e, err := l.Stat(dir, "j"); err != nil || !e.IsDir() {
		t.Errorf("Stat = %+v, %v, want a folder", e, err)
	}
	if err := l.Remove(j); err != nil {
		t.Errorf("Remove = %v", err)
	}
}

// TestHelperWithoutProtection: where Windows does not know the protection, the
// helper works as before and says so in the log.
func TestHelperWithoutProtection(t *testing.T) {
	b := captureLog(t)
	dir := t.TempDir()
	if err := helperLease(t, "open", dir).Mkdir(filepath.Join(dir, "new")); err != nil {
		t.Error(err)
	}
	b.wait(t, "helper: elevation: no protection from foreign junctions: not known here")
}

// TestHelperGrantsAtPlace: a junction that takes the place of a folder, or of
// the one above, after the user agreed to change its rights, but before the
// helper is asked, gets no rights at its target, neither for the grant nor for
// its undo. Nor does another real folder that takes its place.
func TestHelperGrantsAtPlace(t *testing.T) {
	me, err := platform.CurrentUserSID() // the only account the helper handles
	if err != nil {
		t.Fatal(err)
	}
	place := func(p string) platform.Folder {
		t.Helper()
		f, err := platform.RealFolder(p)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	rights := func(f platform.Folder) string {
		t.Helper()
		r, err := platform.UserRights(f, me)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	for _, how := range []string{"junction", "junction above", "other folder"} {
		dir := t.TempDir()
		for _, p := range []string{"up", "out"} {
			if err := os.MkdirAll(filepath.Join(dir, p, "job"), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		job, out := place(filepath.Join(dir, "up", "job")), place(filepath.Join(dir, "out", "job"))
		before, after, err := helperLease(t, "ok", job.Path).GrantRead(job, me)
		if err != nil || before == after {
			t.Fatalf("GrantRead = %q, %q, %v", before, after, err)
		}
		none := rights(out)
		from, to := job.Path, out.Path
		if how == "junction above" {
			from, to = filepath.Dir(from), filepath.Dir(to)
		}
		if err := os.Rename(from, from+"2"); err != nil {
			t.Fatal(err)
		}
		if how == "other folder" {
			err = os.Rename(to, from)
			out.Path = from
		} else {
			err = (local.FS{}).Junction(to, from)
		}
		if err != nil {
			t.Fatal(err)
		}
		for _, mode := range []string{"ok", "open"} { // with and without the protection of Windows
			l := helperLease(t, mode, job.Path)
			if err := platform.SetUserRights(out, me, none); err != nil {
				t.Fatal(err)
			}
			if _, _, err := l.GrantRead(job, me); err == nil {
				t.Errorf("%s, %s: granted", how, mode)
			}
			if rights(out) != none {
				t.Errorf("%s, %s: the target got the right", how, mode)
			}
			_, granted, err := platform.GrantRead(out, me) // for the undo to remove
			if err != nil || granted == none {
				t.Fatalf("GrantRead = %q, %v", granted, err)
			}
			if _, err := l.UserRights(job, me); err == nil {
				t.Errorf("%s, %s: rights read", how, mode)
			}
			if err := l.SetUserRights(job, me, before); err == nil {
				t.Errorf("%s, %s: rights set", how, mode)
			} else {
				t.Logf("%s, %s: %v", how, mode, err)
			}
			if rights(out) != granted {
				t.Errorf("%s, %s: the target lost the right", how, mode)
			}
		}
	}
}

// TestHelperReadsAtPlace: the source of a job, or the folder above it, becomes
// a junction after the roots were fixed and before the lease is taken. With the
// protection of Windows the helper tells nothing about the target. Without it,
// List and Stat still do (F22b in docs/milestones/F22.md), but no content is
// copied from there.
func TestHelperReadsAtPlace(t *testing.T) {
	needForeign(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, mode := range []string{"ok", "open"} {
		for _, above := range []bool{false, true} {
			name := mode + ", above " + strconv.FormatBool(above)
			dir := t.TempDir()
			src, out, dest := filepath.Join(dir, "up", "src"), filepath.Join(dir, "out", "src"), filepath.Join(dir, "dest")
			for _, d := range []string{src, out, dest} {
				must(os.MkdirAll(d, 0o755))
			}
			must(os.WriteFile(filepath.Join(out, "secret"), []byte("secret"), 0o644))
			from, to := src, out
			if above {
				from, to = filepath.Dir(src), filepath.Dir(out)
			}
			roots := elevate.FixRoots([]string{src}, []string{dest})
			must(os.Rename(from, from+"2"))
			must((local.FS{}).Junction(to, from))
			l := helperLeaseAt(t, mode, roots)
			if mode == "ok" {
				err := l.List(context.Background(), src, func(b []vfs.Entry) { t.Errorf("%s: listed %v", name, b) })
				if err == nil {
					t.Errorf("%s: List succeeded", name)
				}
				if e, err := l.Stat(src, "secret"); err == nil {
					t.Errorf("%s: Stat = %+v", name, e)
				}
			}
			if err := l.CopyFile(context.Background(), filepath.Join(src, "secret"), filepath.Join(dest, "copy"), false, nil); err == nil {
				t.Errorf("%s: copied", name)
			}
			if got := names(t, dest); got != "" {
				t.Errorf("%s: the target folder has %q", name, got)
			}
		}
	}
}

// TestHelperWorksAtPlace: the folder of a job, or the one above it, becomes a
// junction after the roots were fixed and before the lease is taken, for good or
// only for that moment. No call touches the target of the junction; with roots
// that are fixed too late they do. If the folder above was a junction when the
// helper looked where the roots lead, it refuses the calls for good.
func TestHelperWorksAtPlace(t *testing.T) {
	needForeign(t)
	calls := []struct {
		name string
		call func(l *elevate.Lease, job string) error
	}{
		{"copy", func(l *elevate.Lease, job string) error {
			return l.CopyFile(context.Background(), filepath.Join(job, "a"), filepath.Join(job, "copy"), false, nil)
		}},
		{"copy over", func(l *elevate.Lease, job string) error {
			return l.CopyFile(context.Background(), filepath.Join(job, "a"), filepath.Join(job, "b"), true, nil)
		}},
		{"create", func(l *elevate.Lease, job string) error { return l.Create(filepath.Join(job, "new"), nil) }},
		{"shortcut", func(l *elevate.Lease, job string) error {
			return l.Link(context.Background(), filepath.Join(job, "new.lnk"), job)
		}},
		{"mkdir", func(l *elevate.Lease, job string) error { return l.Mkdir(filepath.Join(job, "dir")) }},
		{"rename", func(l *elevate.Lease, job string) error {
			return l.Rename(filepath.Join(job, "a"), filepath.Join(job, "a2"))
		}},
		{"remove", func(l *elevate.Lease, job string) error { return l.Remove(filepath.Join(job, "b")) }},
	}
	const before, after = "a b", "a2 copy dir new new.lnk"
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, mode := range []string{"ok", "open"} { // with and without the protection of Windows
		for _, above := range []bool{false, true} {
			for _, what := range []string{"stays", "for a moment", "fixed too late"} {
				name := mode + ", above " + strconv.FormatBool(above) + ", " + what
				dir := t.TempDir()
				job, out := filepath.Join(dir, "up", "job"), filepath.Join(dir, "out", "job")
				for _, d := range []string{job, out} {
					must(os.MkdirAll(d, 0o755))
					for _, n := range []string{"a", "b"} {
						must(os.WriteFile(filepath.Join(d, n), []byte(d), 0o644))
					}
				}
				from, to := job, out
				if above {
					from, to = filepath.Dir(job), filepath.Dir(out)
				}
				roots := elevate.FixRoots(nil, []string{job})
				must(os.Rename(from, from+"2"))
				must((local.FS{}).Junction(to, from))
				if what == "fixed too late" {
					roots = elevate.FixRoots(nil, []string{job})
				}
				l := helperLeaseAt(t, mode, roots)
				if what != "stays" {
					must(os.Remove(from))
					must(os.Rename(from+"2", from))
				}
				refused := what == "stays" || what == "for a moment" && above
				for _, c := range calls {
					if err := c.call(l, job); (err != nil) != refused {
						t.Errorf("%s: %s: %v", name, c.name, err)
					}
				}
				real := job
				if what == "stays" {
					real = filepath.Join(from+"2", strings.TrimPrefix(job, from))
				}
				wantJob, wantOut := after, before
				switch {
				case refused:
					wantJob = before
				case what == "fixed too late":
					wantJob, wantOut = before, after
				}
				if got := names(t, real); got != wantJob {
					t.Errorf("%s: the job has %q, want %q", name, got, wantJob)
				}
				if got := names(t, out); got != wantOut {
					t.Errorf("%s: the target has %q, want %q", name, got, wantOut)
				}
			}
		}
	}
}

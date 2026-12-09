//go:build windows

package platform

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/waringer/DuxNav/internal/platform/com"
)

// makeLink writes a shortcut lnk pointing to target.
func makeLink(t *testing.T, lnk, target string) {
	t.Helper()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	done, err := com.InitSTA()
	if err != nil {
		t.Fatal(err)
	}
	defer done()
	sl, err := com.CreateInstance(&clsidShellLink, &iidIShellLinkW)
	if err != nil {
		t.Fatal(err)
	}
	defer com.Release(sl)
	tp, _ := syscall.UTF16PtrFromString(target)
	if err := com.Check("SetPath", com.Call(sl, 20, uintptr(unsafe.Pointer(tp)))); err != nil {
		t.Fatal(err)
	}
	pf := com.QueryInterface(sl, &com.IIDIPersistFile)
	defer com.Release(pf)
	lp, _ := syscall.UTF16PtrFromString(lnk)
	if err := com.Check("Save", com.Call(pf, 6, uintptr(unsafe.Pointer(lp)), 1)); err != nil {
		t.Fatal(err)
	}
}

func TestLinkTarget(t *testing.T) {
	dir := t.TempDir()
	lnk := filepath.Join(dir, "to dir.lnk")
	makeLink(t, lnk, dir)
	got, err := LinkTarget(lnk)
	if err != nil || !equalFoldPath(got, dir) {
		t.Fatalf("LinkTarget = %q, %v; want %q", got, err, dir)
	}
	if _, err := LinkTarget(filepath.Join(dir, "missing.lnk")); err == nil {
		t.Fatal("missing link must fail")
	}
}

// makeFullLink writes a shortcut lnk with target, args, working folder dir
// and the flag "Run as administrator".
func makeFullLink(t *testing.T, lnk, target, args, dir string, admin bool) {
	t.Helper()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	done, err := com.InitSTA()
	if err != nil {
		t.Fatal(err)
	}
	defer done()
	sl, err := com.CreateInstance(&clsidShellLink, &iidIShellLinkW)
	if err != nil {
		t.Fatal(err)
	}
	defer com.Release(sl)
	set := func(op string, i int, s string) {
		p, _ := syscall.UTF16PtrFromString(s)
		if err := com.Check(op, com.Call(sl, i, uintptr(unsafe.Pointer(p)))); err != nil {
			t.Fatal(err)
		}
	}
	set("SetPath", 20, target)
	set("SetWorkingDirectory", 9, dir)
	set("SetArguments", 11, args)
	if admin {
		dl := com.QueryInterface(sl, &iidShellLinkDataList)
		if dl == nil {
			t.Fatal("no IShellLinkDataList")
		}
		defer com.Release(dl)
		// IShellLinkDataList::SetFlags
		if err := com.Check("SetFlags", com.Call(dl, 7, sldfRunAsUser)); err != nil {
			t.Fatal(err)
		}
	}
	pf := com.QueryInterface(sl, &com.IIDIPersistFile)
	defer com.Release(pf)
	lp, _ := syscall.UTF16PtrFromString(lnk)
	if err := com.Check("Save", com.Call(pf, 6, uintptr(unsafe.Pointer(lp)), 1)); err != nil {
		t.Fatal(err)
	}
}

// TestReadLink: target, parameters (as written), working folder (with
// %VAR% expanded) and "Run as administrator".
func TestReadLink(t *testing.T) {
	dir := t.TempDir()
	prog := filepath.Join(dir, "app.exe")
	if err := os.WriteFile(prog, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DUXNAV_LINK_DIR", dir)
	lnk := filepath.Join(dir, "app.lnk")
	makeFullLink(t, lnk, prog, `--x "a b" %DUXNAV_LINK_DIR%`, `%DUXNAV_LINK_DIR%\work`, true)
	l, err := ReadLink(lnk)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.EqualFold(l.Target, prog) || l.Args != `--x "a b" %DUXNAV_LINK_DIR%` ||
		!strings.EqualFold(l.Dir, filepath.Join(dir, "work")) || !l.Admin {
		t.Fatalf("ReadLink = %+v", l)
	}

	plain := filepath.Join(dir, "plain.lnk")
	makeLink(t, plain, prog)
	if l, err := ReadLink(plain); err != nil || l.Args != "" || l.Dir != "" || l.Admin || !strings.EqualFold(l.Target, prog) {
		t.Fatalf("plain link: %+v, %v", l, err)
	}
}

func equalFoldPath(a, b string) bool {
	ea, _ := filepath.EvalSymlinks(a)
	eb, _ := filepath.EvalSymlinks(b)
	return ea != "" && ea == eb
}

func TestCreateLink(t *testing.T) {
	dir := t.TempDir()
	lnk := filepath.Join(dir, "x - Shortcut.lnk")
	if err := CreateLink(t.Context(), lnk, dir); err != nil {
		t.Fatal(err)
	}
	got, err := LinkTarget(lnk)
	if err != nil || !strings.EqualFold(got, dir) {
		t.Fatalf("%q %v", got, err)
	}
}

// Once given up nothing is written any more.
func TestCreateLinkCancelled(t *testing.T) {
	dir := t.TempDir()
	lnk := filepath.Join(dir, "x.lnk")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := saveLink(ctx, lnk, dir); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := os.Lstat(lnk); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
}

// A call that hangs is left behind 2 s after the cancel; one that answers
// before counts, and a panic in it is an error.
func TestCreateLinkHangs(t *testing.T) {
	t.Cleanup(func() { writeLink = saveLink })
	try := func(name string, f func(context.Context) error) (time.Duration, error) {
		started := make(chan struct{})
		writeLink = func(ctx context.Context, lnk, target string) error {
			if lnk != "lnk" || target != "target" {
				t.Errorf("%s: %s -> %s", name, lnk, target)
			}
			close(started)
			return f(ctx)
		}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		time.AfterFunc(50*time.Millisecond, func() { <-started; cancel() })
		t0 := time.Now()
		err := CreateLink(ctx, "lnk", "target")
		return time.Since(t0), err
	}
	gate := make(chan struct{})
	before := runtime.NumGoroutine()
	d, err := try("hangs", func(context.Context) error { <-gate; return nil })
	if !errors.Is(err, context.Canceled) || d < 1500*time.Millisecond || d > 4*time.Second {
		t.Errorf("hangs: %v after %v", err, d)
	}
	close(gate) // the goroutine left behind ends
	for t0 := time.Now(); runtime.NumGoroutine() > before; time.Sleep(5 * time.Millisecond) {
		if time.Since(t0) > 3*time.Second {
			t.Error("goroutine left")
			break
		}
	}
	bad := errors.New("bad")
	for _, want := range []error{nil, bad} {
		d, err = try("late", func(ctx context.Context) error {
			<-ctx.Done()
			time.Sleep(100 * time.Millisecond)
			return want
		})
		if err != want || d > time.Second {
			t.Errorf("late: %v after %v, want %v", err, d, want)
		}
	}
	_, err = try("panics", func(context.Context) error { panic("boom") })
	if err == nil || !strings.Contains(err.Error(), "internal error: boom") {
		t.Errorf("panics: %v", err)
	}
}

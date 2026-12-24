package job

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/elevate"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// TestDeniedSourceIntoItself: the helper finds a junction that leads the
// target back into a source this process may not open.
func TestDeniedSourceIntoItself(t *testing.T) {
	for _, kind := range []Kind{Copy, Move} {
		for _, sub := range []string{"", "new"} {
			f, secret, dst := lockedDir(t)
			src := filepath.Join(secret, "dir")
			j := filepath.Join(dst, "j")
			junction(t, j, src)
			before := tree(t, secret)
			q := newQueue(t, f.config(t))
			id := q.Add(Spec{Kind: kind, Sources: []string{src}, Dest: filepath.Join(j, sub)})
			failure(t, q, id)
			q.Answer(id, RetryElevated)
			i := wait(t, q, id)
			if len(i.Errors) != 1 || !errors.Is(i.Errors[0].Err, errIntoItself) {
				t.Errorf("%v into %q: errors %v, want errIntoItself", kind, sub, i.Errors)
			}
			if got := tree(t, secret); !slices.Equal(got, before) {
				t.Errorf("%v into %q: source changed to %v", kind, sub, got)
			}
		}
	}
}

// setDACL gives path the protected DACL sddl.
func setDACL(t *testing.T, path, sddl string) {
	t.Helper()
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		t.Fatal(err)
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil); err != nil {
		t.Fatal(err)
	}
}

// TestDeniedSourceReal: with real rights, a denied source is recognized as
// such, its volume is known (a move stays a rename), and the job goes on
// once it may read it. The rights come back in place of a real helper.
func TestDeniedSourceReal(t *testing.T) {
	root := t.TempDir()
	secret, dst := filepath.Join(root, "secret"), filepath.Join(root, "dst")
	sample(t, secret)
	write(t, filepath.Join(dst, "keep.txt"), "k")
	dir := filepath.Join(secret, "dir")
	lock := []string{dir, secret} // from the inside out
	open := func() {
		for _, p := range slices.Backward(lock) {
			setDACL(t, p, "D:P(A;OICI;FA;;;WD)")
		}
	}
	t.Cleanup(open)
	for _, p := range lock {
		setDACL(t, p, "D:P")
	}
	if _, err := (local.FS{}).Stat(secret, "dir"); !errors.Is(err, fs.ErrPermission) {
		t.Skipf("the folder is not denied: %v", err) // the tests run elevated, say
	}
	a, err := platform.VolumeOf(dir)
	b, err2 := platform.VolumeOf(dst)
	if err != nil || err2 != nil || a.ID != b.ID {
		t.Errorf("volumes %v (%v) and %v (%v)", a, err, b, err2)
	}
	q := newQueue(t, Config{Volume: platform.VolumeOf, Elevate: func(context.Context, elevate.Roots) (FS, func(), error) {
		open()
		return local.FS{}, func() {}, nil
	}})
	id := q.Add(Spec{Kind: Move, Sources: []string{dir}, Dest: dst})
	if f := failure(t, q, id); !f.CanElevate {
		t.Fatalf("failure %+v: want CanElevate", f)
	}
	q.Answer(id, RetryElevated)
	i := wait(t, q, id)
	noErrors(t, i)
	if len(i.Undo) != 1 || i.Undo[0].Op != UndoMove {
		t.Errorf("undo %+v, want one renamed folder", i.Undo)
	}
	lock = []string{filepath.Join(dst, "dir"), secret}
	if got := fmt.Sprint(tree(t, secret)); got == fmt.Sprint(sampleTree) {
		t.Errorf("nothing moved: %s", got)
	}
}

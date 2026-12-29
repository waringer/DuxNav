package job

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/testtemp"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// rightsFS gives every replaced file rights of its own: CreateWithACL
// creates the temp file. The first noCreate of these and the first noCopy
// copies fail; the first taken temp files meet a file of someone else that
// appeared after the job chose the name.
type rightsFS struct {
	local.FS
	own                    bool
	noCreate, noCopy, take int32
	created, copied        atomic.Int32
	plain                  atomic.Int32 // temp files copied without rights
}

func (f *rightsFS) foreign(path string) {
	os.WriteFile(path, []byte("foreign"), 0o644)
}

func (f *rightsFS) CreateWithACL(path, model string) (bool, error) {
	if !f.own {
		return false, nil
	}
	n := f.created.Add(1)
	if n <= f.noCreate {
		return false, errors.New("no rights today")
	}
	if n <= f.take {
		f.foreign(path)
	}
	if err := f.FS.Create(path, nil); err != nil {
		return false, err
	}
	return true, nil
}

func (f *rightsFS) CopyFile(ctx context.Context, src, dst string, ow bool, pr func(int64, int64)) error {
	n := f.copied.Add(1)
	if !ow {
		f.plain.Add(1)
	}
	if n <= f.noCopy {
		testtemp.Remove(dst) // as CopyFileEx does
		return errors.New("disk on fire")
	}
	if !f.own && n <= f.take {
		f.foreign(dst)
	}
	return f.FS.CopyFile(ctx, src, dst, ow, pr)
}

func overwriteSetup(t *testing.T) (src, dest string) {
	root := t.TempDir()
	src, dest = filepath.Join(root, "a", "x.txt"), filepath.Join(root, "b")
	write(t, src, "new")
	write(t, filepath.Join(dest, "x.txt"), "old")
	return src, dest
}

// TestOverwriteRightsRetry: a failure to create the temp file with the
// rights of the target is asked about; every attempt creates it anew, so
// that no content lies in a file without them.
func TestOverwriteRightsRetry(t *testing.T) {
	src, dest := overwriteSetup(t)
	f := &rightsFS{own: true, noCreate: 1, noCopy: 1}
	q := newQueue(t, Config{FS: f})
	id := q.Add(Spec{Kind: Copy, AskErrors: true, Sources: []string{src}, Dest: dest, Policy: Overwrite})
	for _, want := range []string{filepath.Join(dest, "x.txt"), src} { // no temp file; no copy
		e := failure(t, q, id)
		if !e.CanRetry || e.Path != want {
			t.Fatalf("failure %+v, want one of %s to retry", e, want)
		}
		wantTree(t, dest, "x.txt=old")
		q.Answer(id, Retry)
		waitAnswered(t, q, id, e)
	}
	noErrors(t, wait(t, q, id))
	wantTree(t, dest, "x.txt=new")
	if n := f.created.Load(); n != 3 || f.plain.Load() != 0 {
		t.Errorf("%d temp files created, %d copies without rights; want 3 and 0", n, f.plain.Load())
	}
}

// waitAnswered waits until job id no longer asks about old.
func waitAnswered(t *testing.T, q *Queue, id int, old *Failure) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(time.Millisecond) {
		if i := snapshot(q, id); i.Failure == nil || i.Failure.Path != old.Path {
			return
		}
	}
	t.Fatal("still asking")
}

// TestOverwriteTempTaken: a file of someone else that takes the name of
// the temp file stays as it is; the copy goes on with another name.
func TestOverwriteTempTaken(t *testing.T) {
	for _, own := range []bool{false, true} {
		src, dest := overwriteSetup(t)
		q := newQueue(t, Config{FS: &rightsFS{own: own, take: 2}})
		noErrors(t, run(t, q, Spec{Kind: Copy, Sources: []string{src}, Dest: dest, Policy: Overwrite}))
		wantTree(t, dest, "x.txt.~duxnav1=foreign", "x.txt.~duxnav2=foreign", "x.txt=new")
	}
	// Always taken: an error, not an endless loop, and nothing removed.
	src, dest := overwriteSetup(t)
	q := newQueue(t, Config{FS: &rightsFS{take: 1 << 30}})
	i := run(t, q, Spec{Kind: Copy, Sources: []string{src}, Dest: dest, Policy: Overwrite})
	if len(i.Errors) != 1 || !errors.Is(i.Errors[0].Err, os.ErrExist) {
		t.Fatalf("errors %v", i.Errors)
	}
	if n := strings.Count(strings.Join(tree(t, dest), " "), "=foreign"); n != maxTaken+1 {
		t.Errorf("%d files of someone else left, want %d", n, maxTaken+1)
	}
}

// TestOverwriteLinkIgnoresRights: a link that replaces a file or is
// replaced has no rights to keep.
func TestOverwriteLinkIgnoresRights(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "c", "file")
	write(t, file, "data")
	write(t, filepath.Join(root, "b", "x.txt"), "old")
	write(t, filepath.Join(root, "a", "y.txt"), "new")
	symlink(t, file, filepath.Join(root, "a", "x.txt"))
	symlink(t, file, filepath.Join(root, "b", "y.txt"))
	f := &rightsFS{own: true}
	q := newQueue(t, Config{FS: f})
	noErrors(t, run(t, q, Spec{Kind: Copy, Sources: []string{filepath.Join(root, "a", "x.txt"), filepath.Join(root, "a", "y.txt")},
		Dest: filepath.Join(root, "b"), Policy: Overwrite}))
	if n := f.created.Load(); n != 0 {
		t.Errorf("%d temp files created with rights", n)
	}
}

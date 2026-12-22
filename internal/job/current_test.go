package job

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// stepFS holds every copy after reporting progress until the test lets the
// file go on.
type stepFS struct {
	local.FS
	begun chan string           // base names in the order the copies begin
	next  map[string]chan error // nil: copy the file, else fail with the error
	mkdir chan struct{}         // lets one folder be made
}

func (f *stepFS) Mkdir(p string) error {
	<-f.mkdir
	return f.FS.Mkdir(p)
}

const stepDone = 500 // the progress reported for a held file

func (f *stepFS) CopyFile(ctx context.Context, src, dst string, ow bool, pr func(int64, int64)) error {
	name := filepath.Base(src)
	pr(stepDone, 2*stepDone)
	f.begun <- name
	select {
	case err := <-f.next[name]:
		if err != nil {
			return err
		}
	case <-ctx.Done():
		return ctx.Err()
	}
	return f.FS.CopyFile(ctx, src, dst, ow, pr)
}

// stepJob is a job on a stepFS with four workers, from volume a to b.
type stepJob struct {
	*testing.T
	fs *stepFS
	q  *Queue
	id int
}

const (
	largeSize = bigFile + 10
	smallSize = 1000
)

// newStepJob starts a job for the files a/<name>; those named "large*" are
// copied one after another. Files in folders begin only after folder.
func newStepJob(t *testing.T, kind Kind, names ...string) *stepJob {
	t.Helper()
	root := t.TempDir()
	f := &stepFS{begun: make(chan string, 100), next: map[string]chan error{}, mkdir: make(chan struct{}, 10)}
	var sources []string
	seen := map[string]bool{}
	for _, n := range names {
		size := smallSize
		if strings.HasPrefix(filepath.Base(n), "large") {
			size = largeSize
		}
		write(t, filepath.Join(root, "a", n), strings.Repeat("x", size))
		f.next[filepath.Base(n)] = make(chan error, 10)
		top, _, _ := strings.Cut(n, "/")
		if !seen[top] {
			seen[top] = true
			sources = append(sources, filepath.Join(root, "a", top))
		}
	}
	dst := filepath.Join(root, "b")
	if err := os.Mkdir(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	q := newQueue(t, Config{FS: f, Volume: byTop(root), Slots: func(platform.VolumeKind) int { return 4 }})
	return &stepJob{t, f, q, q.Add(Spec{Kind: kind, Sources: sources, Dest: dst, AskErrors: true})}
}

// folder lets the next folder be made and waits for the copy of the file in
// it to begin: this fixes the order of files copied at the same time.
func (s *stepJob) folder() string {
	s.Helper()
	s.fs.mkdir <- struct{}{}
	return s.begins()
}

// begins waits for the next copy to begin and returns the file.
func (s *stepJob) begins() string {
	s.Helper()
	select {
	case n := <-s.fs.begun:
		return n
	case <-time.After(5 * time.Second):
		s.Fatalf("no copy begins: %+v", snapshot(s.q, s.id))
		return ""
	}
}

// shows waits until name is the current file with done bytes and checks
// that it stays so while the other workers go on.
func (s *stepJob) shows(name string, done int64) {
	s.Helper()
	is := func() bool {
		i := snapshot(s.q, s.id)
		return filepath.Base(i.Current) == name && i.CurrentDone == done && i.CurrentSize > 0
	}
	for end := time.Now().Add(3 * time.Second); !is(); time.Sleep(2 * time.Millisecond) {
		if time.Now().After(end) {
			i := snapshot(s.q, s.id)
			s.Fatalf("shows %s, %d of %d; want %s, %d", filepath.Base(i.Current), i.CurrentDone, i.CurrentSize, name, done)
		}
	}
	for end := time.Now().Add(50 * time.Millisecond); time.Now().Before(end); time.Sleep(2 * time.Millisecond) {
		if !is() {
			i := snapshot(s.q, s.id)
			s.Fatalf("changed to %s, %d of %d; want %s, %d", filepath.Base(i.Current), i.CurrentDone, i.CurrentSize, name, done)
		}
	}
}

// waitDone waits until n files are done.
func (s *stepJob) waitDone(n int64) {
	s.Helper()
	for end := time.Now().Add(5 * time.Second); snapshot(s.q, s.id).FilesDone < n; time.Sleep(2 * time.Millisecond) {
		if time.Now().After(end) {
			s.Fatalf("%d files done, want %d", snapshot(s.q, s.id).FilesDone, n)
		}
	}
}

// ends waits for the job and checks that no file is left in work.
func (s *stepJob) ends() Info {
	s.Helper()
	i := wait(s.T, s.q, s.id)
	if j := s.q.find(s.id); i.Current != "" || len(j.active) != 0 {
		s.Fatalf("after the job: current %q, %d files in work", i.Current, len(j.active))
	}
	return i
}

// Large files are copied one after another: the one being copied is shown,
// not one whose worker waits for its turn.
func TestCurrentLargeFiles(t *testing.T) {
	for _, kind := range []Kind{Copy, Move} {
		names := []string{"large1", "large2", "large3", "large4", "large5", "large6"}
		s := newStepJob(t, kind, names...)
		for range names {
			n := s.begins()
			s.shows(n, stepDone)
			s.fs.next[n] <- nil
		}
		noErrors(t, s.ends())
	}
}

// Files that begin and end beside the shown one do not replace it.
func TestCurrentStays(t *testing.T) {
	s := newStepJob(t, Copy, "large1", "z1/small1", "z2/small2")
	first := s.begins()
	others := []string{s.folder(), s.folder()}
	s.shows(first, stepDone)
	for k, n := range others {
		s.fs.next[n] <- nil
		s.waitDone(int64(k + 1))
		s.shows(first, stepDone)
	}
	s.fs.next[first] <- nil
	noErrors(t, s.ends())
}

// When the shown file ends, one still being copied follows, with its own
// progress.
func TestCurrentFollows(t *testing.T) {
	s := newStepJob(t, Copy, "small1", "z1/large1", "z2/small2")
	first, second, third := s.begins(), s.folder(), s.folder()
	s.fs.next[first] <- nil
	s.waitDone(1)
	s.shows(second, stepDone)
	s.fs.next[second] <- nil
	s.waitDone(2)
	s.shows(third, stepDone)
	s.fs.next[third] <- nil
	noErrors(t, s.ends())
}

// Folders made while a file is copied do not replace it.
func TestCurrentFolders(t *testing.T) {
	s := newStepJob(t, Copy, "large1", "z1/large2")
	first := s.begins()
	s.fs.mkdir <- struct{}{} // large2 waits for large1
	s.shows(first, stepDone)
	for _, c := range s.fs.next {
		c <- nil
	}
	noErrors(t, s.ends())
}

// A failed file is shown once, from the start again after a retry; neither
// Skip leaves it behind.
func TestCurrentRetrySkip(t *testing.T) {
	broken := errors.New("broken")
	s := newStepJob(t, Copy, "large1")
	s.begins()
	s.fs.next["large1"] <- broken
	failure(t, s.q, s.id)
	s.q.Answer(s.id, Retry)
	s.begins()
	s.shows("large1", stepDone)
	if n := len(s.q.find(s.id).active); n != 1 {
		t.Fatalf("%d files in work after the retry, want 1", n)
	}
	s.fs.next["large1"] <- broken
	failure(t, s.q, s.id)
	s.q.Answer(s.id, SkipError)
	if i := s.ends(); len(i.Errors) != 1 {
		t.Fatalf("errors %v", i.Errors)
	}

	s = newStepJob(t, Copy, "large1", "large2")
	first := s.begins()
	s.shows(first, stepDone)
	s.q.Skip(s.id)
	second := s.begins()
	s.shows(second, stepDone)
	s.fs.next[second] <- nil
	noErrors(t, s.ends())
}

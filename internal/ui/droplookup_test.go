package ui

import (
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/dnd"
)

// A drag over a folder whose volume does not answer (a share that is
// offline) is not held: Over takes the drive or share as the volume and
// assumes no junction until the answers are there. A new drag does not ask
// again while the first question still runs.
func TestDropOverSlowVolume(t *testing.T) {
	defer func(old time.Duration) { dropLookupWait = old }(dropLookupWait)
	dropLookupWait = 50 * time.Millisecond
	d, root, src := dropDriver(t)
	d.settleFocus()
	tg := newDropTarget(d.u)
	release := make(chan struct{})
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
	})
	var vcalls, fcalls atomic.Int32
	tg.vol = func(string) (platform.Volume, error) {
		vcalls.Add(1)
		<-release
		return platform.Volume{ID: "one"}, nil
	}
	tg.final = func(p string) (string, error) {
		fcalls.Add(1)
		<-release
		return p, nil
	}
	free := pt(d.rowPoint(10))
	drive := "Q:"
	if strings.EqualFold(filepath.VolumeName(root), drive) {
		drive = "R:"
	}
	other := drive + `\x.txt`
	x := filepath.Join(src, "x.txt")
	over := func(path string) dnd.Effect {
		t.Helper()
		done := make(chan dnd.Effect, 1)
		go func() {
			e, _ := tg.Over([]string{path}, 0, free)
			done <- e
		}()
		select {
		case e := <-done:
			return e
		case <-time.After(2 * time.Second):
			t.Fatalf("Over %s waits for the file system", path)
		}
		return dnd.None
	}

	sameDrive := dnd.Copy
	if strings.EqualFold(filepath.VolumeName(src), filepath.VolumeName(root)) {
		sameDrive = dnd.Move
	}
	if e := over(x); e != sameDrive {
		t.Fatalf("pending, %s: %v", x, e)
	}
	if e := over(other); e != dnd.Copy {
		t.Fatalf("pending, other drive: %v", e)
	}
	tg.Leave()
	if e := over(other); e != dnd.Copy {
		t.Fatalf("second drag: %v", e)
	}
	if v, f := vcalls.Load(), fcalls.Load(); v != 3 || f != 1 {
		t.Fatalf("queries: %d volumes, %d final paths", v, f)
	}

	// The answers come: one volume for all.
	close(release)
	d.waitFor("known volumes", func() bool { return over(other) == dnd.Move })
	// Answers hold for one drag: the next one asks anew.
	n := vcalls.Load()
	tg.Leave()
	over(other)
	if vcalls.Load() == n {
		t.Fatal("answers kept after the drag")
	}
}

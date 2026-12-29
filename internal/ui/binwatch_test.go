package ui

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/icons"
	"github.com/waringer/DuxNav/internal/job"
)

// binNotified counts the calls of notifyBinChanged (faked in TestMain).
var binNotified atomic.Int64

// setBinWait shortens the debouncing of the recycle bin's notifications.
func setBinWait(t *testing.T, quiet, maxWait time.Duration) {
	oq, om := binQuiet, binMaxWait
	binQuiet, binMaxWait = quiet, maxWait
	t.Cleanup(func() { binQuiet, binMaxWait = oq, om })
}

// until runs frames of d until cond holds, failing after a few seconds.
func until(t *testing.T, d *uiDriver, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out: %s", what)
		}
		time.Sleep(10 * time.Millisecond)
		d.frame()
	}
}

// A burst of pokes calls once, after it has been quiet; pokes that go on
// call at the latest every max.
func TestDebouncer(t *testing.T) {
	var n atomic.Int64
	d := &debouncer{quiet: 40 * time.Millisecond, max: 120 * time.Millisecond, f: func() { n.Add(1) }}
	d.quiet, d.max = time.Second, time.Hour // the five are one burst, however slow
	for range 5 {
		d.poke()
	}
	for end := time.Now().Add(20 * time.Second); n.Load() == 0 && time.Now().Before(end); {
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond)
	d.quiet, d.max = 40*time.Millisecond, 120*time.Millisecond
	if got := n.Load(); got != 1 {
		t.Fatalf("burst: %d calls", got)
	}
	n.Store(0)
	for end := time.Now().Add(20 * time.Second); n.Load() < 2 && time.Now().Before(end); {
		d.poke()
		time.Sleep(10 * time.Millisecond)
	}
	if got := n.Load(); got < 2 {
		t.Fatalf("ongoing pokes: %d calls", got)
	}
	d.stop()
}

// A notification of the watcher reads the recycle bin anew, once for a
// burst of them.
func TestRecycleBinWatch(t *testing.T) {
	d, items := binDriver(t, `C:\a.txt`)
	setBinWait(t, 50*time.Millisecond, time.Second)
	changed := make(chan func(), 1)
	old := watchRecycleBin
	watchRecycleBin = func(ctx context.Context, f func()) error {
		changed <- f
		<-ctx.Done()
		return nil
	}
	t.Cleanup(func() { watchRecycleBin = old })
	t.Cleanup(d.u.watchBin())
	notify := <-changed

	fakeBin(t, `C:\a.txt`, `C:\b.txt`) // another program recycled one more
	before := d.u.bin.changes
	for range 5 {
		notify()
	}
	until(t, d, "bin read anew", func() bool {
		l := d.u.lister()
		return !l.Loading && l.Len() == 2 && l.IndexOf(items[0]) < 0
	})
	time.Sleep(150 * time.Millisecond)
	d.settle()
	if got := d.u.bin.changes - before; got != 1 {
		t.Errorf("%d changes for one burst", got)
	}
}

// While reading the recycle bin hangs, changes do not read it anew (F5
// does); what changed is read once it answers.
func TestRecycleBinHangs(t *testing.T) {
	if !hasRecycleBin {
		t.Skip("no recycle bin on this platform")
	}
	var reads atomic.Int64
	old := binSource
	binSource = func(*Window) func(context.Context) ([]string, error) {
		return func(context.Context) ([]string, error) { reads.Add(1); return nil, nil }
	}
	t.Cleanup(func() { binSource = old })
	d := newDriver(t)
	d.u.Open(t.TempDir())
	d.settle()
	d.runLine("Go RECYCLEBIN")
	d.settle()
	n, changes := reads.Load(), d.u.bin.changes
	if n == 0 {
		t.Fatal("not read")
	}
	d.u.binHangs(true)
	d.u.binChanged()
	d.u.binChanged()
	d.settle()
	if got := reads.Load(); got != n {
		t.Errorf("read %d times while it hangs", got-n)
	}
	if got := d.u.bin.changes - changes; got != 2 {
		t.Errorf("icon asked for %d changes, want 2", got)
	}
	d.u.lister().Refresh()
	d.settle()
	if got := reads.Load(); got != n+1 {
		t.Errorf("refresh: read %d times, want 1", got-n)
	}
	d.u.binHangs(false)
	until(t, d, "bin read anew", func() bool { return reads.Load() == n+2 && !d.u.lister().Loading })
	d.u.binChanged()
	until(t, d, "bin read again", func() bool { return reads.Load() == n+3 })
}

// An error of reading the recycle bin shows as a dialog, also for emptying.
func TestRecycleBinReadError(t *testing.T) {
	if !hasRecycleBin {
		t.Skip("no recycle bin on this platform")
	}
	old := binSource
	binSource = func(*Window) func(context.Context) ([]string, error) {
		return func(context.Context) ([]string, error) { return nil, errors.New("the shell is not responding") }
	}
	t.Cleanup(func() { binSource = old })
	d := newDriver(t)
	d.u.Open(t.TempDir())
	d.settle()
	d.runLine("Go RECYCLEBIN")
	until(t, d, "dialog for the location", func() bool {
		return d.tq().IsOpen() && strings.Contains(d.tq().Text, "not responding")
	})
	if p := d.u.lister().Path; p == app.RecycleBin {
		t.Error("left the folder for a location that cannot be read")
	}
	d.key(key.NameReturn, 0)
	d.settle()
	if d.tq().IsOpen() {
		t.Fatal("dialog stays open")
	}
	d.u.runReported(d.gtx(), cmdTarget{p: d.u.pane(d.u.ws.Active)}, "Delete RECYCLEBIN")
	until(t, d, "dialog for emptying", func() bool {
		return d.tq().IsOpen() && strings.Contains(d.tq().Text, "not responding")
	})
}

// The icon of the recycle bin is asked anew after a change (full or
// empty), in the tree and for tabs; the old one shows until it is there.
func TestRecycleBinIcon(t *testing.T) {
	if !hasRecycleBin {
		t.Skip("no recycle bin on this platform")
	}
	d := newDriver(t)
	rec := &recIcons{}
	d.u.icons = icons.New(rec, d.u.invalidate)
	d.u.Open(t.TempDir())
	d.settle()
	px := int(d.u.th.IconSize)
	binKeys := func() (mods []int64) {
		for _, k := range rec.asked() {
			if k.Path == app.RecycleBin {
				mods = append(mods, k.Mod)
			}
		}
		return mods
	}
	node := &app.Node{Kind: app.NodeKnown, Path: app.RecycleBin}
	for _, icon := range []func(int) bool{
		func(px int) bool { return d.u.nodeIcon(node)(px).Ok },
		func(px int) bool { return d.u.locationIcon(app.RecycleBin)(px).Ok },
	} {
		// The key first, then the image: a few rounds.
		load := func() bool {
			for range 4 {
				if icon(px) {
					return true
				}
				waitIcons(t, d)
			}
			return false
		}
		start := len(binKeys())
		if !load() {
			t.Fatal("no icon")
		}
		d.u.binChanged()
		if !icon(px) {
			t.Error("no icon while the new one loads")
		}
		for range 4 {
			if icon(px) && d.u.bin.shown == d.u.bin.changes {
				break
			}
			waitIcons(t, d)
		}
		if d.u.bin.shown != d.u.bin.changes {
			t.Errorf("shown %d, changes %d", d.u.bin.shown, d.u.bin.changes)
		}
		got := binKeys()[start:]
		if len(got) == 0 || got[len(got)-1] != d.u.bin.changes {
			t.Errorf("asked %v, changes %d", got, d.u.bin.changes)
		}
	}
	// Other locations keep their key.
	k := icons.LocationKey(`C:\`)
	d.u.locationIcon(`C:\`)(px)
	waitIcons(t, d)
	for _, a := range rec.asked() {
		if a.Path == `C:\` && a != k {
			t.Errorf("key %+v", a)
		}
	}
}

// Jobs that change the recycle bin tell the shell (Explorer), others not.
func TestRecycleBinNotify(t *testing.T) {
	d, _ := binDriver(t, `C:\a.txt`)
	d.useQueue(&fakeRecycle{})
	for _, tc := range []struct {
		spec job.Spec
		want int64
	}{
		{job.Spec{Kind: job.Copy}, 0},
		{job.Spec{Kind: job.Recycle}, 1},
		{job.Spec{Kind: job.Delete, Bin: true}, 1},
	} {
		before, changes := binNotified.Load(), d.u.bin.changes
		d.u.jobDone(job.Info{Spec: tc.spec})
		d.settle()
		if tc.want > 0 {
			until(t, d, "notified", func() bool { return binNotified.Load() > before })
		} else {
			time.Sleep(50 * time.Millisecond)
		}
		if got := binNotified.Load() - before; got != tc.want {
			t.Errorf("%v: %d notifications", tc.spec.Kind, got)
		}
		if got := d.u.bin.changes - changes; got != tc.want {
			t.Errorf("%v: %d changes", tc.spec.Kind, got)
		}
	}
}

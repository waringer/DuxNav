package ui

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"gioui.org/io/pointer"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/vfs"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// heldListFS holds back the listing of one folder while a gate is set (hold);
// release lets the waiting and later listings through.
type heldListFS struct {
	local.FS
	blocked string
	g       *holdGate
}

type holdGate struct {
	mu   sync.Mutex
	gate chan struct{}
}

func (g *holdGate) hold() {
	g.mu.Lock()
	g.gate = make(chan struct{})
	g.mu.Unlock()
}

func (g *holdGate) release() {
	g.mu.Lock()
	if g.gate != nil {
		close(g.gate)
		g.gate = nil
	}
	g.mu.Unlock()
}

func (f heldListFS) List(ctx context.Context, dir string, out func([]vfs.Entry)) error {
	f.g.mu.Lock()
	gate := f.g.gate
	f.g.mu.Unlock()
	if gate != nil && app.SamePath(dir, f.blocked) {
		select {
		case <-gate:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return f.FS.List(ctx, dir, out)
}

// loadDriver starts a window on a folder with the subfolder "slow"; its
// listing waits while the returned gate holds.
func loadDriver(t *testing.T) (d *uiDriver, slow string, g *holdGate) {
	t.Helper()
	useToolbarsFile(t, "")
	root := t.TempDir()
	slow = filepath.Join(root, "slow")
	if err := os.Mkdir(slow, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(slow, "a.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	g = &holdGate{}
	old := localFS
	localFS = func() vfs.Provider { return heldListFS{blocked: slow, g: g} }
	t.Cleanup(func() { g.release(); localFS = old })
	d = newDriver(t)
	d.u.Start(nil, root)
	d.u.setTreeShown(false)
	d.settle()
	return d, slow, g
}

// lateFrame renders a frame after the threshold of the indicator.
func (d *uiDriver) lateFrame() {
	d.skew = busyCursorDelay + 50*time.Millisecond
	d.frame()
	d.skew = 0
}

// Opening a folder shows the bar, the scrim with the target and the tab
// mark once it loads for busyCursorDelay, not before; all go when it is
// loaded.
func TestLoadingIndicator(t *testing.T) {
	d, slow, g := loadDriver(t)
	l := d.u.lister()
	g.hold()
	l.Navigate(slow)
	d.frame()
	s := &d.tv().loading
	if s.bar || s.opening != "" || d.u.panes[0].tabs.BusyShown(0) {
		t.Fatalf("at once: bar %v, opening %q, tab %v", s.bar, s.opening, d.u.panes[0].tabs.BusyShown(0))
	}
	d.lateFrame()
	if !s.bar || s.opening != slow || !d.u.panes[0].tabs.BusyShown(0) {
		t.Fatalf("late: bar %v, opening %q, tab %v", s.bar, s.opening, d.u.panes[0].tabs.BusyShown(0))
	}
	// The text has its own box, below the header, within the list.
	list := d.u.panes[0].listRect
	if b := s.box; b.Empty() || b.Min.Y < d.tv().list.HeaderHeight() || b.Max.X > list.Dx() || b.Max.Y > list.Dy() {
		t.Fatalf("box %v in a list of %v", b, list.Size())
	}
	g.release()
	d.settle()
	d.lateFrame()
	if s.bar || s.opening != "" || d.u.panes[0].tabs.BusyShown(0) || l.Path != slow {
		t.Fatalf("loaded: bar %v, opening %q, tab %v, path %q", s.bar, s.opening, d.u.panes[0].tabs.BusyShown(0), l.Path)
	}
}

// Reloading the shown folder shows only the bar: no scrim over its own
// list.
func TestLoadingRefreshNoOverlay(t *testing.T) {
	d, slow, g := loadDriver(t)
	l := d.u.lister()
	l.Navigate(slow)
	d.settle()
	g.hold()
	l.Refresh()
	d.lateFrame()
	s := &d.tv().loading
	if !s.bar || s.opening != "" {
		t.Fatalf("refresh: bar %v, opening %q", s.bar, s.opening)
	}
}

// The inactive pane shows its own indicator; the pointer stays the arrow
// (only the active lister sets it).
func TestLoadingInactivePane(t *testing.T) {
	d, slow, g := loadDriver(t)
	other := d.u.ws.Panes[1].Lister()
	g.hold()
	other.Navigate(slow)
	if c := d.hover(d.rowPoint(0), busyCursorDelay+50*time.Millisecond); c != pointer.CursorDefault {
		t.Fatalf("pointer %v", c)
	}
	s := &d.u.view(other).loading
	if !s.bar || s.opening != slow || !d.u.panes[1].tabs.BusyShown(0) {
		t.Fatalf("other pane: bar %v, opening %q, tab %v", s.bar, s.opening, d.u.panes[1].tabs.BusyShown(0))
	}
}

package ui

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// holdOver lets a drag rest at p for about d, frame by frame.
func (d *uiDriver) holdOver(tg *dropTarget, paths []string, p image.Point, dur time.Duration) {
	end := time.Now().Add(dur)
	for time.Now().Before(end) {
		tg.Over(paths, 0, p)
		d.frame()
		time.Sleep(10 * time.Millisecond)
	}
	tg.Over(paths, 0, p)
	d.frame()
}

// holdUntil lets a drag rest at p, frame by frame, until ok.
func (d *uiDriver) holdUntil(tg *dropTarget, paths []string, p image.Point, what string, ok func() bool) {
	d.t.Helper()
	d.waitFor(what, func() bool {
		tg.Over(paths, 0, p)
		return ok()
	})
}

func TestDropAutoScroll(t *testing.T) {
	var names []string
	for i := range 200 {
		names = append(names, fmt.Sprintf("f%03d", i))
	}
	d := newFileDriver(t, names...)
	d.frame()
	src := t.TempDir()
	x := filepath.Join(src, "x.txt")
	os.WriteFile(x, nil, 0o644)
	tg := newDropTarget(d.u)
	tg.vol = fakeVolumes
	list := d.tv().list
	_, n := list.VisibleRows()
	pv := d.u.panes[0]
	lr := pv.listRect.Add(d.u.paneOrigin[0])

	// Over the middle: nothing scrolls.
	mid := pt(d.rowPoint(n / 2))
	d.holdOver(tg, []string{x}, mid, 100*time.Millisecond)
	if f, _ := list.VisibleRows(); f != 0 {
		t.Fatalf("scrolled from the middle: first %d", f)
	}

	// In the bottom edge zone: it scrolls.
	bottom := image.Pt(mid.X, lr.Max.Y-3)
	first := func() int { f, _ := list.VisibleRows(); return f }
	d.holdUntil(tg, []string{x}, bottom, "auto scroll at the bottom edge", func() bool { return first() > 2 })

	// Leaving stops it. The next frame still shows what was scrolled before.
	tg.Leave()
	d.frame()
	f1 := first()
	time.Sleep(100 * time.Millisecond)
	d.frame()
	d.frame()
	if f2 := first(); f2 != f1 {
		t.Fatalf("scrolled after leave: %d -> %d", f1, f2)
	}

	// The top edge scrolls back.
	top := image.Pt(mid.X, lr.Min.Y+int(d.u.th.RowHeight)+4+3)
	d.holdUntil(tg, []string{x}, top, "scroll at the top edge", func() bool { return first() < f1 })
	tg.Leave()
	d.frame()
}

func TestDropHoverOpen(t *testing.T) {
	defer func(old time.Duration) { hoverOpenDelay = old }(hoverOpenDelay)
	hoverOpenDelay = time.Hour

	d, root, src := dropDriver(t)
	os.Mkdir(filepath.Join(root, "sub", "inner"), 0o755)
	x := filepath.Join(src, "x.txt")
	tg := newDropTarget(d.u)
	tg.vol = fakeVolumes

	// A background tab becomes the current one.
	other := t.TempDir()
	d.u.ws.AddTab(0, other, -1, false)
	d.frame()
	d.frame()
	pv := d.u.panes[0]
	tab := widget.Center(pv.tabs.TabRect(1).Add(pv.tabsRect.Min)).Round()
	d.holdOver(tg, []string{x}, tab, 20*time.Millisecond) // too short
	if d.u.ws.Panes[0].Current != 0 {
		t.Fatal("tab selected before the delay")
	}
	hoverOpenDelay = 60 * time.Millisecond
	d.holdUntil(tg, []string{x}, tab, "hovered tab selected", func() bool { return d.u.ws.Panes[0].Current == 1 })
	tg.Leave()
	d.frame()
	tg.Leave()
	d.frame()
}

func TestDropHoverExpand(t *testing.T) {
	defer func(old time.Duration) { hoverOpenDelay = old }(hoverOpenDelay)
	hoverOpenDelay = 60 * time.Millisecond

	d, root := newTreeDriver(t, filepath.Join("sub", "inner"))
	x := filepath.Join(t.TempDir(), "x.txt")
	tg := newDropTarget(d.u)
	tg.vol = fakeVolumes
	// The tree follows the lister to root without expanding it.
	var sub *app.Node
	row := -1
	d.waitFor("root collapsed in the tree", func() bool {
		tm := d.u.tree.model
		for i := range tm.Len() {
			if n := tm.Node(i); app.SamePath(n.Path, root) && n.Expandable() && !n.Expanded {
				sub, row = n, i
				return true
			}
		}
		return false
	})
	// Not at the bottom edge, where hovering scrolls the tree away.
	d.u.tree.view.EnsureVisible(min(row+10, d.u.tree.model.Len()-1))
	d.frame()
	top, ok := d.u.treeRowTop(row)
	if !ok {
		t.Fatal("root not visible")
	}
	p := image.Pt(20, top+int(d.u.th.RowHeight)/2)
	d.holdUntil(tg, []string{x}, p, "hovered node expanded", func() bool { return sub.Expanded })

	// After leaving, nothing more opens.
	sub.Expanded = false
	tg.Leave()
	d.frame()
	time.Sleep(100 * time.Millisecond)
	d.frame()
	if sub.Expanded {
		t.Fatal("expanded after leave")
	}
}

func TestDropAutoScrollTree(t *testing.T) {
	d, _ := newTreeDriver(t, "a")
	x := filepath.Join(t.TempDir(), "x.txt")
	tg := newDropTarget(d.u)
	tg.vol = fakeVolumes
	v := d.u.tree.view
	v.EnsureVisible(0)
	d.frame()
	first, n := v.VisibleRows()
	if first != 0 || n >= d.u.tree.model.Len() {
		t.Skipf("the tree fits: %d rows, %d visible", d.u.tree.model.Len(), n)
	}
	bottom := image.Pt(20, 600-3) // the test window is 600 px high
	d.holdUntil(tg, []string{x}, bottom, "tree scrolled at the bottom edge", func() bool { f, _ := v.VisibleRows(); return f > 0 })
	tg.Leave()
	d.frame()
}

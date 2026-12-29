package ui

import (
	"image"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/icons"
	"github.com/waringer/DuxNav/internal/testtemp"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
	"github.com/waringer/DuxNav/internal/ui/widget"
	"github.com/waringer/DuxNav/internal/vfs"
)

// missingButton returns the window position of button i of the notice in
// pane pane (see layoutMissing).
func (d *uiDriver) missingButton(pane, i int) f32.Point {
	th := d.u.th
	l := d.u.ws.Panes[pane].Lister()
	gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	x := widget.ButtonsWidth(gtx, th, missingLabels(l)[:i])
	if i > 0 {
		x += gtx.Dp(8)
	}
	pv := &d.u.panes[pane]
	tv := d.u.view(l)
	at := pv.listRect.Min.Add(d.u.paneOrigin[pane]).Add(tv.missing.btnsAt).Add(image.Pt(x+10, gtx.Dp(th.BarHeight)/2))
	return f32.Pt(float32(at.X), float32(at.Y))
}

// A location that is not found shows the notice instead of the list, no
// dialog; its buttons retry, go up and close the tab (not the last one).
// The session keeps the location, the other pane stays usable.
func TestMissingNotice(t *testing.T) {
	config.SetDir(t.TempDir())
	t.Cleanup(func() { config.SetDir("") })
	root := t.TempDir()
	gone := filepath.Join(root, "gone")
	d := newDriver(t)
	d.u.Open(root)
	d.settle()
	pane := d.u.ws.Panes[0]
	l := d.u.lister()
	l.Restore(gone)
	d.settle()
	if !l.Missing || l.Path != gone || d.u.dlg.IsOpen() {
		t.Fatalf("missing %v, path %q, dialog %v", l.Missing, l.Path, d.u.dlg.IsOpen())
	}
	if s := d.u.status(l); s.Left != "not found" {
		t.Fatalf("status %q", s.Left)
	}
	if got := d.u.Snapshot().Panes[0].Tabs[0].Path; got != gone {
		t.Fatalf("session path %q", got)
	}

	// Close tab is greyed out for the only tab.
	if e := d.tv().missing.enabled[deniedButtons:]; !e[0] || !e[1] || e[2] {
		t.Fatalf("buttons enabled %v", e)
	}
	d.click(d.missingButton(0, 2))
	d.settle()
	if len(pane.Tabs) != 1 || d.u.dlg.IsOpen() {
		t.Fatalf("close the only tab: tabs %d, dialog %v", len(pane.Tabs), d.u.dlg.IsOpen())
	}

	// The other pane still works.
	p := d.rowPoint(0)
	p.X = d.paneX(1)
	d.clickMods(p, 0, false)
	d.settleFocus()
	if d.u.ws.Active != 1 {
		t.Fatalf("other pane: active %d", d.u.ws.Active)
	}

	// Retry once the folder is back.
	if err := os.Mkdir(gone, 0o755); err != nil {
		t.Fatal(err)
	}
	d.click(d.missingButton(0, 0))
	d.settle()
	if l.Missing || l.Path != gone || d.u.dlg.IsOpen() {
		t.Fatalf("retry: missing %v, path %q, dialog %v", l.Missing, l.Path, d.u.dlg.IsOpen())
	}

	// Go up opens the nearest parent that exists.
	if err := testtemp.Remove(gone); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	l.Restore(filepath.Join(root, "x", "deeper"))
	d.settle()
	d.click(d.missingButton(0, 1))
	d.settle()
	if x := filepath.Join(root, "x"); l.Missing || l.Path != x || d.u.dlg.IsOpen() {
		t.Fatalf("go up: missing %v, path %q, dialog %v", l.Missing, l.Path, d.u.dlg.IsOpen())
	}

	// Close tab closes a Missing tab that is not the last one.
	m := d.u.ws.AddTab(0, gone, -1, true)
	d.settle()
	if !m.Missing || len(pane.Tabs) != 2 || !d.u.view(m).missing.enabled[4] {
		t.Fatalf("second tab: missing %v, tabs %d, close enabled %v", m.Missing, len(pane.Tabs), d.u.view(m).missing.enabled[4])
	}
	d.click(d.missingButton(0, 2))
	d.settle()
	if len(pane.Tabs) != 1 || pane.Tabs[0] != l {
		t.Fatalf("close tab: tabs %d", len(pane.Tabs))
	}
}

// Navigating to a location that is not found shows the notice too, no
// dialog; a broken link adds its target as the reason.
func TestNavigateMissingNotice(t *testing.T) {
	config.SetDir(t.TempDir())
	t.Cleanup(func() { config.SetDir("") })
	root := t.TempDir()
	gone := filepath.Join(root, "gone")
	d := newDriver(t)
	d.u.Open(root)
	d.settle()
	l := d.u.lister()
	l.Navigate(gone)
	d.settle()
	if !l.Missing || l.Path != gone || d.u.dlg.IsOpen() || !l.CanBack() {
		t.Fatalf("missing %v, path %q, dialog %v, back %v", l.Missing, l.Path, d.u.dlg.IsOpen(), l.CanBack())
	}
	if r := missingReason(l); r != "" {
		t.Fatalf("reason %q", r)
	}
	// Set by the loader for a link (app tests); here only the line.
	l.BrokenLink = `X:\target`
	d.frame()
	if r := missingReason(l); r != `The link target X:\target does not exist` {
		t.Fatalf("broken link reason %q", r)
	}
	if s := d.u.status(l); s.Left != "not found" {
		t.Fatalf("status %q", s.Left)
	}
}

// A folder without the rights to list it shows the notice with its own
// title, icon and status, no dialog; its buttons work, and a link that led
// there is named.
func TestDeniedNotice(t *testing.T) {
	config.SetDir(t.TempDir())
	t.Cleanup(func() { config.SetDir("") })
	root := t.TempDir()
	sub := filepath.Join(root, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	old := localFS
	localFS = func() vfs.Provider { return denyListFS{deny: sub} }
	t.Cleanup(func() { localFS = old })
	d := newDriver(t)
	d.u.Open(root)
	d.settle()
	l := d.u.lister()
	l.Navigate(sub)
	d.settle()
	if !l.Denied || l.Path != sub || d.u.dlg.IsOpen() || d.tq().IsOpen() || !l.CanBack() {
		t.Fatalf("denied %v, path %q, dialog %v, question %v, back %v", l.Denied, l.Path, d.u.dlg.IsOpen(), d.tq().IsOpen(), l.CanBack())
	}
	if s := d.u.status(l); s.Left != "access denied" {
		t.Fatalf("status %q", s.Left)
	}
	if ti, ic, r := missingTitle(l), missingIcon(l), missingReason(l); ti != "Access denied" || ic != uiicons.ListDenied || r != "" {
		t.Fatalf("title %q, icon %q, reason %q", ti, ic, r)
	}
	if e := d.tv().missing.enabled[deniedButtons:]; !e[0] || !e[1] || e[2] {
		t.Fatalf("buttons enabled %v", e)
	}
	// Set by the loader for a link (app tests); here only the line.
	l.DeniedLink = `X:\link`
	d.frame()
	if r := missingReason(l); r != `Opened through the link X:\link` {
		t.Fatalf("link reason %q", r)
	}

	d.click(d.missingButton(0, 0)) // still denied
	d.settle()
	if !l.Denied || l.DeniedLink != "" || d.u.dlg.IsOpen() {
		t.Fatalf("retry: denied %v, link %q, dialog %v", l.Denied, l.DeniedLink, d.u.dlg.IsOpen())
	}
	d.click(d.missingButton(0, 1))
	d.settle()
	if l.Missing || l.Denied || l.Path != root || missingTitle(l) == "Access denied" {
		t.Fatalf("go up: missing %v, denied %v, path %q", l.Missing, l.Denied, l.Path)
	}
}

// A location that is not reachable shows the shell's disconnected drive
// icon and "not connected"; Go up opens This PC at once.
func TestUnreachableNotice(t *testing.T) {
	config.SetDir(t.TempDir())
	t.Cleanup(func() { config.SetDir("") })
	root := t.TempDir()
	d := newDriver(t)
	rec := &recIcons{}
	d.u.icons = icons.New(rec, d.u.invalidate)
	d.u.Open(root)
	d.settle()
	l := d.u.lister()
	// The app tests cover how a network error becomes Unreachable; here a
	// folder not found stands in for it (no network in tests).
	l.Restore(filepath.Join(root, "gone", "deeper"))
	d.settle()
	l.Unreachable = "The network path was not found."
	waitIcons(t, d)
	if !slices.Contains(rec.asked(), icons.DisconnectedDrive) || d.u.dlg.IsOpen() {
		t.Fatalf("asked %v, dialog %v", rec.asked(), d.u.dlg.IsOpen())
	}
	if s := d.u.status(l); s.Left != "not connected" {
		t.Fatalf("status %q", s.Left)
	}
	d.click(d.missingButton(0, 1))
	d.settle()
	if l.Missing || l.Unreachable != "" || l.Path != app.ThisPC || d.u.dlg.IsOpen() {
		t.Fatalf("go up: missing %v, unreachable %q, path %q, dialog %v", l.Missing, l.Unreachable, l.Path, d.u.dlg.IsOpen())
	}
}

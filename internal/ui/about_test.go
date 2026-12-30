package ui

import (
	"strings"
	"sync"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
	"github.com/waringer/DuxNav/internal/version"
)

// aboutButtonAt clicks the About button of the panel "Settings", left of ×.
func (d *uiDriver) clickAbout() {
	d.t.Helper()
	u := d.u
	pad, rowH := float32(u.th.Pad), float32(u.th.BarHeight)
	o := u.setPanel.origin
	d.click(f32.Pt(1000-pad-rowH-rowH/2, float32(o.Y)+pad+rowH/2))
	d.settleFocus()
}

// closeAbout presses the button left steps left of OK (the default) of the
// About dialog.
func (d *uiDriver) closeAbout(left int) {
	d.t.Helper()
	d.dialogIs(i18n.T(aboutTip))
	for range left {
		d.key(key.NameLeftArrow, 0)
	}
	d.key(key.NameReturn, 0)
	d.frame()
	d.settle()
	if d.u.dlg.IsOpen() {
		d.t.Fatalf("still open: %q", d.u.dlg.Title)
	}
}

// fakeOpener records what app.OpenURL opens.
type fakeOpener struct {
	mu     sync.Mutex
	opened []string
}

func (f *fakeOpener) got() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.opened...)
}

func useFakeOpener(t *testing.T) *fakeOpener {
	f := &fakeOpener{}
	app.SetFileOpener(func(p string) error {
		f.mu.Lock()
		f.opened = append(f.opened, p)
		f.mu.Unlock()
		return nil
	})
	t.Cleanup(func() { app.SetFileOpener(func(string) error { return nil }) })
	return f
}

// F1 in the list and in the tree, the command About and the button of the
// panel "Settings" show the About dialog; Copy puts the version on the
// clipboard, GitHub opens the repository, OK and Esc do neither.
func TestAbout(t *testing.T) {
	opener := useFakeOpener(t)
	d := newFileDriver(t, "a.txt")
	u := d.u

	d.key(key.NameF1, 0)
	d.dialogIs(i18n.T(aboutTip))
	if u.dlg.Body == nil {
		t.Fatal("no body")
	}
	text := strings.Join(aboutLines(), "\n")
	for _, s := range []string{version.Version(), version.GoVersion(), version.Target(), "github.com/waringer/DuxNav", version.License, "© 2026 Holger Wolff"} {
		if !strings.Contains(text, s) {
			t.Errorf("text %q lacks %q", text, s)
		}
	}
	if got := strings.Join(u.dlg.Buttons, ","); got != "Copy,GitHub,OK" {
		t.Fatalf("buttons %s", got)
	}
	d.closeAbout(2) // Copy
	if _, data, ok := d.router.WriteClipboard(); !ok || string(data) != version.Summary() {
		t.Fatalf("Copy: %q %v", data, ok)
	}
	if o := opener.got(); len(o) != 0 {
		t.Fatalf("Copy opened %v", o)
	}

	d.runLine("About")
	d.closeAbout(1) // GitHub
	d.waitFor("GitHub opened", func() bool { return len(opener.got()) > 0 })
	if o := opener.got(); len(o) != 1 || o[0] != version.Repo {
		t.Fatalf("GitHub opened %v", o)
	}
	if _, _, ok := d.router.WriteClipboard(); ok {
		t.Fatal("GitHub wrote the clipboard")
	}

	// In the tree.
	d.key("E", key.ModShortcut|key.ModShift)
	d.settleFocus()
	if !u.tree.focused {
		t.Fatal("no tree focus")
	}
	d.key(key.NameF1, 0)
	d.closeAbout(0) // OK
	d.key(key.NameF1, 0)
	d.dialogIs(i18n.T(aboutTip))
	d.key(key.NameEscape, 0)
	d.frame()
	d.settle()
	if u.dlg.IsOpen() {
		t.Fatal("Esc: still open")
	}

	// The button of the panel "Settings".
	d.key(key.NameEscape, 0) // back to the list
	d.settleFocus()
	d.openSettings()
	d.clickAbout()
	d.closeAbout(0)
	if !u.setPanel.show {
		t.Fatal("the panel closed")
	}
	if _, _, ok := d.router.WriteClipboard(); ok {
		t.Fatal("OK or Esc wrote the clipboard")
	}
	if o := opener.got(); len(o) != 1 {
		t.Fatalf("OK or Esc opened %v", o)
	}
}

// The About button of the panel "Settings" has a tooltip, inside the panel.
func TestAboutTip(t *testing.T) {
	d := newFileDriver(t, "a.txt")
	u := d.u
	d.openSettings()
	pad, rowH := float32(u.th.Pad), float32(u.th.BarHeight)
	o := u.setPanel.origin
	p := f32.Pt(1000-pad-rowH-rowH/2, float32(o.Y)+pad+rowH/2)
	d.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: p})
	d.frame()
	d.frame()
	tip := &u.setPanel.aboutTip
	if got := tip.Drawn(); got != "" {
		t.Fatalf("tip %q shown at once", got)
	}
	d.skew += 600 * time.Millisecond
	d.frame()
	if got := tip.Drawn(); got != i18n.T(aboutTip) {
		t.Fatalf("tip %q", got)
	}
	// Drawn in the coordinates of the button, at most its own width
	// right of it (the ×).
	w := u.th.TextWidth(layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}, i18n.T(aboutTip)) + 2*int(u.th.Pad)
	if x := tip.DrawnX(); x+w > 2*int(rowH) {
		t.Fatalf("tip at %d, width %d: past the panel", x, w)
	}
}

// A click on the link of the About dialog opens the repository and leaves
// the dialog open; the link shows the hand cursor.
func TestAboutLink(t *testing.T) {
	opener := useFakeOpener(t)
	d := newFileDriver(t, "a.txt")
	u := d.u
	d.key(key.NameF1, 0)
	d.dialogIs(i18n.T(aboutTip))
	r := u.about.linkAt.Add(u.dlg.BodyOrigin())
	if r.Dx() < 50 || r.Dy() < 5 {
		t.Fatalf("link at %v", r)
	}
	c := r.Min.Add(r.Size().Div(2))
	if got := d.hover(f32.Pt(float32(c.X), float32(c.Y)), 0); got != pointer.CursorPointer {
		t.Errorf("cursor %v on the link", got)
	}
	if !u.about.link.Hovered() {
		t.Error("link not hovered")
	}
	d.click(f32.Pt(float32(c.X), float32(c.Y)))
	d.waitFor("link opened", func() bool { return len(opener.got()) > 0 })
	if o := opener.got(); len(o) != 1 || o[0] != version.Repo {
		t.Fatalf("link opened %v", o)
	}
	if !u.dlg.IsOpen() {
		t.Fatal("the click closed the dialog")
	}
	// Beside the link: nothing.
	d.click(f32.Pt(float32(r.Max.X+20), float32(c.Y)))
	d.frame()
	if o := opener.got(); len(o) != 1 {
		t.Fatalf("click beside the link opened %v", o)
	}
	d.closeAbout(0)
}

// The About button shows the info circle (uiicons.TestDefault draws all).
func TestAboutIcon(t *testing.T) {
	if n, ok := uiicons.BuiltinName(uiicons.About); !ok || n != "info-circle" {
		t.Fatalf("icon %q %v", n, ok)
	}
}

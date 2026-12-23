package ui

import (
	"image"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	dwidget "github.com/waringer/DuxNav/internal/ui/widget"
)

// restOnName lets the mouse rest on the name of row i beyond the delay and
// returns the tip.
func (d *uiDriver) restOnName(i int) string {
	d.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: d.rowPoint(i)})
	d.frame()
	d.frame()
	return d.restOn()
}

func (d *uiDriver) restOn() string {
	d.skew += 600 * time.Millisecond
	d.frame()
	d.frame()
	s, _ := d.tv().list.TipShown()
	return s
}

// The list shows a cut name in full, inside the window; not under a menu or
// a dialog, nor while files are dragged over the window.
func TestNameTip(t *testing.T) {
	long := strings.Repeat("long name ", 18) + ".txt"
	d := newFileDriver(t, "a", long)
	if s := d.restOnName(0); s != "" {
		t.Fatalf("tip %q over a short name", s)
	}
	if s := d.restOnName(1); s != long {
		t.Fatalf("tip %q", s)
	}
	_, r := d.tv().list.TipShown()
	pv := d.u.pane(0).pv
	r = r.Add(d.u.paneOrigin[0]).Add(pv.listRect.Min)
	if r.Min.X < 0 || r.Max.X > 1000 || r.Max.Y > 600 {
		t.Errorf("tip %v leaves the window", r)
	}
	if r.Max.X <= pv.listRect.Max.X+d.u.paneOrigin[0].X && r.Dy() > d.tv().list.HeaderHeight() {
		t.Errorf("tip %v breaks inside the list instead of the window", r)
	}

	d.clickMods(d.rowPoint(1), 0, true)
	if !d.u.menu.IsOpen() {
		t.Fatal("no menu")
	}
	d.restOnName(0)
	if s := d.restOnName(1); s != "" {
		t.Errorf("tip %q over the menu", s)
	}
	d.u.menu.Close()

	d.restOnName(0)
	if s := d.restOnName(1); s != long {
		t.Fatalf("tip %q after the menu", s)
	}
	for name, block := range map[string]func(on bool){
		"menu key": func(on bool) { // the mouse rests on the name
			if on {
				d.key(key.NameF10, key.ModShift)
			} else {
				d.u.menu.Close()
			}
			if d.u.menu.IsOpen() != on {
				t.Fatalf("menu open %v, want %v", !on, on)
			}
			// The menu takes the pointer from the list only with the
			// next frame.
			if got := d.u.tipsBlocked(d.u.pane(0)); got != on {
				t.Errorf("tips blocked %v with the menu open %v", got, on)
			}
		},
		"dialog": func(on bool) {
			if on {
				d.u.dlg.Show(0)
			} else {
				d.u.dlg.Close()
				d.u.focusList = true // as after an answer; the menu key needs it
			}
		},
		"drag":        func(on bool) { d.u.hover.active, d.u.hover.at = on, f32.Pt(5, 5).Round() },
		"missing":     func(on bool) { d.u.lister().Missing = on },
		"suggestions": d.suggestOver,
		"question":    d.askOver,
	} {
		block(true)
		d.frame()
		if s, _ := d.tv().list.TipShown(); s != "" {
			t.Errorf("%s: tip %q", name, s)
		}
		block(false)
		d.frame()
		d.restOnName(0) // a cover may have taken the pointer
		if s := d.restOnName(1); s != long {
			t.Errorf("%s: no tip after it (%q)", name, s)
		}
	}
}

// suggestOver opens the suggestions of the path bar of the active lister, or
// ends the editing.
func (d *uiDriver) suggestOver(on bool) {
	d.t.Helper()
	if !on {
		d.tv().crumb.StopEdit()
		d.u.focusList = true
		return
	}
	d.u.focusList = true
	d.frame()
	d.frame()
	d.key("L", key.ModShortcut)
	d.frame()
	d.typeText(filepath.VolumeName(d.u.lister().Path) + `\`)
	d.waitFor("suggestions", func() bool { d.frame(); s, _ := d.tv().crumb.Suggestions(); return len(s) > 0 })
}

// askOver opens a question of the active tab, or takes it back.
func (d *uiDriver) askOver(on bool) {
	if on {
		d.u.askTabKey(d.u.lister(), "test", dwidget.Dialog{Title: "Q", Text: "q", Buttons: []string{"OK"}}, 0, nil)
	} else {
		d.u.withdrawTab(d.u.lister(), "test")
	}
}

// The tips of one lister reach over the other: none while that one shows a
// question or suggestions, but what a hidden tab shows does not count.
func TestNameTipOtherLister(t *testing.T) {
	d := newFileDriver(t, "a")
	u := d.u
	d.runOK("Set DUAL=on")
	d.settle()
	if u.ws.Active != 0 || !u.ws.Visible(1) {
		t.Fatal("not two listers")
	}
	other := u.pane(1)
	blocked := func(want bool, what string) {
		t.Helper()
		if l, nav := u.tipsBlocked(u.pane(0)), u.navTipsBlocked(); l != want || nav != want {
			t.Errorf("%s: list %v, tree and tabs %v, want %v", what, l, nav, want)
		}
	}
	blocked(false, "nothing open")
	u.askTabKey(other.l, "test", dwidget.Dialog{Title: "Q", Buttons: []string{"OK"}}, 0, nil)
	blocked(true, "question of the other lister")
	u.setPanel.show = true
	blocked(false, "a panel in place of the listers")
	u.setPanel.show = false
	d.runOK("Set DUAL=off")
	blocked(false, "other lister hidden")
	d.runOK("Set DUAL=on")
	u.withdrawTab(other.l, "test")
	blocked(false, "question gone")
	f := other.tv.crumb.Field()
	f.SetSuggestions([]dwidget.Suggestion{{Path: "x"}})
	blocked(true, "suggestions of the other lister")
	f.CloseSuggestions()
	blocked(false, "suggestions gone")
}

// Tree and tabs show a cut name in full, up to the window's edges; not under
// a menu or a dialog, nor while files are dragged over the window.
func TestNavNameTip(t *testing.T) {
	long := strings.TrimSpace(strings.Repeat("long name ", 9))
	d, root := newTreeDriver(t, long)
	d.u.Open(filepath.Join(root, long))
	d.settle()
	d.waitFor("tree", d.treeOn(filepath.Join(root, long)))
	view, tabs := d.u.tree.view, &d.u.panes[0].tabs
	win := image.Rect(0, 0, 1000, 600)

	row := d.treeLabelPoint(d.u.tree.model.Cursor)
	r := tabs.TabRect(d.u.ws.Panes[0].Current)
	org := d.u.paneOrigin[0].Add(d.u.panes[0].tabsRect.Min)
	r = r.Add(org)
	tab := f32.Pt(float32(r.Min.X+20), float32(r.Min.Y+r.Dy()/2))
	for name, c := range map[string]struct {
		at    f32.Point
		org   image.Point
		want  string
		shown func() (string, image.Rectangle)
	}{
		"tree": {row, image.Pt(0, d.u.treeRowsTop()), long, view.TipShown},
		"tab":  {tab, org, tabLabel(filepath.Join(root, long), d.u.settings.Tabs.DriveInLabel()), tabs.NameTipShown},
	} {
		rest := func() string {
			for _, p := range []f32.Point{f32.Pt(500, 300), c.at} {
				d.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: p})
				d.frame()
				d.frame()
			}
			d.restOn()
			s, _ := c.shown()
			return s
		}
		if s := rest(); s != c.want {
			t.Fatalf("%s: tip %q", name, s)
		}
		_, r := c.shown()
		if r = r.Add(c.org); !r.In(win) || r.Dy() > 2*int(d.u.th.RowHeight) {
			t.Errorf("%s: tip %v, want in the window on one line", name, r)
		}
		for what, block := range map[string]func(on bool){
			"dialog": func(on bool) {
				if on {
					d.u.dlg.Show(0)
				} else {
					d.u.dlg.Close()
				}
			},
			"drag":        func(on bool) { d.u.hover.active, d.u.hover.at = on, image.Pt(5, 5) },
			"suggestions": d.suggestOver,
			"question":    d.askOver,
		} {
			block(true)
			d.frame()
			if s, _ := c.shown(); s != "" {
				t.Errorf("%s, %s: tip %q", name, what, s)
			}
			block(false)
			d.frame()
			if s := rest(); s != c.want {
				t.Errorf("%s, %s: no tip after it (%q)", name, what, s)
			}
		}
	}
	if view.TipRoom != win.Sub(image.Pt(0, d.u.treeRowsTop())) || tabs.TipRoom != win.Sub(org) {
		t.Errorf("rooms %v, %v do not span the window", view.TipRoom, tabs.TipRoom)
	}
}

//go:build windows

package ui

import (
	"errors"
	"image"
	"slices"
	"testing"
	"time"

	"gioui.org/layout"

	"github.com/waringer/DuxNav/internal/platform/shell"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

var (
	extA = shell.Extension{ID: "{A}", Name: "Ext A"}
	extB = shell.Extension{ID: "{B}", Name: "Ext B"}
	extC = shell.Extension{ID: "{C}", Name: "Ext C"}
	exts = []shell.Extension{extA, extB, extC}

	sep = shell.Item{Separator: true, Cmd: -1}

	baseItems = []shell.Item{{Label: "First", Cmd: 1}, sep, {Label: "Second", Cmd: 2}, sep, {Label: "Third", Cmd: 3}}
)

func cmd(label string) []shell.Item { return []shell.Item{{Label: label, Cmd: 4}} }

func (d *uiDriver) labelsAre(what string, want ...string) {
	d.t.Helper()
	if got := d.menuLabels(0); !slices.Equal(got, want) {
		d.t.Fatalf("%s: %q, want %q", what, got, want)
	}
}

// item returns the entry of m with label.
func item(t *testing.T, m *widget.Menu, label string) widget.MenuItem {
	t.Helper()
	i := slices.IndexFunc(m.Items, func(it widget.MenuItem) bool { return it.Label == label })
	if i < 0 {
		t.Fatalf("no entry %q", label)
	}
	return m.Items[i]
}

// What the extensions say in time comes with the base menu as a block after
// its first group, in the order of the shell; until then nothing is shown.
func TestShellParts(t *testing.T) {
	d, f := fakeShellDriver(t)
	shellGather = time.Minute
	m := d.ownMenu()
	q := f.next(t)
	base, a, c := &fakeMenu{}, &fakeMenu{}, &fakeMenu{}
	q.base(base, baseItems, exts, nil)
	q.part(extC, c, []shell.Item{{Label: "C1", Cmd: 5}, sep, {Label: "C2", Cmd: 6}}, nil)
	q.part(extB, nil, nil, nil)
	d.frame()
	d.labelsAre("waiting", "Own", "-", shellLoading)
	q.part(extA, a, cmd("A"), nil)
	d.frame()
	d.labelsAre("shown", "Own", "-", "First", "-", "A", "C1", "-", "C2", "-", "Second", "-", "Third")

	// The commands go to the menu they came from.
	for _, l := range []string{"C2", "A", "Third"} {
		d.u.menuActs[item(t, m, l).ID](layout.Context{})
	}
	if !slices.Equal(c.ran, []int{6}) || !slices.Equal(a.ran, []int{4}) || !slices.Equal(base.ran, []int{3}) {
		t.Errorf("invoked %v %v %v", c.ran, a.ran, base.ran)
	}
	d.u.menu.Close()
	d.frame()
	if !base.closed || !a.closed || !c.closed || d.u.native.menus != nil {
		t.Error("menus not closed")
	}
}

// A base menu without groups has the block at its end; one without entries
// has it alone.
func TestShellPartsPlace(t *testing.T) {
	for _, c := range []struct {
		items []shell.Item
		want  []string
	}{
		{cmd("Only"), []string{"Own", "-", "Only", "-", "A"}},
		{nil, []string{"Own", "-", "A"}},
		{[]shell.Item{{Label: "Open", Verb: "open", Cmd: 1}, sep, {Label: "X", Cmd: 2}}, []string{"Own", "-", "A", "-", "X"}},
	} {
		d, f := fakeShellDriver(t)
		d.ownMenu()
		q := f.next(t)
		q.base(&fakeMenu{}, c.items, []shell.Extension{extA}, nil)
		q.part(extA, &fakeMenu{}, cmd("A"), nil)
		d.frame()
		d.labelsAre("block", c.want...)
	}
}

// Without extensions the base menu waits for nothing.
func TestShellPartsNone(t *testing.T) {
	d, f := fakeShellDriver(t)
	shellGather = time.Minute
	d.ownMenu()
	f.next(t).base(&fakeMenu{}, cmd("Only"), nil, nil)
	d.frame()
	d.labelsAre("shown", "Own", "-", "Only")
}

// Late extensions come below everything else in the order they answer; what
// is missing is said there, by name after a while.
func TestShellPartsLate(t *testing.T) {
	d, f := fakeShellDriver(t)
	shellGather = 10 * time.Millisecond
	m := d.ownMenu()
	q := f.next(t)
	q.base(&fakeMenu{}, baseItems, exts, nil)
	shown := []string{"Own", "-", "First", "-", "Second", "-", "Third", "-"}
	d.waitFor("the base menu", func() bool { return len(m.Items) > 3 })
	d.labelsAre("shown", append(slices.Clone(shown), shellLoading)...)
	if it := m.Items[len(m.Items)-1]; !it.Disabled || it.ID != -1 {
		t.Errorf("hint %+v", it)
	}

	f.busyExt.Store(extC.ID)
	d.waitFor("the hints", func() bool { return hint(m) == "" })
	d.waitFor("all hints", func() bool { return len(m.Items) == len(shown)+3 })
	hintA, hintB := "Ext A is not responding…", "Ext B is not responding…"
	hintC := "Waiting for a command of Ext C…"
	d.labelsAre("hints", append(slices.Clone(shown), hintA, hintB, hintC)...)

	q.part(extB, &fakeMenu{}, cmd("B"), nil)
	d.frame()
	d.labelsAre("B", append(slices.Clone(shown), "B", "-", hintA, hintC)...)
	a := &fakeMenu{}
	q.part(extA, a, []shell.Item{{Label: "A", Cmd: -1, Sub: 7}}, nil)
	d.frame()
	d.labelsAre("A", append(slices.Clone(shown), "B", "-", "A", "-", hintC)...)

	// A submenu of an extension names it, too.
	sub := item(t, m, "A").Sub
	sub.Load(sub)
	d.waitFor("the submenu's hint", func() bool { return sub.Wait == hintA })

	q.part(extC, nil, nil, errors.New("gone"))
	d.frame()
	d.labelsAre("end", append(slices.Clone(shown), "B", "-", "A")...)
	time.Sleep(3 * shellPoll)
	d.frame()
	d.labelsAre("afterwards", append(slices.Clone(shown), "B", "-", "A")...)
}

// What comes for a menu that is closed is released and changes nothing.
func TestShellPartsGone(t *testing.T) {
	d, f := fakeShellDriver(t)
	shellGather = 20 * time.Millisecond
	m := d.ownMenu()
	q := f.next(t)
	base, a := &fakeMenu{}, &fakeMenu{}
	q.base(base, baseItems, exts, nil)
	d.frame()
	d.u.menu.Close()
	d.frame()
	if !base.closed || q.ctx.Err() == nil {
		t.Error("the base menu or the query stays")
	}
	q.part(extA, a, cmd("A"), nil)
	d.frame()
	if !a.closed || d.u.native.menus != nil {
		t.Error("late part not released")
	}
	time.Sleep(3 * shellGather)
	d.frame()
	if len(m.Items) != 3 {
		t.Errorf("closed menu changed: %+v", m.Items)
	}
}

// Late parts do not move the entries, also in a menu that opened upwards,
// unless there is no room.
func TestShellPartsStay(t *testing.T) {
	d, f := fakeShellDriver(t)
	shellGather = 10 * time.Millisecond
	m := d.ownMenuAt(image.Pt(100, 450))
	q := f.next(t)
	q.base(&fakeMenu{}, append(slices.Clone(baseItems), cmd("4")[0], cmd("5")[0], cmd("6")[0]), exts, nil)
	d.waitFor("the base menu", func() bool { return len(m.Items) > 3 })
	d.frame()
	r := d.u.menu.Rect(0)
	if r.Max.Y > 460 {
		t.Fatalf("not upwards: %v", r)
	}
	q.part(extA, &fakeMenu{}, cmd("A"), nil)
	d.frame()
	d.frame()
	if got := d.u.menu.Rect(0); got.Min.Y != r.Min.Y || got.Max.Y <= r.Max.Y {
		t.Errorf("from %v to %v", r, got)
	}
	var many []shell.Item
	for range 10 {
		many = append(many, cmd("B")...)
	}
	q.part(extB, &fakeMenu{}, many, nil)
	d.frame()
	d.frame()
	if got := d.u.menu.Rect(0); got.Max.Y != 600 || got.Min.Y < 0 {
		t.Errorf("without room %v", got)
	}
}

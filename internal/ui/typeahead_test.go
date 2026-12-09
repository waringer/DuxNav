package ui

import (
	"slices"
	"testing"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
)

// With typeAhead "jump", typing moves the cursor instead of filtering; the
// prefix lasts a second, a repeated letter goes on, Backspace and Esc edit
// the prefix first.
func TestTypeAheadJump(t *testing.T) {
	d := newFileDriver(t, "alpha", "apple", "beta", "bravo", "banana")
	d.u.settings.Lister.TypeAhead = app.TypeAheadJump
	d.settleFocus()
	l, tv := d.u.lister(), d.tv()
	at := func() string { return l.Entry(l.Cursor).Name }
	expire := func() { tv.jumpAt = tv.jumpAt.Add(-typeAheadTimeout) }

	d.typeText("b")
	if at() != "banana" || l.Filter != "" || l.Len() != 5 || !slices.Equal(l.SelectedNames(), []string{"banana"}) {
		t.Fatalf("b: %q filter %q", at(), l.Filter)
	}
	d.typeText("e")
	if at() != "beta" || tv.jump != "be" {
		t.Fatalf("be: %q prefix %q", at(), tv.jump)
	}
	expire()
	d.typeText("b")
	d.typeText("b")
	if at() != "banana" || tv.jump != "bb" { // from beta: bravo, then around to banana
		t.Fatalf("b b: %q", at())
	}
	expire()
	d.typeText("ap")
	if at() != "apple" {
		t.Fatalf("ap: %q", at())
	}
	d.typeText("x") // no match: stays
	if at() != "apple" || tv.jump != "apx" {
		t.Fatalf("apx: %q", at())
	}
	path := l.Path
	d.key(key.NameDeleteBackward, 0)
	if tv.jump != "ap" || l.Path != path {
		t.Fatalf("backspace: %q, path %q", tv.jump, l.Path)
	}
	d.key(key.NameEscape, 0)
	if tv.jump != "" || l.SelFiles != 1 {
		t.Fatalf("esc: prefix %q, %d selected", tv.jump, l.SelFiles)
	}
	// Without a prefix Backspace goes up again.
	d.key(key.NameDeleteBackward, 0)
	d.settle()
	if l.Path == path {
		t.Fatal("backspace without prefix must go up")
	}
}

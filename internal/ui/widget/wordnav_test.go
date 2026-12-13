package widget

import (
	"image"
	"slices"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/waringer/DuxNav/internal/ui/theme"
)

// stops follows Ctrl+→ (dir 1) or Ctrl+← (dir -1) from from to the end of s.
func stops(s string, from, dir int) []int {
	rs := []rune(s)
	var out []int
	for p := from; ; {
		q := wordStop(rs, p, dir)
		if q == p {
			return out
		}
		out = append(out, q)
		p = q
	}
}

func TestWordStop(t *testing.T) {
	for _, tt := range []struct {
		s         string
		fwd, back []int
	}{
		{"my-file_v2.txt", []int{2, 3, 7, 8, 10, 11, 14}, []int{11, 10, 8, 7, 3, 2, 0}},
		{`C:\Users\x`, []int{1, 3, 8, 9, 10}, []int{9, 8, 3, 1, 0}},
		{"a  b", []int{3, 4}, []int{3, 0}},
		{"  a", []int{2, 3}, []int{2, 0}},
		{"ab \ncd", []int{4, 6}, []int{4, 0}},
		{"Größe-Ä.txt", []int{5, 6, 7, 8, 11}, []int{8, 7, 6, 5, 0}},
		{"", nil, nil},
	} {
		n := len([]rune(tt.s))
		if got := stops(tt.s, 0, 1); !slices.Equal(got, tt.fwd) {
			t.Errorf("%q forward: %v, want %v", tt.s, got, tt.fwd)
		}
		if got := stops(tt.s, n, -1); !slices.Equal(got, tt.back) {
			t.Errorf("%q backward: %v, want %v", tt.s, got, tt.back)
		}
	}
}

func TestWordSpan(t *testing.T) {
	rs := []rune("my-file_v2.txt")
	for _, tt := range []struct{ i, lo, hi int }{
		{0, 0, 2}, {2, 2, 3}, {5, 3, 7}, {7, 7, 8}, {9, 8, 10}, {10, 10, 11}, {13, 11, 14}, {99, 11, 14},
	} {
		if lo, hi := wordSpan(rs, tt.i); lo != tt.lo || hi != tt.hi {
			t.Errorf("wordSpan(%d) = %d,%d, want %d,%d", tt.i, lo, hi, tt.lo, tt.hi)
		}
	}
}

func TestWordKey(t *testing.T) {
	ctrl := key.ModShortcutAlt
	press := func(name key.Name, m key.Modifiers) key.Event {
		return key.Event{Name: name, Modifiers: m, State: key.Press}
	}
	var ed widget.Editor
	ed.SingleLine = true
	ed.SetText("my-file_v2.txt")
	ed.SetCaret(0, 0)
	if ok, _ := WordKey(&ed, press(key.NameRightArrow, 0)); ok {
		t.Fatal("a plain → is no word key")
	}
	WordKey(&ed, press(key.NameRightArrow, ctrl))
	if a, b := ed.Selection(); a != 2 || b != 2 {
		t.Fatalf("Ctrl+→: %d,%d, want 2,2", a, b)
	}
	WordKey(&ed, press(key.NameRightArrow, ctrl|key.ModShift))
	WordKey(&ed, press(key.NameRightArrow, ctrl|key.ModShift))
	if got := ed.SelectedText(); got != "-file" {
		t.Fatalf("Ctrl+Shift+→ twice selected %q, want -file", got)
	}
	ed.SetCaret(7, 7)
	if _, changed := WordKey(&ed, press(key.NameDeleteBackward, ctrl)); !changed || ed.Text() != "my-_v2.txt" {
		t.Fatalf("Ctrl+Backspace: %q (changed %v), want my-_v2.txt", ed.Text(), changed)
	}
	if _, changed := WordKey(&ed, press(key.NameDeleteForward, ctrl)); !changed || ed.Text() != "my-v2.txt" {
		t.Fatalf("Ctrl+Delete: %q, want my-v2.txt", ed.Text())
	}
	ed.SetCaret(5, 3) // "v2" selected
	WordKey(&ed, press(key.NameDeleteForward, ctrl))
	if ed.Text() != "my-.txt" {
		t.Fatalf("Ctrl+Delete on a selection: %q, want my-.txt", ed.Text())
	}
	ed.ReadOnly = true
	if _, changed := WordKey(&ed, press(key.NameDeleteBackward, ctrl)); changed || ed.Text() != "my-.txt" {
		t.Fatalf("read-only: %q changed %v", ed.Text(), changed)
	}
}

// The path field moves by parts with Ctrl+← (stopping at backslashes)
// and deletes them with Ctrl+Backspace; it reports the change like typing.
func TestPathFieldWordKeys(t *testing.T) {
	th := theme.New("")
	var f PathField
	var router input.Router
	var ops op.Ops
	frame := func() {
		ops.Reset()
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Exact(image.Pt(400, 24)), Now: time.Now(), Source: router.Source()}
		f.Layout(gtx, th)
		router.Frame(gtx.Ops)
	}
	keyPress := func(name key.Name, m key.Modifiers) {
		router.Queue(key.Event{Name: name, Modifiers: m, State: key.Press},
			key.Event{Name: name, Modifiers: m, State: key.Release})
		frame()
	}
	f.Start(`C:\Users\x`)
	frame()
	frame()
	f.editor.SetCaret(10, 10)
	keyPress(key.NameLeftArrow, key.ModShortcutAlt)
	if a, b := f.editor.Selection(); a != 9 || b != 9 {
		t.Fatalf("Ctrl+←: caret %d,%d, want 9", a, b)
	}
	keyPress(key.NameLeftArrow, key.ModShortcutAlt)
	if a, _ := f.editor.Selection(); a != 8 {
		t.Fatalf("second Ctrl+←: caret %d, want 8 (the backslash)", a)
	}
	keyPress(key.NameDeleteBackward, key.ModShortcutAlt)
	if got := f.Text(); got != `C:\\x` {
		t.Fatalf("Ctrl+Backspace: %q, want C:\\\\x", got)
	}
}

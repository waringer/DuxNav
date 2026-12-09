package ui

import (
	"io"
	"strings"
	"testing"

	"gioui.org/io/key"
	"gioui.org/io/transfer"
)

// The editors take the CUA clipboard keys: Ctrl+Insert copies,
// Shift+Delete cuts, Shift+Insert pastes (Rj2). The test router keeps the
// clipboard; the real one is not touched.
func TestEditorCUAKeys(t *testing.T) {
	d := newFileDriver(t, "abc.txt", "abd.txt", "xyz.txt")
	l := d.u.lister()
	d.typeText("a")
	d.typeText("bc")
	if l.Filter != "abc" {
		t.Fatalf("filter %q", l.Filter)
	}
	clip := func() string {
		_, b, ok := d.router.WriteClipboard()
		if !ok {
			return ""
		}
		return string(b)
	}

	d.key("A", key.ModShortcut) // select all in the field
	d.key(key.NameInsert, key.ModShortcut)
	if got := clip(); got != "abc" || l.Filter != "abc" {
		t.Fatalf("ctrl+insert: clipboard %q, filter %q", got, l.Filter)
	}

	d.key(key.NameEnd, 0)
	d.key(key.NameLeftArrow, key.ModShift) // select "c"
	d.key(key.NameDeleteForward, key.ModShift)
	if got := clip(); got != "c" || l.Filter != "ab" {
		t.Fatalf("shift+delete: clipboard %q, filter %q", got, l.Filter)
	}

	d.key(key.NameInsert, key.ModShift)
	if !d.router.ClipboardRequested() {
		t.Fatal("shift+insert did not ask for the clipboard")
	}
	d.router.Queue(transfer.DataEvent{Type: "application/text", Open: func() io.ReadCloser {
		return io.NopCloser(strings.NewReader("d"))
	}})
	d.frame()
	if l.Filter != "abd" || l.Len() != 1 {
		t.Fatalf("shift+insert: filter %q, %v", l.Filter, viewNamesUI(d))
	}
}

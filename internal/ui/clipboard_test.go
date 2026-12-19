package ui

import (
	"path/filepath"
	"testing"
	"time"

	"gioui.org/io/key"
)

// TestClipboardOffUIThread: while another program holds the clipboard
// open, cut, paste and paste as shortcut return at once (the frames go on)
// and take effect once it is free. Calls queued while held run in order.
func TestClipboardOffUIThread(t *testing.T) {
	d, dest := dualFileDriver(t, "a.txt")
	src := d.u.lister().Path
	fc := testClip(t)
	quick := func(what string, f func()) {
		t.Helper()
		start := time.Now()
		f()
		if took := time.Since(start); took > time.Second {
			t.Fatalf("%s waited for the clipboard: %v", what, took)
		}
	}

	// Ctrl+X: written and marked as cut only once the clipboard is free.
	release := fc.holdOpen()
	quick("Ctrl+X", func() { d.key("X", key.ModShortcut) })
	if fc.Available().Files {
		t.Fatal("written while the clipboard was held")
	}
	release()
	d.waitFor("cut", func() bool { return d.u.cut.has(filepath.Join(src, "a.txt")) })

	// Ctrl+V in the other lister moves the cut file and then empties the
	// clipboard.
	d.key(key.NameTab, 0)
	d.settleFocus()
	release = fc.holdOpen()
	quick("Ctrl+V", func() { d.key("V", key.ModShortcut) })
	release()
	d.waitFor("a.txt moved", func() bool {
		return exists(filepath.Join(dest, "a.txt")) && !exists(filepath.Join(src, "a.txt"))
	})
	d.waitFor("clipboard emptied", func() bool { return !fc.Available().Files })
	// Until the file was looked up after the job, the row is its placeholder,
	// which Ctrl+C does not copy.
	d.waitFor("a.txt listed", func() bool {
		l := d.u.lister()
		i := l.IndexOf("a.txt")
		return i >= 0 && !l.Busy(i)
	})

	// Ctrl+C here and Ctrl+V in the first lister, both while held: the
	// paste reads what the copy wrote.
	release = fc.holdOpen()
	quick("Ctrl+C", func() { d.key("C", key.ModShortcut) })
	d.key(key.NameTab, 0)
	d.settleFocus()
	quick("Ctrl+V", func() { d.key("V", key.ModShortcut) })
	release()
	d.waitFor("a.txt copied back", func() bool { return exists(filepath.Join(src, "a.txt")) })

	// Ctrl+Shift+V.
	release = fc.holdOpen()
	quick("Ctrl+Shift+V", func() { d.key("V", key.ModShortcut|key.ModShift) })
	release()
	d.waitFor("the shortcut", func() bool {
		m, _ := filepath.Glob(filepath.Join(src, "*.lnk"))
		return len(m) == 1
	})
}

package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// TestBackKeepsPlace: Back and Up put the list as it was when the folder
// was left: the cursor on its entry, its line at the same place (it went
// to the bottom edge before, and in big tiles one clicked the wrong one).
func TestBackKeepsPlace(t *testing.T) {
	root := t.TempDir()
	for i := range 80 {
		if err := os.Mkdir(filepath.Join(root, fmt.Sprintf("d%03d", i)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	d := newDriver(t)
	d.u.Open(root)
	d.settle()
	for _, view := range []string{"large", "details"} {
		d.run("Set VIEW=" + view)
		d.settle()
		for _, back := range []string{"Go BACK", "Go UP"} {
			l := d.u.lister()
			l.Click(50, false, false) // to the bottom edge
			d.settle()
			d.wheel(d.itemPoint(50), 45, 0) // away from it
			before, ok := d.tv().list.ItemTop(50)
			if !ok {
				t.Fatal("never laid out")
			}
			d.run("Open")
			d.settle()
			if l.Path != filepath.Join(root, "d050") {
				t.Fatalf("%s: open went to %q", view, l.Path)
			}
			d.run(back)
			d.settle()
			d.frame()
			e, _ := l.CursorEntry()
			got, _ := d.tv().list.ItemTop(l.Cursor)
			if l.Path != root || e == nil || e.Name != "d050" || got != before {
				t.Fatalf("%s, %s: cursor on %v, line at %d, want d050 at %d", view, back, e, got, before)
			}
		}
	}
}

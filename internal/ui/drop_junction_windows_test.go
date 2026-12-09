package ui

import (
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/waringer/DuxNav/internal/platform/dnd"
)

// A folder cannot be dropped onto a junction that leads into it (Ri).
func TestDropIntoItselfThroughJunction(t *testing.T) {
	d, root, _ := dropDriver(t)
	sub := filepath.Join(root, "sub")
	j := filepath.Join(root, "j")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", j, sub).CombinedOutput(); err != nil {
		t.Skipf("mklink: %v %s", err, out)
	}
	l := d.u.lister()
	l.Reload()
	d.settle()
	d.frame()
	tg := newDropTarget(d.u)
	tg.vol = fakeVolumes
	at := pt(d.rowPoint(l.IndexOf("j")))
	if z, ok := d.u.drop.zones.Load().at(at); !ok || z.dir == "" {
		t.Fatalf("no drop zone on the junction row: %+v", z)
	}
	if e, _ := tg.Over([]string{sub}, 0, at); e != dnd.None {
		t.Fatalf("sub onto a junction to itself: %v", e)
	}
	if e, _ := tg.Over([]string{sub}, dnd.Ctrl, at); e != dnd.None {
		t.Fatalf("sub copied onto a junction to itself: %v", e)
	}
	// Other files may still go there.
	if e, _ := tg.Over([]string{filepath.Join(root, "f.txt")}, 0, at); e == dnd.None {
		t.Fatal("a file onto the junction is refused")
	}
}

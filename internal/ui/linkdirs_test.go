package ui

import (
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/app"
)

// A shortcut to a folder is a drop zone for that folder while a drag is
// over the window; other shortcuts drop into the lister's folder.
func TestDropOnFolderShortcut(t *testing.T) {
	d, root, _ := dropDriver(t)
	target := t.TempDir()
	toDir, toFile := filepath.Join(root, "to-dir.lnk"), filepath.Join(root, "to-file.lnk")
	os.WriteFile(toDir, nil, 0o644)
	os.WriteFile(toFile, nil, 0o644)

	calls := make(chan string, 16)
	old := resolveLink
	t.Cleanup(func() { resolveLink = old })
	resolveLink = func(lnk string) app.LinkedTo {
		calls <- lnk
		if lnk == toDir {
			return app.LinkedTo{Dir: target}
		}
		return app.LinkedTo{}
	}

	l := d.u.lister()
	l.Reload()
	d.settle()
	if l.IndexOf("to-dir.lnk") < 0 || l.IndexOf("to-file.lnk") < 0 {
		t.Fatal("shortcuts not listed")
	}
	dirAt := func(name string) string {
		z, ok := d.u.drop.zones.Load().at(pt(d.rowPoint(l.IndexOf(name))))
		if !ok {
			return ""
		}
		return z.dir
	}

	// Without a drag nothing is resolved: the rows are plain files.
	d.frame()
	if got := dirAt("to-dir.lnk"); got != root {
		t.Errorf("no drag: %q, want the lister's folder", got)
	}
	select {
	case lnk := <-calls:
		t.Fatalf("resolved %q without a drag", lnk)
	default:
	}

	// A drag over the window: both are resolved once, in the background.
	d.u.setDragOver(image.Pt(5, 5), true)
	deadline := time.Now().Add(5 * time.Second)
	for dirAt("to-dir.lnk") != target {
		if time.Now().After(deadline) {
			t.Fatalf("folder shortcut: %q, want %q", dirAt("to-dir.lnk"), target)
		}
		time.Sleep(5 * time.Millisecond)
		d.frame()
	}
	for range 3 {
		d.frame()
	}
	if got := dirAt("to-file.lnk"); got != root {
		t.Errorf("file shortcut: %q, want the lister's folder", got)
	}
	if got := dirAt("sub"); got != filepath.Join(root, "sub") {
		t.Errorf("folder row: %q", got)
	}
	// The shortcut dragged onto itself does nothing.
	z, _ := d.u.drop.zones.Load().at(pt(d.rowPoint(l.IndexOf("to-dir.lnk"))))
	if !z.onItself([]string{toDir}) || z.onItself([]string{toFile}) {
		t.Errorf("onItself: %v %v, want true false", z.onItself([]string{toDir}), z.onItself([]string{toFile}))
	}
	seen := map[string]int{}
	for len(calls) > 0 {
		seen[<-calls]++
	}
	if seen[toDir] != 1 || seen[toFile] != 1 {
		t.Errorf("resolved %v, want each shortcut once", seen)
	}

	// The drag ends: the zone is gone and the cache forgotten.
	d.u.setDragOver(image.Point{}, false)
	d.frame()
	if got := dirAt("to-dir.lnk"); got != root {
		t.Errorf("after the drag: %q, want the lister's folder", got)
	}
	if len(d.u.links.m) != 0 {
		t.Errorf("cache kept %d shortcuts after the drag", len(d.u.links.m))
	}
}

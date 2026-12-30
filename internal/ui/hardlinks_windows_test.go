package ui

import (
	"errors"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/testtemp"
)

// junction makes link a junction to target (mklink /J).
func junction(t *testing.T, link, target string) {
	t.Helper()
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
		t.Skipf("mklink: %v %s", err, out)
	}
}

// TestOpenLinkTarget: a junction opens its target folder; on a file it is
// greyed out; a junction whose target is gone reports an error.
func TestOpenLinkTarget(t *testing.T) {
	d := newFileDriver(t, "a.txt")
	root := d.u.lister().Path
	target := mkdir(t, filepath.Join(root, "target"))
	gone := mkdir(t, filepath.Join(root, "gone"))
	junction(t, filepath.Join(root, "j"), target)
	junction(t, filepath.Join(root, "dead"), gone)
	if err := testtemp.Remove(gone); err != nil {
		t.Fatal(err)
	}
	d.run("Go REFRESH")
	l := d.u.lister()
	on := func(name string) cmdTarget {
		l.ClearSelection()
		l.Cursor = l.IndexOf(name)
		return cmdTarget{p: d.u.pane(0)}
	}
	if !d.u.commandDisabled(on("a.txt"), "Open LINKTARGET") {
		t.Fatal("Open LINKTARGET on a file")
	}
	useLanguage(t, "de")
	if labels := d.ctxMenuOn("j"); !slices.Contains(labels, "Zum Linkziel") {
		t.Errorf("German menu %v", labels)
	}
	d.closeCtxMenu()
	useLanguage(t, "en")
	if labels := d.ctxMenuOn("j"); !slices.Contains(labels, "Go to link target") {
		t.Fatalf("menu of a junction: %v", labels)
	}
	d.closeCtxMenu()

	var got error
	done := false
	run := func(name string) {
		done = false
		err := d.u.runCommandOn(d.gtx(), on(name), "Open LINKTARGET", func(err error) { got, done = err, true })
		if !errors.Is(err, errPending) {
			got, done = err, true
		}
		d.waitFor("Open LINKTARGET", func() bool { return done })
		d.settle()
	}
	run("dead")
	if got == nil {
		t.Fatal("no error for a missing target")
	}
	run("j")
	if got != nil || !app.SamePath(l.Path, target) {
		t.Fatalf("after j: %v, in %s", got, l.Path)
	}
}

// A target like C:foo counts from a folder of the process: an error.
func TestLinkDest(t *testing.T) {
	for target, want := range map[string]string{`..\x`: `D:\x`, `\x`: `D:\x`, `E:\x`: `E:\x`, `C:foo`: ""} {
		got, err := linkDest(`D:\a\link`, target)
		if got != want || (err != nil) != (want == "") {
			t.Errorf("%s: %q, %v, want %q", target, got, err, want)
		}
	}
}

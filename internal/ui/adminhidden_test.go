package ui

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs"
)

const (
	turned     = "\u202e" // turns the direction of the text
	turnedCode = "[U+202E]"
)

// The questions about files opened as admin show the invisible characters of
// name, path and place; what starts is the original.
func TestAdminAskHidden(t *testing.T) {
	s := recordAdmin(t, errors.New("no"+turned+"start"))
	fs := newContentFS(t)
	exe, txt := "a"+turned+"b.exe", "a"+turned+"b.txt"
	fs.files[exe], fs.files[txt] = []byte("MZ"), []byte("text")
	d := adminViewer(t, fs)
	l, ask := d.u.lister(), &d.tv().ask
	check := func(what, title string, texts ...string) {
		t.Helper()
		if ask.dlg.Title != title || strings.Contains(ask.dlg.Title+ask.dlg.Text, turned) {
			t.Errorf("%s: title %q, text %q", what, ask.dlg.Title, ask.dlg.Text)
		}
		for _, s := range texts {
			if !strings.Contains(ask.dlg.Text, s) {
				t.Errorf("%s: no %q in %q", what, s, ask.dlg.Text)
			}
		}
	}
	end := func() {
		t.Helper()
		d.settleFocus()
		d.key(key.NameEscape, 0)
		d.waitFor("the end", func() bool { return !ask.dlg.IsOpen() })
	}
	shown := func(name string) string { return strings.ReplaceAll(l.Join(name), turned, turnedCode) }

	for i, name := range []string{exe, txt} {
		title := strings.ReplaceAll(name, turned, turnedCode)
		d.activateAsk(name)
		if name == exe {
			check(name, "Open "+title+"?", shown(name))
		} else {
			check(name, "Open "+title+"?", title) // in the parameters
		}
		d.choosePrevious()
		d.waitFor("the error", func() bool { return ask.dlg.IsOpen() && strings.HasPrefix(ask.dlg.Title, "Cannot") })
		check(name+", failed", "Cannot open "+title, "no"+turnedCode+"start")
		if c := s.calls(); len(c) != i+1 || !strings.Contains(c[i], name) {
			t.Errorf("%q: started %q", name, c)
		}
		end()
	}

	// A place of its own, and no way to start.
	f := app.AdminFile{Path: l.Join(exe), Entry: vfs.Entry{Name: exe}}
	place := filepath.Join(l.Path, "real"+turned, "p.exe")
	d.u.askAdminProgram(l, f, program{place: place, id: "x"})
	d.frame()
	check("place", "Open a"+turnedCode+"b.exe?", "really lies here:\n"+strings.ReplaceAll(place, turned, turnedCode))
	end()
	why := errors.New("why" + turned)
	d.u.askAdminProgram(l, f, program{err: why})
	d.frame()
	check("no program", "Cannot open a"+turnedCode+"b.exe", "why"+turnedCode)
	end()
	for _, copies := range []bool{false, true} {
		d.allowCopies(copies)
		d.u.askAdminFile(l, f, opener{err: why})
		d.frame()
		check("no opener", map[bool]string{false: "Cannot open ", true: "Open "}[copies]+"a"+turnedCode+"b.exe"+map[bool]string{true: "?"}[copies], "why"+turnedCode)
		end()
	}
}

// So does the question of "Grant access…".
func TestGrantAccessHidden(t *testing.T) {
	d, _ := grantDriver(t, nil)
	d.u.askGrant(d.u.lister(), `D:\a`+turned+`b`, platform.Folder{Path: `D:\c` + turned + `d`})
	d.frame()
	q := d.tq()
	if !q.IsOpen() || strings.Contains(q.Text, turned) || !strings.Contains(q.Text, `D:\a[U+202E]b`) || !strings.Contains(q.Text, `D:\c[U+202E]d`) {
		t.Errorf("open %v: %q", q.IsOpen(), q.Text)
	}
}

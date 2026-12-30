package ui

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform/dnd"
	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// exactRoot is a new folder with the folders foo, "foo." and one, each with
// a file in[<name>].txt, and the folder bar beside the file "bar.".
func exactRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	long := `\\?\` + root + `\`
	t.Cleanup(func() { os.RemoveAll(`\\?\` + root) }) // TempDir cannot remove these names
	for _, n := range []string{"foo", "foo.", "one", "bar"} {
		if err := os.Mkdir(long+n, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(long+n+`\in[`+n+`].txt`, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(long+"bar.", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// TO is checked at the exact path, and the job gets that path: "one." is
// not found, though there is a folder one.
func TestResolveToExact(t *testing.T) {
	root := exactRoot(t)
	for _, c := range []struct {
		to   string
		one  bool
		want string // "" is an error
		into bool
	}{
		{"foo", false, "foo", true},
		{"foo.", false, "foo.", true},
		{"one.", false, "", false},
		{"one ", false, "", false},
		{"bar.", true, "bar.", false},
		{"bar.", false, "", false},
		{`bar.\`, true, "", false},
		{`foo.\in[foo.].txt`, true, `foo.\in[foo.].txt`, false},
		{`one.\in[one].txt`, true, "", false},
		{`foo.\new.txt`, true, `foo.\new.txt`, false},
		{`one.\new.txt`, true, "", false},
		{"new.", true, "new.", false},
		{"new ", true, "new ", false},
		{`gone.\new.txt`, true, "", false},
	} {
		got, into, err := resolveTo(root, root+`\`+c.to, c.one)
		if c.want == "" {
			if err == nil {
				t.Errorf("%q, one %v: %q, no error", c.to, c.one, got)
			}
			continue
		}
		if err != nil || got != filepath.Join(root, c.want) || into != c.into {
			t.Errorf("%q, one %v: %q, into %v, %v", c.to, c.one, got, into, err)
		}
	}
}

// Copy TO= copies into the folder that was checked.
func TestCopyToExact(t *testing.T) {
	root := exactRoot(t)
	d := searchDriver(t, root)
	src := filepath.Join(root, "bar", "in[bar].txt")
	if err := d.runOn("Copy TO="+command.Quote(filepath.Join(root, "foo.")), src); err != nil {
		t.Fatal(err)
	}
	d.waitFor("copy to foo.", func() bool {
		_, err := winpath.Stat(filepath.Join(root, "foo.", "in[bar].txt"))
		return err == nil
	})
	if _, err := os.Stat(filepath.Join(root, "foo", "in[bar].txt")); err == nil {
		t.Error("copied to foo")
	}
}

// Go and Open with "one." do not show the folder one beside it; "foo."
// opens itself, also as a relative path.
func TestOpenCommandExact(t *testing.T) {
	root := exactRoot(t)
	d := searchDriver(t, root)
	l := d.u.lister()
	full := func(n string) string { return command.Quote(filepath.Join(root, n)) }
	for _, line := range []string{"Open PATH=foo.", "Open PATH=" + full("foo."), "Go PATH=" + full("foo.")} {
		l.Navigate(root)
		d.waitFor("root", func() bool { d.frame(); return l.Path == root && !l.Loading })
		if err := d.runOn(line); err != nil {
			t.Fatal(err)
		}
		d.waitFor(line, func() bool { d.frame(); return l.Path == filepath.Join(root, "foo.") && !l.Loading })
		if l.IndexOf("in[foo.].txt") != 0 {
			t.Errorf("%s: shows another folder", line)
		}
	}
	l.Navigate(root)
	d.waitFor("root", func() bool { d.frame(); return l.Path == root && !l.Loading })
	for _, name := range []string{"one.", "one "} {
		if dir, err := app.OpenPath(filepath.Join(root, name), true); dir != "" || !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%q: %q, %v", name, dir, err)
		}
	}
	if err := d.runOn("Go PATH=" + full("one.")); err != nil {
		t.Fatal(err)
	}
	d.waitFor("missing", func() bool { d.frame(); return !l.Loading && l.Path != root })
	if !l.Missing || l.Path != filepath.Join(root, "one.") {
		t.Errorf("missing %v, path %q", l.Missing, l.Path)
	}
}

// A favorite "gone." is missing, also if there is a folder gone.
func TestFavCheckExact(t *testing.T) {
	d, dirs := favPageDriver(t)
	dot := dirs["alpha"] + "."
	d.u.favorites.Add(dot)
	doc := favDoc{d.u}
	doc.shown()
	d.waitFor("check", func() bool { return len(doc.st().checking) == 0 })
	if !doc.st().missing[dot] || doc.st().missing[dirs["alpha"]] {
		t.Errorf("missing %v", doc.st().missing)
	}
}

// Search starts in the exact folder, by the command and by the panel, and
// finds nothing in a neighbor.
func TestSearchFromExact(t *testing.T) {
	root := exactRoot(t)
	d := searchDriver(t, root)
	u := d.u
	first := u.lister()
	for _, c := range []struct{ from, dir string }{{"foo.", "foo."}, {"foo", "foo"}} {
		hits := []string{"in[" + c.dir + "].txt"}
		for _, how := range []string{"command", "panel"} {
			if how == "command" {
				if err := d.runOn("Search * FROM=" + command.Quote(filepath.Join(root, c.from))); err != nil {
					t.Fatal(err)
				}
			} else {
				d.openSearchPanel()
				d.enterField(searchFrom0, filepath.Join(root, c.from))
				d.key(key.NameReturn, 0)
			}
			d.waitFor(how+" "+c.from, func() bool { d.frame(); return u.lister() != first && !u.lister().Loading })
			l := u.lister()
			q, _ := app.ParseSearchPath(l.Path)
			if got := hitNames(l); !slices.Equal(got, hits) || q.From != filepath.Join(root, c.dir) {
				t.Errorf("%s %q: hits %q from %q, %q", how, c.from, got, q.From, l.Message)
			}
			if err := d.runOn("Tab CLOSE"); err != nil {
				t.Fatal(err)
			}
			d.waitFor("closed", func() bool { d.frame(); return u.lister() == first })
			if s := d.searchPanelOf(); s.open {
				if err := d.runOn("Search PANEL CLOSE"); err != nil {
					t.Fatal(err)
				}
			}
			d.settleFocus()
		}
	}
	for _, n := range []string{"one.", "one "} {
		if got, _ := resolveFrom(first, filepath.Join(root, n)); got != filepath.Join(root, n) {
			t.Errorf("FROM %q: %q", n, got)
		}
	}
	// The panel says so at From.
	d.openSearchPanel()
	d.enterField(searchFrom0, filepath.Join(root, "one."))
	d.key(key.NameReturn, 0)
	d.waitFor("hint", func() bool {
		d.frame()
		return u.lister() != first || d.searchPanelOf().fields[searchFrom0].Hint != ""
	})
	if s := d.searchPanelOf(); u.lister() != first || s.fields[searchFrom0].Hint != "Not found" {
		t.Fatalf("panel: hint %q", s.fields[searchFrom0].Hint)
	}
	// The search itself says so.
	if err := d.runOn("Search * FROM=" + command.Quote(filepath.Join(root, "one."))); err != nil {
		t.Fatal(err)
	}
	d.waitFor("one.", func() bool { d.frame(); return u.lister() != first && u.tabAsking(u.lister()) })
}

// The file "bar." dropped on a toolbar becomes an Open button, though bar
// is a folder.
func TestToolbarDropExact(t *testing.T) {
	root := exactRoot(t)
	d := toolPanelDriver(t, barDragToolbars)
	tg := newDropTarget(d.u)
	tg.vol = fakeVolumes
	file := filepath.Join(root, "bar.")
	d.dropFiles(tg, []string{file}, dnd.Alt, imagePt(d.barPoint(0, "Two", 0.8)))
	d.waitFor("button", func() bool { return len(barLabelsOf(d.u, 0)) == 5 })
	if b := d.u.toolbars[0].def.Buttons[2]; !slices.Equal(b.Command, cmdLines{"Open PATH=" + command.Quote(file)}) {
		t.Errorf("button %+v", b)
	}
}

// Icon sources: "bar." is a file and refused with the reason; a path that
// is not there does not lead to the file without the dot.
func TestIconSourceExact(t *testing.T) {
	root := exactRoot(t)
	d := newDriver(t)
	u := d.u
	u.Open(root)
	d.settle()
	u.favorites.Add(root)
	u.openIconPanel(root)
	d.settleFocus()
	p := &u.iconPanel
	for _, c := range []struct{ path, file, problem string }{
		{"bar.", "bar.", winpath.ErrInexact.Error()},
		{`one\in[one].txt.`, `one\in[one].txt.`, "File not found"},
	} {
		p.file = ""
		u.useIconPath(filepath.Join(root, c.path))
		d.waitFor(c.path, func() bool { return p.file != "" && p.count >= 0 })
		if p.file != filepath.Join(root, c.file) || !strings.Contains(errStr(p.problem), c.problem) {
			t.Errorf("%q: %q, %q", c.path, p.file, p.problem)
		}
		if c.path == "bar." {
			d.speak("de")
			if s := i18n.ErrText(p.problem); !strings.HasPrefix(s, "Nicht möglich: ") {
				t.Errorf("German: %q", s)
			}
			d.speak(i18n.English)
		}
	}
}

package ui

import (
	"context"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// shortcutTo is a shortcut file to target; admin: "Run as administrator".
func shortcutTo(t *testing.T, target string, admin bool) []byte {
	t.Helper()
	b, err := platform.LinkData(context.Background(), filepath.Join(t.TempDir(), "x.lnk"), target)
	if err != nil {
		t.Fatal(err)
	}
	if admin {
		b[0x15] |= 0x20 // RunAsUser of the LinkFlags
	}
	return b
}

// A shortcut in a folder opened as admin that wants administrator rights is
// asked about, Cancel selected; others start at once with the user's rights.
func TestAdminShortcutAsks(t *testing.T) {
	var mu sync.Mutex
	var started []string
	app.SetLinkStarter(func(file, _, _ string, admin bool, _ uintptr) error {
		mu.Lock()
		defer mu.Unlock()
		started = append(started, filepath.Base(file)+map[bool]string{true: " as admin"}[admin])
		return nil
	})
	t.Cleanup(func() { app.SetLinkStarter(func(string, string, string, bool, uintptr) error { return nil }) })
	calls := func() string { mu.Lock(); defer mu.Unlock(); return strings.Join(started, ", ") }

	prog := filepath.Join(t.TempDir(), "prog.exe")
	writeSized(t, prog, "MZ", 2)
	fs := newContentFS(t)
	fs.files["plain.lnk"], fs.files["admin.lnk"] = shortcutTo(t, prog, false), shortcutTo(t, prog, true)
	d := adminViewer(t, fs)
	ask := &d.tv().ask

	d.activate("plain.lnk")
	d.waitFor("the start", func() bool { return calls() == "prog.exe" })
	if d.settle(); ask.dlg.IsOpen() {
		t.Fatalf("asked %q", ask.dlg.Text)
	}
	d.activateAsk("admin.lnk")
	if ask.dlg.Title != "Open admin.lnk?" || !strings.Contains(ask.dlg.Text, prog) {
		t.Errorf("%q: %q", ask.dlg.Title, ask.dlg.Text)
	}
	d.settleFocus()
	d.key(key.NameReturn, 0) // the button selected
	d.waitFor("the end of the question", func() bool { return !ask.dlg.IsOpen() })
	if d.settle(); calls() != "prog.exe" {
		t.Fatalf("Enter started %q", calls())
	}
	d.activateAsk("admin.lnk")
	d.choosePrevious()
	d.waitFor("the start", func() bool { return calls() == "prog.exe, prog.exe as admin" })
}

// The question shows parameters and an unusual working folder, also their
// invisible characters; with too many parameters nothing can start.
func TestAdminShortcutQuestion(t *testing.T) {
	d := adminViewer(t, newContentFS(t))
	l, ask := d.u.lister(), &d.tv().ask
	f := app.AdminFile{Path: l.Join("s.lnk")}
	f.Entry.Name = "s.lnk"
	started := false
	show := func(link platform.Link) string {
		t.Helper()
		d.u.askAdminShortcut(l, f, link, func() { started = true })
		d.frame()
		text := ask.dlg.Title + "\n" + ask.dlg.Text
		n := len(ask.dlg.Buttons)
		d.settleFocus()
		d.key(key.NameEscape, 0)
		d.waitFor("the end", func() bool { return !ask.dlg.IsOpen() })
		if long := strings.HasPrefix(text, "Cannot open"); long != (n == 1) {
			t.Errorf("%d buttons: %q", n, text)
		}
		return text
	}
	if s := show(platform.Link{Target: "C:\\p\\x.exe", Dir: "C:\\p", Admin: true}); strings.Contains(s, "parameters") || strings.Contains(s, "working folder") {
		t.Errorf("plain: %q", s)
	}
	s := show(platform.Link{Target: "C:\\p\\x.exe", Args: "/c " + turned + "del", Dir: "D:\\w", Admin: true})
	if strings.Contains(s, turned) || !strings.Contains(s, "\n/c "+turnedCode+"del\n") || !strings.Contains(s, "\nD:\\w\n") {
		t.Errorf("full: %q", s)
	}
	if s := show(platform.Link{Target: "C:\\p\\x.exe", Args: strings.Repeat("a", maxExtraParams+1), Dir: "C:\\p", Admin: true}); !strings.HasPrefix(s, "Cannot open s.lnk") {
		t.Errorf("long: %q", s)
	}
	if started {
		t.Error("started")
	}
}

// Names that end with dots or spaces are what Windows takes them for: a
// program gets no copy, which could run, and a shortcut is followed.
func TestAdminOpenInexact(t *testing.T) {
	c := recordCopies(t)
	fs := newContentFS(t)
	fs.files["s.lnk. "] = shortcutTo(t, t.TempDir(), false)
	d := adminViewer(t, newContentFS(t))
	d.allowCopies(true)
	l, ask := d.u.lister(), &d.tv().ask
	var f app.AdminFile
	open := l.OpenAdminFile
	l.OpenAdminFile = func(got app.AdminFile) { f = got }
	d.activate("a.txt")
	l.OpenAdminFile = open
	if f.Path == "" {
		t.Fatal("no file")
	}
	f.FS = fs
	for _, name := range []string{"p.exe.", "p.bat ", "p.cmd. ."} {
		f.Path, f.Entry.Name = l.Join(name), name
		d.u.openAdminFile(l, f)
		d.waitFor("the message", func() bool { d.frame(); return ask.dlg.IsOpen() })
		if len(ask.dlg.Buttons) != 1 || !strings.Contains(ask.dlg.Text, winpath.ErrInexact.Error()) {
			t.Errorf("%q: %q %q", name, ask.dlg.Buttons, ask.dlg.Text)
		}
		d.settleFocus()
		d.key(key.NameEscape, 0)
		d.waitFor("the end", func() bool { return !ask.dlg.IsOpen() })
	}
	was := l.Path
	f.Path, f.Entry.Name = l.Join("s.lnk. "), "s.lnk. "
	d.u.openAdminFile(l, f)
	d.waitFor("the folder", func() bool { d.frame(); return l.Path != was || ask.dlg.IsOpen() })
	if ask.dlg.IsOpen() {
		t.Errorf("asked %q", ask.dlg.Text)
	}
	if n, o := c.counts(); n+o != 0 {
		t.Errorf("%d copied, %d opened", n, o)
	}
}

// At the root of a drive or share the question says that all of it is meant.
func TestGrantAccessRoot(t *testing.T) {
	d, _ := grantDriver(t, nil)
	for _, c := range []struct {
		dir, place string
		root       bool
	}{
		{"E:\\", "E:\\", true},
		{"\\\\srv\\share", "\\\\srv\\share", true},
		{"Z:\\", "\\\\srv\\share\\sub", true},
		{"C:\\mnt", "E:\\", true},
		{"E:\\a", "E:\\a", false},
		{"\\\\srv\\share\\a", "\\\\srv\\share\\a", false},
	} {
		d.u.askGrant(d.u.lister(), c.dir, platform.Folder{Path: c.place})
		d.frame()
		q := d.tq()
		if got := strings.Contains(q.Text, "the whole drive or share"); got != c.root || !strings.Contains(q.Text, "last 20 jobs") {
			t.Errorf("%s at %s: root %v in %q", c.dir, c.place, got, q.Text)
		}
		d.settleFocus()
		d.key(key.NameEscape, 0)
		d.waitFor("the end", func() bool { d.frame(); return !d.tq().IsOpen() })
	}
}

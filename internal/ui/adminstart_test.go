package ui

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/elevation"
)

// adminStarts records what would start as administrator; err is what that
// returns.
type adminStarts struct {
	mu  sync.Mutex
	got []string
	err error
}

func (s *adminStarts) add(call string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.got = append(s.got, call)
	return s.err
}

func (s *adminStarts) calls() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.got)
}

var (
	editorPath = filepath.Join(string(filepath.Separator)+"e", "edit.exe")
	scriptPath = filepath.Join(string(filepath.Separator)+"w", "wscript.exe")

	realProgram = filepath.Join(string(filepath.Separator)+"real", "other.exe") // of link.exe
)

// recordAdmin replaces the starts as administrator; .txt files have the
// program editorPath, .vbs files scriptPath, others none.
func recordAdmin(t *testing.T, err error) *adminStarts {
	t.Helper()
	s := &adminStarts{err: err}
	oldOpener, oldRun, oldStart := adminOpener, runAdmin, startAsAdmin
	t.Cleanup(func() { adminOpener, runAdmin, startAsAdmin = oldOpener, oldRun, oldStart })
	adminOpener = func(p string) (string, string, error) {
		switch filepath.Ext(p) {
		case ".txt":
			return editorPath, "/x " + filepath.Base(p), nil
		case ".vbs":
			return scriptPath, filepath.Base(p), nil
		}
		return "", "", errors.New("no program for it")
	}
	runAdmin = func(file, params, dir string, admin bool, _ uintptr) error {
		if !admin {
			t.Error("not as administrator")
		}
		return s.add(file + "|" + params + "|" + dir)
	}
	startAsAdmin = func(_ uintptr, place, id string) error {
		return s.add("start " + filepath.Base(place) + ", " + id)
	}
	return s
}

// chooseNext presses the button after the selected one.
func (d *uiDriver) chooseNext() {
	d.t.Helper()
	d.settleFocus()
	d.key(key.NameRightArrow, 0)
	d.frame()
	d.key(key.NameReturn, 0)
}

// choosePrevious presses the button before the selected one.
func (d *uiDriver) choosePrevious() {
	d.t.Helper()
	d.settleFocus()
	d.key(key.NameLeftArrow, 0)
	d.frame()
	d.key(key.NameReturn, 0)
}

// The question names the program with its full path and tells whether it
// opens or runs the file; about one that runs it also whether it was
// downloaded. Enter never starts anything as administrator.
func TestAdminOpenQuestion(t *testing.T) {
	const opens, runs, copyRuns, internet, unknown = "can then change the file and", "It runs the file",
		"copy runs it with your rights", "This file was downloaded from the internet", "could not find out"
	all := []string{opens, runs, copyRuns, internet, unknown}
	for _, copies := range []bool{false, true} {
		c, s := recordCopies(t), recordAdmin(t, nil)
		fs := newContentFS(t)
		for _, n := range []string{"p.vbs", "dl.vbs", "e.vbs"} {
			fs.files[n] = []byte("x")
		}
		d := adminViewer(t, fs)
		d.allowCopies(copies)
		ask := &d.tv().ask
		for i, q := range []struct {
			name, exe string
			want      []string
		}{
			{"a.txt", editorPath, []string{opens}}, // downloaded too, but only opened
			{"p.vbs", scriptPath, []string{runs}},
			{"dl.vbs", scriptPath, []string{runs, internet}},
			{"e.vbs", scriptPath, []string{runs, unknown}},
		} {
			d.activateAsk(q.name)
			if !slices.Contains(strings.Split(ask.dlg.Text, "\n"), q.exe) {
				t.Errorf("copies %v, %s: no line %q in %q", copies, q.name, q.exe, ask.dlg.Text)
			}
			for _, text := range all {
				want := slices.Contains(q.want, text) || text == copyRuns && copies && q.exe == scriptPath
				if strings.Contains(ask.dlg.Text, text) != want {
					t.Errorf("copies %v, %s: %q is %v in %q", copies, q.name, text, !want, ask.dlg.Text)
				}
			}
			d.settleFocus()
			d.key(key.NameReturn, 0)
			if copies && q.name == "e.vbs" { // nor is it copied
				d.waitFor("the error", func() bool { return ask.dlg.IsOpen() && ask.dlg.Title == "Error" })
				if len(s.calls()) != 0 {
					t.Errorf("Enter started %q", s.calls())
				}
				break
			}
			d.waitFor("the end of the question", func() bool { return !ask.dlg.IsOpen() })
			if copies {
				d.waitFor("the copy", func() bool { _, o := c.counts(); return o == i+1 })
			}
			d.waitFor("the end", d.noneOpening)
			d.settle()
			if _, o := c.counts(); len(s.calls()) != 0 || !copies && o != 0 {
				t.Fatalf("copies %v, %s: Enter started %q, %d copies", copies, q.name, s.calls(), o)
			}
		}
	}
}

// The question shows parameters only if they are more than the file, with
// nothing in them hidden, or not at all if they are too long.
func TestExtraParams(t *testing.T) {
	const file = `C:\a b\x.txt`
	long := `C:\` + strings.Repeat(`folder\`, 200) + "x.txt"
	fits := strings.Repeat("ä", maxExtraParams)
	for _, c := range []struct{ params, file, want string }{
		{file, file, ""},
		{`"` + file + `"`, file, ""},
		{` "` + file + "\" \r\n", file, ""},
		{`/x "` + file + `"`, file, `/x "` + file + `"`},
		{`"` + file + `" /y`, file, `"` + file + `" /y`},
		{`"` + file + `" "` + file + `"`, file, `"` + file + `" "` + file + `"`},
		{`"C:\a b\X.txt.exe"`, file, `"C:\a b\X.txt.exe"`},
		{"/a\r\n/b\t/c", file, "/a[U+000D][U+000A]/b[U+0009]/c"},
		{"/\u202ea\u200b\u00a0\u2028b ü 😀", file, "/[U+202E]a[U+200B][U+00A0][U+2028]b ü 😀"},
		{fits + file, file, fits + file},
		{"/x " + long, long, "/x " + long},
	} {
		if got, err := extraParams(c.params, c.file); got != c.want || err != nil {
			t.Errorf("%q: %q, %v, want %q", c.params, got, err, c.want)
		}
	}
	for _, p := range []string{fits + "x" + file, "/x " + file + strings.Repeat("\x01", maxExtraParams/4)} { // [U+0001] is longer
		if got, err := extraParams(p, file); got != "" || err != errLongParams {
			t.Errorf("%q: %q, %v", p, got, err)
		}
	}
}

// The question names what the file type passes besides the file; that starts
// as it is. With too much to show the file does not open as administrator.
func TestAdminOpenParams(t *testing.T) {
	const intro = "Its file type passes these parameters:"
	for _, copies := range []bool{false, true} {
		recordCopies(t)
		s := recordAdmin(t, nil)
		var exe, params string
		adminOpener = func(string) (string, string, error) { return exe, params, nil }
		d := adminViewer(t, newContentFS(t))
		d.allowCopies(copies)
		ask := &d.tv().ask
		file := d.u.lister().Join("a.txt")
		closeAsk := func() {
			d.settleFocus()
			d.key(key.NameEscape, 0)
			d.waitFor("the end of the question", func() bool { return !ask.dlg.IsOpen() })
			d.settle()
		}

		exe, params = editorPath, `"`+file+`"`
		d.activateAsk("a.txt")
		if strings.Contains(ask.dlg.Text, intro) || !slices.Contains(ask.dlg.Buttons, "Open as administrator") {
			t.Errorf("copies %v, only the file: %q %q", copies, ask.dlg.Text, ask.dlg.Buttons)
		}
		closeAsk()

		params = strings.Repeat("x", maxExtraParams+1) + file
		d.activateAsk("a.txt")
		if !strings.Contains(ask.dlg.Text, errLongParams.Error()) || slices.Contains(ask.dlg.Buttons, "Open as administrator") ||
			slices.Contains(ask.dlg.Buttons, "Open a copy") != copies {
			t.Errorf("copies %v, too long: %q %q", copies, ask.dlg.Text, ask.dlg.Buttons)
		}
		closeAsk()

		exe, params = editorPath+"\u202e.exe", "/c evil\n"+`"`+file+`"`
		d.activateAsk("a.txt")
		want := editorPath + "[U+202E].exe\n" + intro + "\n" + `/c evil[U+000A]"` + file + `"` + "\n"
		if !strings.Contains(ask.dlg.Text, want) {
			t.Errorf("copies %v: no %q in %q", copies, want, ask.dlg.Text)
		}
		if copies {
			d.chooseNext()
		} else {
			d.choosePrevious()
		}
		d.waitFor("the start", func() bool { return len(s.calls()) == 1 })
		if want := exe + "|" + params + "|" + filepath.Dir(exe); s.calls()[0] != want {
			t.Errorf("copies %v: started %q, want %q", copies, s.calls()[0], want)
		}
	}
}

// The second button opens the original with its program as administrator.
func TestAdminOpenAsAdministrator(t *testing.T) {
	c, s := recordCopies(t), recordAdmin(t, nil)
	d := adminViewer(t, newContentFS(t))
	d.allowCopies(true)
	ask := &d.tv().ask
	d.activateAsk("a.txt")
	if !slices.Equal(ask.dlg.Buttons, []string{"Open a copy", "Open as administrator", "Cancel"}) || ask.dlg.Cancel != 2 ||
		!strings.Contains(ask.dlg.Text, editorPath) {
		t.Fatalf("%q %d %q", ask.dlg.Buttons, ask.dlg.Cancel, ask.dlg.Text)
	}
	d.settleFocus()
	d.key(key.NameEscape, 0)
	d.waitFor("the end of the question", func() bool { return !ask.dlg.IsOpen() })
	d.settle()
	if len(s.calls()) != 0 {
		t.Fatalf("cancelled: %q", s.calls())
	}
	d.activateAsk("a.txt")
	d.chooseNext()
	d.waitFor("the start", func() bool { return len(s.calls()) == 1 })
	if want := editorPath + "|/x a.txt|" + filepath.Dir(editorPath); s.calls()[0] != want {
		t.Errorf("started %q, want %q", s.calls()[0], want)
	}
	d.settle()
	if n, o := c.counts(); n+o != 0 || ask.dlg.IsOpen() {
		t.Errorf("%d copied, %d opened, dialog %q", n, o, ask.dlg.Title)
	}
}

// A document without a program is only opened as a copy, a program only as
// administrator.
func TestAdminOpenOneWay(t *testing.T) {
	c, s := recordCopies(t), recordAdmin(t, nil)
	fs := newContentFS(t)
	fs.files["p.exe"] = []byte("MZ")
	d := adminViewer(t, fs)
	d.allowCopies(true)
	ask := &d.tv().ask
	d.activateAsk("z.bin")
	if !slices.Equal(ask.dlg.Buttons, []string{"Open a copy", "Cancel"}) || ask.dlg.Cancel != 1 || !strings.Contains(ask.dlg.Text, "no program for it") {
		t.Fatalf("%q %d %q", ask.dlg.Buttons, ask.dlg.Cancel, ask.dlg.Text)
	}
	d.chooseNext()
	d.waitFor("the end of the question", func() bool { return !ask.dlg.IsOpen() })
	d.settle()

	d.activateAsk("p.exe")
	if !strings.Contains(ask.dlg.Text, d.u.lister().Join("p.exe")) {
		t.Errorf("text %q", ask.dlg.Text)
	}
	d.settleFocus()
	d.key(key.NameReturn, 0) // Cancel is selected
	d.waitFor("the end of the question", func() bool { return !ask.dlg.IsOpen() })
	d.settle()
	if n, _ := c.counts(); n != 0 || len(s.calls()) != 0 {
		t.Fatalf("Enter: %d copied, %q", n, s.calls())
	}
	d.activateAsk("p.exe")
	d.choosePrevious()
	d.waitFor("the start", func() bool { return len(s.calls()) == 1 })
	if n, _ := c.counts(); s.calls()[0] != "start p.exe, id of p.exe" || n != 0 {
		t.Errorf("started %q, %d copied", s.calls(), n)
	}
}

// The question about a downloaded program says so, also if the mark cannot
// be read. Cancel is selected for every program.
func TestAdminOpenDownloaded(t *testing.T) {
	s := recordAdmin(t, nil)
	fs := newContentFS(t)
	for _, n := range []string{"p.exe", "dl.exe", "e.exe"} {
		fs.files[n] = []byte("MZ")
	}
	d := adminViewer(t, fs)
	ask := &d.tv().ask
	for _, c := range []struct{ name, text string }{
		{"dl.exe", "was downloaded from the internet"}, {"e.exe", "could not find out"}, {"p.exe", ""},
	} {
		d.activateAsk(c.name)
		if c.text == "" && strings.Contains(ask.dlg.Text, "internet") || !strings.Contains(ask.dlg.Text, c.text) {
			t.Errorf("%s: %q", c.name, ask.dlg.Text)
		}
		d.settleFocus()
		d.key(key.NameReturn, 0)
		d.waitFor("the end of the question", func() bool { return !ask.dlg.IsOpen() })
		d.settle()
		if len(s.calls()) != 0 {
			t.Errorf("%s: Enter started %q", c.name, s.calls())
		}
	}
	d.activateAsk("dl.exe")
	d.choosePrevious()
	d.waitFor("the start", func() bool { return len(s.calls()) == 1 })
	if s.calls()[0] != "start dl.exe, id of dl.exe" {
		t.Errorf("started %q", s.calls())
	}
}

// What starts is the file at its real place, which the question names if it is
// another one than the tab shows. Without place or ID there is no question.
func TestAdminOpenPlace(t *testing.T) {
	s := recordAdmin(t, nil)
	fs := newContentFS(t)
	for _, n := range []string{"p.exe", "link.exe", "noid.exe", "gone.exe"} {
		fs.files[n] = []byte("MZ")
	}
	d := adminViewer(t, fs)
	ask := &d.tv().ask
	d.activateAsk("p.exe")
	if strings.Contains(ask.dlg.Text, "really lies") {
		t.Errorf("p.exe: %q", ask.dlg.Text)
	}
	d.settleFocus()
	d.key(key.NameEscape, 0)
	d.waitFor("the end of the question", func() bool { return !ask.dlg.IsOpen() })
	d.activateAsk("link.exe")
	if lines := strings.Split(ask.dlg.Text, "\n"); !slices.Contains(lines, realProgram) || !slices.Contains(lines, d.u.lister().Join("link.exe")) {
		t.Errorf("link.exe: %q", ask.dlg.Text)
	}
	d.choosePrevious()
	d.waitFor("the start", func() bool { return len(s.calls()) == 1 })
	if s.calls()[0] != "start other.exe, id of link.exe" {
		t.Errorf("started %q", s.calls())
	}
	for name, why := range map[string]string{"noid.exe": errNoID.Error(), "gone.exe": app.ErrAdminEnded.Error()} {
		d.activateAsk(name)
		if ask.dlg.Title != "Cannot open "+name || !strings.Contains(ask.dlg.Text, why) || len(ask.dlg.Buttons) > 1 {
			t.Errorf("%s: %q %q %q", name, ask.dlg.Title, ask.dlg.Text, ask.dlg.Buttons)
		}
		d.settleFocus()
		d.key(key.NameReturn, 0)
		d.waitFor("the end of the message", func() bool { return !ask.dlg.IsOpen() })
	}
	if d.settle(); len(s.calls()) != 1 {
		t.Errorf("started %q", s.calls())
	}
}

// Reading the mark of a program or script does not hold up the UI goroutine;
// meanwhile it is not opened again, and a tab that left the folder is not
// asked.
func TestAdminOpenMarkSlow(t *testing.T) {
	for i, leave := range []bool{false, true, false, true} {
		name := []string{"p.exe", "p.vbs"}[i/2]
		recordAdmin(t, nil)
		g := newGate(t)
		fs := newContentFS(t)
		fs.files[name], fs.markHang = []byte("MZ"), g
		d := adminViewer(t, fs)
		returnsWhile(t, "opening", g, func() { d.activate(name); d.activate(name) })
		if leave {
			d.u.lister().Navigate(viewerPlainDir(t))
			d.settle()
		}
		g.open()
		d.waitFor("the mark", d.noneOpening)
		d.frame()
		if ask := &d.tv().ask; ask.dlg.IsOpen() == leave || len(ask.queue) != 0 {
			t.Errorf("%s, left %v: question %v, %d more", name, leave, ask.dlg.IsOpen(), len(ask.queue))
		}
	}
}

// Declining the UAC prompt is no error; others show in the tab.
func TestAdminStartFails(t *testing.T) {
	for _, c := range []struct {
		err   error
		shown bool
	}{{platform.ErrDeclined, false}, {elevation.ErrDeclined, false}, {errors.New("broken"), true}} {
		s := recordAdmin(t, c.err)
		d := adminViewer(t, newContentFS(t))
		d.allowCopies(true)
		ask := &d.tv().ask
		d.activateAsk("a.txt")
		d.chooseNext()
		d.waitFor("the start", func() bool { return len(s.calls()) == 1 })
		if !c.shown {
			d.settle()
			if ask.dlg.IsOpen() || d.u.dlg.IsOpen() {
				t.Errorf("%v: dialog %q", c.err, ask.dlg.Text)
			}
			continue
		}
		d.waitFor("the error", func() bool { return ask.dlg.IsOpen() })
		if ask.dlg.Title != "Cannot open a.txt" || ask.dlg.Text != "broken" {
			t.Errorf("%q %q", ask.dlg.Title, ask.dlg.Text)
		}
	}
}

// Finding the program does not hold up the UI goroutine; meanwhile the file
// is not opened again, and a tab that left the folder is not asked.
func TestAdminOpenerSlow(t *testing.T) {
	recordAdmin(t, nil)
	find := adminOpener
	d := adminViewer(t, newContentFS(t))
	l := d.u.lister()
	folder := l.Path
	for _, leave := range []bool{false, true} {
		g := newGate(t)
		n := make(chan struct{}, 9)
		adminOpener = func(p string) (string, string, error) { n <- struct{}{}; <-g.ch; return find(p) }
		returnsWhile(t, "opening", g, func() { d.activate("a.txt"); d.activate("a.txt") })
		if leave {
			l.Navigate(viewerPlainDir(t))
			d.settle()
		}
		g.open()
		d.waitFor("the program", d.noneOpening)
		d.frame()
		ask := &d.tv().ask
		if len(n) != 1 || ask.dlg.IsOpen() == leave || len(ask.queue) != 0 {
			t.Errorf("left %v: %d lookups, question %v, %d more", leave, len(n), ask.dlg.IsOpen(), len(ask.queue))
		}
		if !leave {
			d.settleFocus()
			d.key(key.NameEscape, 0)
			d.waitFor("the end of the question", func() bool { return !ask.dlg.IsOpen() })
		}
	}
	if folder == l.Path {
		t.Error("did not leave")
	}
}

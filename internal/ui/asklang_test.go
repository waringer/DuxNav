package ui

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/clip"
	"github.com/waringer/DuxNav/internal/platform/elevation"
	"github.com/waringer/DuxNav/internal/platform/winpath"
	"github.com/waringer/DuxNav/internal/stage"
	"github.com/waringer/DuxNav/internal/ui/widget"
	"github.com/waringer/DuxNav/internal/vfs"
)

// asked is a dialog as shown.
type asked struct {
	name string
	dlg  widget.Dialog // only its texts
	def  int
	hint string // the message at the field
}

func (a asked) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "== %s\n%s\n%s\n", a.name, a.dlg.Title, a.dlg.Text)
	if a.dlg.Option != "" {
		fmt.Fprintf(&b, "[ ] %s\n", a.dlg.Option)
	}
	if a.hint != "" {
		fmt.Fprintf(&b, "! %s\n", a.hint)
	}
	for i, s := range a.dlg.Buttons {
		if i == a.def {
			s = "*" + s
		}
		fmt.Fprintf(&b, "<%s>", s)
	}
	return b.String() + "\n"
}

// asker collects the dialogs of the functions under test.
type asker struct {
	d   *uiDriver
	all []asked
}

// question notes a question of a job.
func (a *asker) question(name string, q jobQuestion) {
	a.all = append(a.all, asked{name: name, dlg: q.dlg, def: q.def})
}

// open notes the dialog f opens, in the tab or the window, and closes it.
func (a *asker) open(name string, f func()) {
	a.d.t.Helper()
	f()
	dlg := &a.d.tv().ask.dlg
	if !dlg.IsOpen() {
		dlg = &a.d.u.dlg
	}
	if !dlg.IsOpen() {
		a.d.t.Fatalf("%s: no dialog", name)
	}
	a.all = append(a.all, asked{
		name: name, def: dlg.Selected(), hint: dlg.Error(),
		dlg: widget.Dialog{Title: dlg.Title, Text: dlg.Text, Option: dlg.Option, Buttons: append([]string(nil), dlg.Buttons...)},
	})
	a.d.u.cancelTab(a.d.u.lister())
	a.d.u.dlg.Close()
	a.d.u.dlgDone = nil
}

// failureFlags calls f with every combination of what can be done about a
// failure.
func failureFlags(f func(name string, x job.Failure)) {
	for n := range 64 {
		on := func(bit int) bool { return n&(1<<bit) != 0 }
		x := job.Failure{NoSkip: on(0), CanElevate: on(1), CanRetry: on(2), CanForce: on(3), CanDelete: on(4), CanDeleteAll: on(5)}
		name := ""
		for k, s := range []string{"noskip", "elevate", "retry", "force", "delete", "all"} {
			if on(k) {
				name += " " + s
			}
		}
		f("failure"+name, x)
	}
}

// fileQuestions returns every question about files, in the language used now.
func fileQuestions(t *testing.T) []asked {
	d := newFileDriver(t, "a.txt", "b.txt")
	a := &asker{d: d}
	u, l := d.u, d.u.lister()

	for k := job.Copy; k <= job.Grant; k++ {
		a.question(fmt.Sprint("kind ", int(k)), failureQuestion(1, k, &job.Failure{Error: job.Error{Err: errors.New("why")}}))
	}
	for typ := job.LinkShortcut; typ <= job.LinkJunction; typ++ {
		q, _ := questionOf(job.Info{Spec: job.Spec{Kind: job.Link, LinkType: typ}, Failure: &job.Failure{Error: job.Error{Err: errors.New("why")}}})
		a.question(fmt.Sprint("link ", int(typ)), q)
	}
	failureFlags(func(name string, x job.Failure) {
		x.Error = job.Error{Path: `C:\a`, Err: errors.New("why")}
		a.question(name, failureQuestion(1, job.Delete, &x))
	})
	for _, c := range []struct {
		name string
		f    job.Failure
	}{
		{"maybe same", job.Failure{CanForce: true, Error: job.Error{Path: `C:\a`, Err: job.ErrMaybeSame}}},
		{"no bin", job.Failure{CanDelete: true, Error: job.Error{Path: `C:\a`, Err: job.ErrNoBin}}},
		{"inexact", job.Failure{CanDelete: true, Error: job.Error{Path: `C:\a.`, Err: winpath.ErrInexact}}},
		{"inside", job.Failure{CanDelete: true, Error: job.Error{Path: `C:\a`, Err: &job.InsideError{Name: `x\b `}}}},
		{"not elevated", job.Failure{Error: job.Error{Path: `C:\a`, Err: fs.ErrPermission}, ElevateErr: errors.New("reason.")}},
	} {
		a.question(c.name, failureQuestion(1, job.Recycle, &c.f))
	}
	entry := func(size, mt int64) vfs.Entry { return vfs.Entry{Size: size, ModTime: mt} }
	day := time.Date(2026, 1, 2, 3, 4, 0, 0, time.Local).Unix()
	for _, c := range []struct {
		name     string
		src, dst vfs.Entry
	}{
		{"same", entry(1500, day), entry(1500, day)},
		{"newer", entry(1500, day+86400), entry(1500, day)},
		{"larger", entry(2500, day), entry(1500, day)},
		{"both", entry(2500, day+86400), entry(1500, day)},
		{"mixed", entry(2500, day), entry(1500, day+86400)},
	} {
		a.question("conflict "+c.name, conflictQuestion(1, &job.Conflict{Dst: filepath.Join("dir", "a.txt"), SrcEntry: c.src, DstEntry: c.dst}))
	}

	one, two := []string{l.Join("a.txt")}, []string{l.Join("a.txt"), l.Join("b.txt")}
	u.settings.Lister.ConfirmRecycle = true
	for _, c := range []struct {
		name  string
		paths []string
	}{{"one", one}, {"two", two}} {
		a.open("recycle "+c.name, func() { u.remove(l, c.paths, false) })
		a.open("delete "+c.name, func() { u.remove(l, c.paths, true) })
		a.open("bin "+c.name, func() { u.removeFromBin(l, c.paths) })
	}
	for _, paths := range [][]string{nil, one, two} {
		a.open(fmt.Sprint("empty bin of ", len(paths)), func() { u.askEmptyBin(l, paths) })
	}
	a.open("new folder", func() { u.newFoldersMulti = false; u.newFoldersDialog(l) })
	a.open("new folders", func() { u.newFoldersMulti = true; u.newFoldersDialog(l) })
	a.open("new folder again", func() { u.newFoldersAsk(l, l.Path, false, "x", "reason") })
	for _, n := range []int{1, 2, 5} {
		a.open(fmt.Sprint("quit ", n), func() { u.askQuit(n, func() {}) })
	}

	f := app.AdminFile{Path: `C:\in\a.exe`}
	f.Entry.Name, f.Entry.Size = "a.exe", 1500
	for _, c := range []struct {
		name string
		p    program
	}{
		{"", program{place: f.Path}},
		{" elsewhere", program{place: `D:\b.exe`}},
		{" internet", program{place: f.Path, from: originInternet}},
		{" unknown", program{place: f.Path, from: originUnknown}},
		{" no id", program{err: errNoID}},
	} {
		a.open("program"+c.name, func() { u.askAdminProgram(l, f, c.p) })
	}
	target := `C:\in\t.exe`
	for _, c := range []struct {
		name string
		link platform.Link
	}{
		{"", platform.Link{Target: target, Dir: platform.StartDir(target)}},
		{" args", platform.Link{Target: target, Dir: platform.StartDir(target), Args: "-x"}},
		{" folder", platform.Link{Target: target, Dir: `D:\work`}},
		{" long", platform.Link{Target: target, Args: strings.Repeat("x", maxExtraParams+1)}},
	} {
		a.open("shortcut"+c.name, func() { u.askAdminShortcut(l, f, c.link, func() {}) })
	}
	for _, copies := range []bool{false, true} {
		u.settings.Lister.AdminCopies = copies
		for _, c := range []struct {
			name string
			o    opener
		}{
			{"", opener{exe: `C:\e.exe`}},
			{" params", opener{exe: `C:\e.exe`, extra: "-p a.exe"}},
			{" runs", opener{exe: `C:\e.exe`, runs: true}},
			{" runs internet", opener{exe: `C:\e.exe`, runs: true, from: originInternet}},
			{" runs unknown", opener{exe: `C:\e.exe`, runs: true, from: originUnknown}},
			{" none", opener{err: errLongParams}},
		} {
			a.open(fmt.Sprintf("file%s, copies %v", c.name, copies), func() { u.askAdminFile(l, f, c.o) })
		}
	}
	for _, c := range []struct{ name, dir, place string }{
		{"folder", `C:\in`, `C:\in`},
		{"folder elsewhere", `C:\in`, `D:\in`},
		{"drive", `C:\`, `C:\`},
		{"drive elsewhere", `C:\in`, `D:\`},
	} {
		a.open("grant "+c.name, func() { u.askGrant(l, c.dir, platform.Folder{Path: c.place}) })
	}
	return a.all
}

// checkGolden compares the questions with testdata/file; with
// DUXNAV_GOLDEN=1 it writes the file instead.
func checkGolden(t *testing.T, file string, qs []asked) {
	t.Helper()
	var b strings.Builder
	for _, q := range qs {
		b.WriteString(q.String())
	}
	path := filepath.Join("testdata", file)
	if os.Getenv("DUXNAV_GOLDEN") == "1" {
		if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "== ")
	got := strings.Split(b.String(), "== ")
	if len(got) != len(want) {
		t.Fatalf("%d questions, want %d", len(got)-1, len(want)-1)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Errorf("got:\n%s\nwant:\n%s", got[i], want[i])
		}
	}
}

// TestQuestionsEnglish: the English questions about files, word for word.
func TestQuestionsEnglish(t *testing.T) {
	checkGolden(t, "questions-en.txt", fileQuestions(t))
}

// TestQuestionsGerman: the same questions in German.
func TestQuestionsGerman(t *testing.T) {
	useLanguage(t, "de")
	checkGolden(t, "questions-de.txt", fileQuestions(t))
}

// untranslated returns what of s is outside the brackets of the pseudo
// language.
func untranslated(s string) string {
	var b strings.Builder
	depth := 0
	for _, r := range s {
		switch {
		case r == '[':
			depth++
		case r == ']':
			depth--
		case depth == 0:
			b.WriteRune(r)
		}
	}
	return strings.TrimSpace(b.String())
}

// TestQuestionsTranslated: every title, text, option and button of the
// questions is translated; only paths and foreign reasons are not.
func TestQuestionsTranslated(t *testing.T) {
	useLanguage(t, i18n.PseudoTag)
	qs := fileQuestions(t)
	foreign := []string{"", "()", "()\n ()", "why", `C:\a`, `C:\a.`, `why: C:\a`, `C:\in\a.exe`, `C:\in`, `C:\`}
	for _, q := range qs {
		for _, s := range append([]string{q.dlg.Title}, q.dlg.Buttons...) {
			if !isPseudo(s) {
				t.Errorf("%s: %q is not translated", q.name, s)
			}
		}
		if q.dlg.Option != "" && !isPseudo(q.dlg.Option) {
			t.Errorf("%s: option %q is not translated", q.name, q.dlg.Option)
		}
		for line := range strings.SplitSeq(q.dlg.Text, "\n\n") {
			if rest := untranslated(line); !slices.Contains(foreign, rest) {
				t.Errorf("%s: %q of %q is not translated", q.name, rest, line)
			}
		}
	}
	if len(qs) < 100 {
		t.Errorf("only %d questions", len(qs))
	}
}

// TestFailureButtons: whatever can be done about a failure, in every
// language the same buttons do the same, and the one selected first never
// deletes, replaces or cancels.
func TestFailureButtons(t *testing.T) {
	labels := map[job.ErrorAction]i18n.Msg{
		job.Retry: "Retry", job.RetryElevated: "Retry as admin", job.SkipAllErrors: "Skip all",
		job.Force: "Undo anyway", job.DeletePermanently: "Delete permanently", job.DeleteAll: "Delete all permanently",
	}
	type choice struct {
		actions []job.ErrorAction
		def     int
	}
	seen := map[string]choice{}
	for _, tag := range []string{"en", "de", i18n.PseudoTag} {
		useLanguage(t, tag)
		failureFlags(func(name string, x job.Failure) {
			x.Error = job.Error{Path: `C:\a`, Err: errors.New("why")}
			q := failureQuestion(1, job.Delete, &x)
			if n := len(q.dlg.Buttons); len(q.actions) != n-1 && !x.NoSkip || len(q.actions) != n && x.NoSkip {
				t.Fatalf("%s, %s: %d buttons, %d actions", tag, name, n, len(q.actions))
			}
			for i, a := range q.actions {
				want := i18n.T(labels[a])
				if a == job.SkipError {
					want = i18n.T("Skip")
					if x.NoSkip {
						want = i18n.T("Roll back")
					}
				}
				if q.dlg.Buttons[i] != want {
					t.Errorf("%s, %s: button %q for %q", tag, name, q.dlg.Buttons[i], want)
				}
			}
			if q.def < 0 || q.def >= len(q.actions) {
				t.Fatalf("%s, %s: button %d is selected", tag, name, q.def)
			}
			switch q.actions[q.def] {
			case job.Force, job.DeletePermanently, job.DeleteAll:
				t.Errorf("%s, %s: %q is selected", tag, name, q.dlg.Buttons[q.def])
			}
			c := choice{q.actions, q.def}
			if tag == "en" {
				seen[name] = c
			} else if old := seen[name]; old.def != c.def || !slices.Equal(old.actions, c.actions) {
				t.Errorf("%s, %s: %v, in English %v", tag, name, c, old)
			}
		})
	}
	if len(seen) != 64 {
		t.Errorf("%d combinations", len(seen))
	}
}

// TestFileHintsTranslated: the hints at the fields, the error of the
// clipboard and the button of a plain message.
func TestFileHintsTranslated(t *testing.T) {
	d := newFileDriver(t, "a.txt")
	u, l := d.u, d.u.lister()
	useLanguage(t, i18n.PseudoTag)
	for name, s := range map[string]string{
		"names":     validateFolders(&widget.Dialog{}, widget.DialogResult{Text: "a?b\nc?d", Checked: true}),
		"file":      folderErrorText("dir", "x", job.Error{Path: filepath.Join("dir", "x"), Err: fs.ErrExist}),
		"in":        folderErrorText("dir", filepath.Join("x", "y"), job.Error{Path: filepath.Join("dir", "x"), Err: fs.ErrExist}),
		"one":       newFoldersText(false),
		"multi":     newFoldersText(true),
		"clipboard": i18n.ErrText(errClipStuck),
	} {
		if !isPseudo(s) {
			t.Errorf("%s: %q is not translated", name, s)
		}
	}
	for text, name := range map[string]string{" ": "empty", "a?b": "invalid"} {
		p := u.pane(0)
		u.renameEntry(p, l.IndexOf("a.txt"), "", "")
		u.finishRename(p, text, 0)
		if h := p.tv.list.RenameError(); !isPseudo(h) {
			t.Errorf("%s name: hint %q", name, h)
		}
	}
	u.newFoldersDialog(l)
	if s := u.dlg.InputText(); !isPseudo(s) {
		t.Errorf("suggested name %q is not translated", s)
	}
	u.dlg.Close()
	u.dlgDone = nil
	u.showError("x", "y")
	if s := u.dlg.Buttons[0]; !isPseudo(s) {
		t.Errorf("%q is not translated", s)
	}
}

// TestFileErrorsTranslated: the reasons that reach the questions are
// translated and still found by errors.Is.
func TestFileErrorsTranslated(t *testing.T) {
	useLanguage(t, "de")
	for _, err := range []error{
		elevation.ErrBlocked, clip.ErrEmpty, clip.ErrBusy, stage.ErrNoSpace, platform.ErrOtherProgram,
		job.ErrMaybeSame, job.ErrElevationDeclined, errClipStuck, errLongParams, errNoID, errCopiesOff,
		platform.CheckBatch(`C:\a%b%.cmd`),
	} {
		if got := i18n.ErrText(err); got == err.Error() {
			t.Errorf("%q is not translated", got)
		}
		if !errors.Is(fmt.Errorf("x: %w", err), err) {
			t.Errorf("%v is not found", err)
		}
	}
}

// busyClip is a clipboard with files that another program holds open.
type busyClip struct{ *fakeClip }

func (busyClip) Available() clip.Content            { return clip.Content{Files: true} }
func (busyClip) ReadFiles() ([]string, bool, error) { return nil, false, clip.ErrBusy }
func (busyClip) WriteFiles([]string, bool) error    { return clip.ErrBusy }

// TestClipboardErrorsTranslated: copying, pasting and pasting links say in
// the language of the interface why they failed; so does a message of the
// lister.
func TestClipboardErrorsTranslated(t *testing.T) {
	d := newFileDriver(t, "a.txt")
	u, l := d.u, d.u.lister()
	fc := testClip(t)
	osClip = busyClip{fc}
	defer func() { osClip = fc }()
	useLanguage(t, "de")
	for name, f := range map[string]func(){
		"copy":  func() { u.clipPaths([]string{l.Join("a.txt")}, false, clipKinds{}) },
		"paste": func() { u.paste(l, l.Path) },
		"links": func() { u.pasteLinks(l, l.Path, job.LinkShortcut, false) },
	} {
		f()
		d.waitFor(name, func() bool { return u.dlg.IsOpen() })
		if u.dlg.Title != "Zwischenablage" || u.dlg.Text != "ein anderes Programm benutzt gerade die Zwischenablage" {
			t.Errorf("%s: %q, %q", name, u.dlg.Title, u.dlg.Text)
		}
		u.dlg.Close()
		d.settle()
	}
	osClip = fc
	impatientClip(t, 50*time.Millisecond)
	fc.WriteFiles([]string{l.Join("a.txt")}, false)
	release := fc.holdOpen()
	u.paste(l, l.Path)
	d.waitFor("stuck", func() bool { return u.dlg.IsOpen() })
	if u.dlg.Title != "Zwischenablage" || u.dlg.Text != "die Zwischenablage reagiert nicht" {
		t.Errorf("stuck: %q, %q", u.dlg.Title, u.dlg.Text)
	}
	release()
	d.waitFor("free", func() bool { return !clipBusy() })
	u.dlg.Close()
	l.Message = "x"
	u.takeMessages()
	if d.tq().Title != "Fehler" {
		t.Errorf("message of the lister: %q", d.tq().Title)
	}
}

// TestFolderElsewhereTranslated: the hint that a new folder failed names in
// the language of the interface the folder the list has left.
func TestFolderElsewhereTranslated(t *testing.T) {
	d, root := openNewFolders(t, true)
	useLanguage(t, i18n.PseudoTag)
	os.WriteFile(filepath.Join(root, "f"), nil, 0o644)
	d.typeLines("g", "f")
	d.key(key.NameReturn, key.ModShortcut)
	d.waitFor("the hint", func() bool { return d.u.dlg.Error() != "" })
	if got := d.u.dlg.Error(); !isPseudo(got) || !strings.Contains(got, root) {
		t.Errorf("hint %q", got)
	}
}

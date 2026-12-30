package ui

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// errAnyErrno is an error of the system.
const errAnyErrno = syscall.Errno(5)

// useGerman makes the interface German for the rest of the test.
func useGerman(t *testing.T) {
	t.Helper()
	resetLanguage(t)
	c, _, err := i18n.Load("de", nil)
	if err != nil {
		t.Fatal(err)
	}
	i18n.Use(c)
}

// TestJobErrorsTranslated: the reason of an error is in the language of the
// interface wherever it is shown, in an open window from its next frame on.
func TestJobErrorsTranslated(t *testing.T) {
	denied := job.Error{Path: "a", Err: fs.ErrPermission, Asked: true}
	if got := errorLine(denied); got != "Access denied (skipped, cannot retry)" {
		t.Errorf("English: %q", got)
	}
	useGerman(t)
	if got := errorLine(denied); !strings.HasPrefix(got, "Zugriff verweigert (") {
		t.Errorf("page Errors: %q", got)
	}
	if q := failureQuestion(1, job.Copy, &job.Failure{Error: denied}); q.dlg.Text != "Zugriff verweigert: a" {
		t.Errorf("question: %q", q.dlg.Text)
	}
	if got := validateFolders(&widget.Dialog{}, widget.DialogResult{Text: ".."}); got != `"..": ungültiger Name` {
		t.Errorf("name of a new folder: %q", got)
	}
	if got := folderErrorText("dir", "x", denied); got != `"x": Zugriff verweigert` {
		t.Errorf("new folder: %q", got)
	}
}

// TestElevateErrTranslated: the sentence ends with one dot, whether the
// reason has one or not.
func TestElevateErrTranslated(t *testing.T) {
	question := func(why string) string {
		q := failureQuestion(1, job.Copy, &job.Failure{Error: job.Error{Path: "a", Err: fs.ErrPermission}, ElevateErr: errors.New(why)})
		return q.dlg.Text
	}
	for _, why := range []string{"why", "why."} {
		if got, want := question(why), "Access denied: a\n\nRunning as administrator failed: why."; got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
	useGerman(t)
	i18n.SetSystemText(func(uint32, string) string { return "Deutscher Grund." })
	t.Cleanup(func() { i18n.SetSystemText(platform.ErrorText) })
	q := failureQuestion(1, job.Copy, &job.Failure{Error: job.Error{Path: "a", Err: fs.ErrPermission}, ElevateErr: errAnyErrno})
	if want := "Zugriff verweigert: a\n\nDas Ausführen als Administrator ist fehlgeschlagen: Deutscher Grund."; q.dlg.Text != want {
		t.Errorf("%q, want %q", q.dlg.Text, want)
	}
}

// TestRenameAgainTranslated: a rename that failed comes back with its reason
// in German.
func TestRenameAgainTranslated(t *testing.T) {
	useGerman(t)
	d := newFileDriver(t, "a.txt")
	l := d.u.lister()
	e := job.Error{Path: filepath.Join(l.Path, "a.txt"), Err: fs.ErrExist}
	if !d.u.renameAgain(jobFollow{l: l, renameFrom: "a.txt", renameTo: "b.txt"}, e) {
		t.Fatal("the rename does not come back")
	}
	if got := d.u.pane(0).tv.list.RenameError(); got != "Schon vorhanden" {
		t.Errorf("hint %q", got)
	}
}

// TestSystemTexts: the window shows the texts of Windows, not only those of
// the tests.
func TestSystemTexts(t *testing.T) {
	useGerman(t)
	want := platform.ErrorText(uint32(errAnyErrno), "de")
	if want == "" {
		t.Skip("the system has no texts")
	}
	if got := i18n.ErrText(errAnyErrno); got != want {
		t.Errorf("%q, want %q", got, want)
	}
}

// TestTreeRenameAgainTranslated: the same for a folder of the tree.
func TestTreeRenameAgainTranslated(t *testing.T) {
	useGerman(t)
	d, root := newTreeDriver(t, "a")
	m := d.u.tree.model
	d.waitFor("the folder in the tree", func() bool { return treeNodeOf(m, root) != nil })
	if !d.u.treeRenameAgain(jobFollow{treeFrom: root, renameTo: "b"}, job.Error{Path: root, Err: fs.ErrExist}) {
		t.Fatal("the rename does not come back")
	}
	if got := d.u.tree.view.RenameError(); got != "Schon vorhanden" {
		t.Errorf("hint %q", got)
	}
}

// TestRenamePanelAgainTranslated: and for the panel Rename.
func TestRenamePanelAgainTranslated(t *testing.T) {
	useGerman(t)
	d := renamePanelDriver(t, []string{"a.txt"}, []string{"a.txt"})
	r := &d.u.renamePanel
	ret := &renameReturn{steps: r.steps, items: r.flat}
	d.key(key.NameEscape, 0)
	d.frame()
	l := d.u.lister()
	d.u.renamePanelAgain(jobFollow{l: l, dir: l.Path, renamePanel: ret}, job.Error{Path: l.Path, Err: fs.ErrPermission})
	if !strings.HasPrefix(i18n.ErrText(r.reason), "Zugriff verweigert") {
		t.Errorf("reason %q", r.reason)
	}
}

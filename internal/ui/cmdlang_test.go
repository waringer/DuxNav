package ui

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/i18n"
)

// syntaxLines are lines with a mistake in the command itself: what is wrong
// is told in English in every language.
var syntaxLines = []string{
	`Foo`, `"Go"`, `Go "`, `Copy BAR=1`, `Copy BOTH=1`, `Go UP=1`, `Go COUNT=x BACK`, `Go COUNT=0 BACK`, `Go UP BACK`, `Go`,
	`Go PATH=`, `Go NEWTAB`, `Go UP BACKGROUND`, `Go UP COUNT=2`, `Go UP MENU`, `Go BACK MENU COUNT=2`,
	`Set`, `Set SORT=foo`, `Set SORT=name THEN=name`, `Select DESELECT ALL`, `Cursor UP EXTEND KEEPSEL=1`,
	`Run`, `Run PATH=x.exe DIRECT ADMIN`, `Run PATH=x.exe {foo}`, `Run PATH=x.exe {file`, `Run PATH={sel}`, `Run PATH=x.exe a{sel}`,
	`Run PATH=x.exe {prompt}`, `Run PATH=x.exe {prompt:{a}}`, `Run PATH=x.exe {prompt:a|{prompt:b}}`,
	`Open CONTAINING LINKTARGET`, `Open LINKTARGET x`, `Open BACKGROUND x`,
	`Rename RECURSIVE`, `Rename CLOSE`, `Clipboard COPY TYPE=symbolic`, `Clipboard PASTELINK RELATIVE`, `Clipboard COPY TO=x`, `Clipboard PASTE x`,
	`Jobs SKIP`, `Search CASE NAME=x`, `Search CONTAINS=`, `Search PANEL NAME=x`, `Search CLOSE`, `Search STOP NAME=x`, `Search NAME=x NEWTAB HERE`,
	`Favorite MENU PATH=x`, `TabGroup LOAD=x BOTH`, `Tree REFRESH NEWTAB`, `Tree OPEN NEWTAB OTHER`, `Tree OPEN BACKGROUND`, `Tree REFRESH PERMANENT`,
}

// commandFailed runs line and notes how it says that it failed.
func (a *asker) commandFailed(name, line string) {
	a.d.t.Helper()
	d, u := a.d, a.d.u
	x := u.toolbarTarget()
	var out error
	ended := false
	done := func(err error) { out, ended = err, true }
	if err := u.runCommandOn(d.gtx(), x, line, done); !errors.Is(err, errPending) {
		done(err)
	}
	d.waitFor(line, func() bool { return ended })
	if out == nil {
		d.t.Errorf("%s: did not fail", line)
		return
	}
	a.open(name, func() { u.cmdError(x, line, out) })
}

// failedCommands returns how commands fail in the language used now; root
// is the folder they run in.
func failedCommands(t *testing.T) (qs []asked, root string) {
	d, _ := dualFileDriver(t, "a.txt", "b.txt")
	u, a := d.u, &asker{d: d}
	root = u.lister().Path
	if err := os.Mkdir(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	u.lister().Refresh()
	d.settle()
	holdRun(t, func() error { return errors.New("why") })

	for _, line := range syntaxLines {
		a.commandFailed("syntax "+line, line)
	}
	for _, line := range []string{
		`Copy TO=nowhere\`, `Copy TO=nowhere\x`, `Copy TO=b.txt\`, `Copy TO=a?b`,
		`Jobs ABORT ID=99`, `Open NEWTAB b.txt`, `Undo`,
		`Run PATH=nosuch.exe`, `Run EACH PATH=nosuch.exe`,
	} {
		a.commandFailed(line, line)
	}
	a.commandFailed("link target", `Open LINKTARGET`)
	a.open("target of no link", func() {
		var out error
		ended := false
		c := &cmdCtx{cmdTarget: u.toolbarTarget(), u: u, gtx: d.gtx(), done: func(err error) { out, ended = err, true }}
		if err := openLinkTarget(c, command.Args{}, filepath.Join(root, "gone")); !errors.Is(err, errPending) {
			t.Fatal(err)
		}
		d.waitFor("no link", func() bool { return ended })
		u.cmdError(u.toolbarTarget(), "Open LINKTARGET", out)
	})
	a.open("run each", func() {
		u.settings.Lister.RunEachAsk = new(1)
		_ = u.runCommandOn(d.gtx(), u.toolbarTarget(), `Run EACH PATH=x\nosuch.exe`, nil)
	})
	u.settings.Lister.RunEachAsk = nil
	a.open("no answer", func() { u.cmdError(u.toolbarTarget(), "Open x", errNoAnswer(30*time.Second)) })
	a.open("still running", func() { u.cmdError(u.toolbarTarget(), "Open x", errStillRunning("Open")) })

	for _, l := range presetLocations {
		vp := viewPreset{Name: "P", View: "details", Location: l.name}
		u.presets = []viewPreset{vp}
		if presetFits(vp, app.KindNone) {
			u.lister().Navigate(app.ThisPC)
			d.settle()
		}
		a.commandFailed("preset for "+l.name, `Preset APPLY=P`)
		u.lister().Navigate(root)
		d.settle()
	}
	u.presets = nil
	u.favorites.Err = errors.New("why")
	a.commandFailed("locked favorites", `Favorite ADD`)
	u.favorites.Err = nil
	u.groupsErr = errors.New("why")
	a.commandFailed("locked groups", `TabGroup SAVE`)
	u.groupsErr = nil

	u.lister().Navigate(app.ThisPC)
	d.settle()
	for _, line := range []string{`Run PATH=x.exe {sel}`, `Run PATH=x.exe {file}`, `Run PATH=x.exe {source}`, `Search NAME=x`, `Search NAME=x FROM=""`} {
		a.commandFailed("This PC "+line, line)
	}
	u.lister().Navigate(root)
	d.settle()
	u.ws.ToggleDual()
	d.settle()
	for _, line := range []string{`Run PATH=x.exe {dest}`, `Copy`, `Focus OTHER`} {
		a.commandFailed("one lister "+line, line)
	}
	for i := range a.all {
		dlg := &a.all[i].dlg
		dlg.Text = strings.ReplaceAll(dlg.Text, root, `R:\root`)
		dlg.Buttons = append([]string(nil), dlg.Buttons...)
	}
	return a.all, root
}

// TestCommandsGerman: how commands fail in German, word for word.
func TestCommandsGerman(t *testing.T) {
	useLanguage(t, "de")
	qs, _ := failedCommands(t)
	checkGolden(t, "commands-de.txt", qs)
}

// TestCommandsTranslated: what fails where a command runs is told in the
// language of the interface, a mistake in the line in English as a whole.
func TestCommandsTranslated(t *testing.T) {
	en, _ := failedCommands(t)
	useLanguage(t, i18n.PseudoTag)
	qs, _ := failedCommands(t)
	// Words of the commands, the program that failed, and paths.
	keep := regexp.MustCompile(`^(TO:|TO: CreateFile R:.root.a[?]b:|Open:|Undo:|Run:|Search:|Preset APPLY:|Favorite ADD:|TabGroup SAVE:|Open LINKTARGET:)?( ?nosuch\.exe: why)?$`)
	for i, q := range qs {
		for _, s := range append([]string{q.dlg.Title}, q.dlg.Buttons...) {
			if !isPseudo(s) {
				t.Errorf("%s: %q is not translated", q.name, s)
			}
		}
		if strings.HasPrefix(q.name, "syntax ") || strings.HasSuffix(q.name, `FROM=""`) {
			if q.dlg.Text != en[i].dlg.Text {
				t.Errorf("%s: %q in English, %q here", q.name, en[i].dlg.Text, q.dlg.Text)
			}
			continue
		}
		_, why, ok := strings.Cut(q.dlg.Text, "\n")
		if !ok { // a question
			why = q.dlg.Text
		}
		if rest := untranslated(why); !keep.MatchString(rest) {
			t.Errorf("%s: %q of %q is not translated", q.name, rest, why)
		}
	}
}

// TestCommandErrorsStay: the errors commands are told apart by are found in
// every language, and the log has them in English.
func TestCommandErrorsStay(t *testing.T) {
	useLanguage(t, "de")
	d, _ := dualFileDriver(t, "a.txt")
	for _, err := range []error{
		command.ErrDisabled, errStillRunning("Open"), fileLocked("Favorite ADD", "favorites.json"),
		errPresetElsewhere(viewPreset{Name: "P", View: "details"}),
	} {
		if !errors.Is(err, command.ErrDisabled) {
			t.Errorf("%v is not ErrDisabled", err)
		}
	}
	d.u.ws.ToggleDual()
	d.settle()
	if err := d.u.runCommandOn(d.gtx(), d.u.toolbarTarget(), "Focus OTHER", nil); !errors.Is(err, errNoOther) || err.Error() != "no other lister" || i18n.ErrText(err) != "kein anderer Lister" {
		t.Errorf("Focus OTHER: %v", err)
	}
	b := captureLog(t)
	dlog.SetLevel(dlog.Debug)
	logCommand(d.u.toolbarTarget(), "Copy", errNoOther)
	if s := b.take(); !strings.Contains(s, "failed: no other lister") {
		t.Errorf("log: %s", s)
	}
}

// TestCommandBarsGerman: the hints of the command bar and the bar of {prompt},
// the dialog instead of them, and what they say while a line runs.
func TestCommandBarsGerman(t *testing.T) {
	useLanguage(t, "de")
	d, _ := dualFileDriver(t, "a.txt")
	u, tv := d.u, d.tv()
	const want = "keine Antwort nach 30s"
	err := errNoAnswer(30 * time.Second)

	run := &cmdRun{}
	tv.cmdRun, tv.cmdBar.Open = run, true
	u.commandBarDone(tv, u.lister(), run, "Copy", err)
	if tv.cmdBar.Hint != want {
		t.Errorf("command bar: %q", tv.cmdBar.Hint)
	}
	tv.cmdBar.Open = false
	u.commandBarDone(tv, u.lister(), run, "Copy", err)
	if dlg := &tv.ask.dlg; dlg.Title != "Befehl fehlgeschlagen" || dlg.Text != "Copy\n"+want {
		t.Errorf("dialog %q: %q", dlg.Title, dlg.Text)
	}
	u.cancelTab(u.lister())

	u.prompt = &promptState{x: u.toolbarTarget(), run: run}
	tv.promptBar.Open = true
	u.promptDone(tv, u.prompt, err)
	if tv.promptBar.Hint != want {
		t.Errorf("prompt: %q", tv.promptBar.Hint)
	}
	if s := i18n.T(runningInfo); s != "Läuft… Esc bricht ab" {
		t.Errorf("running: %q", s)
	}
	for m, want := range map[error]string{
		i18n.Errorf("FROM must be a folder: %s", "x"):         "FROM muss ein Ordner sein: x",
		i18n.Errorf("no folder to search in here; give FROM"): "hier gibt es keinen Ordner zum Durchsuchen; gib FROM an",
	} {
		if s := i18n.ErrText(m); s != want {
			t.Errorf("%v: %q", m, s)
		}
	}
	u.presetMissing(i18n.T("Preset"), "P")
	if u.dlg.Text != "Das Preset „P“ gibt es nicht." && u.dlg.Text != "Das Preset „P“ gibt es nicht mehr." {
		t.Errorf("no preset: %q", u.dlg.Text)
	}
}

// TestCommandsEnglish: how commands fail in English, word for word.
func TestCommandsEnglish(t *testing.T) {
	qs, _ := failedCommands(t)
	checkGolden(t, "commands-en.txt", qs)
}

// TestMissedGerman: messages that the checks before a command mostly keep
// from being shown, and the dialog of a line run from the folder tree.
func TestMissedGerman(t *testing.T) {
	useLanguage(t, "de")
	d, _ := dualFileDriver(t, "a.txt")
	u := d.u
	run := func(line string, f func(c *cmdCtx, a command.Args) error) error {
		t.Helper()
		x := u.toolbarTarget()
		call, err := command.Parse(line)
		if err != nil {
			t.Fatal(err)
		}
		_, a, err := commands.Bind(testContext{}, call)
		if err != nil {
			t.Fatal(err)
		}
		return f(&cmdCtx{cmdTarget: x, u: u, gtx: d.gtx()}, a)
	}
	dialog := func(what, title, text string) {
		t.Helper()
		if u.dlg.Title != title || !strings.Contains(u.dlg.Text, text) {
			t.Errorf("%s: %q: %q", what, u.dlg.Title, u.dlg.Text)
		}
		u.dlg.Close()
	}
	if err := run("Preset DELETE=P", runPreset); err != nil {
		t.Fatal(err)
	}
	dialog("no preset", "Preset", "Das Preset „P“ gibt es nicht.")
	u.presetsErr = errors.New("why")
	if err := run("Preset DELETE=P", runPreset); err != nil {
		t.Fatal(err)
	}
	dialog("presets locked", "Preset", "P")
	u.presetsErr = nil

	x := u.toolbarTarget()
	x.tree = true
	u.cmdError(x, "Copy", errNoOther)
	dialog("tree", "Befehl fehlgeschlagen", "Copy\nkein anderer Lister")
}

// testContext is a context without files.
type testContext struct{}

func (testContext) Source() string       { return "" }
func (testContext) Dest() (string, bool) { return "", false }
func (testContext) Items() []string      { return nil }

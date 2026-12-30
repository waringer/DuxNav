package ui

import (
	"encoding/json"
	"errors"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/backup"
	"github.com/waringer/DuxNav/internal/i18n"
	dwidget "github.com/waringer/DuxNav/internal/ui/widget"
	"github.com/waringer/DuxNav/internal/update"
	"github.com/waringer/DuxNav/internal/version"
)

// releaseDriver is updateDriver for a release build that asks nobody: no
// check is started, the state is set by the test.
func releaseDriver(t *testing.T) *uiDriver {
	t.Helper()
	old := appVersion
	appVersion = func() string { return testRelease }
	t.Cleanup(func() { appVersion = old })
	dir := t.TempDir()
	updateStageDirHook.use(t, func() (string, error) { return filepath.Join(dir, "update"), nil })
	updateExeHook.use(t, func() (string, error) { return filepath.Join(dir, update.ExeName), nil })
	d, _ := updateDriver(t, `{"version": 1, "update": {"check": false}}`)
	d.u.closeWindow = func() {}
	return d
}

// longAgo is a time of a check that shows with its day.
var longAgo = time.Date(2025, 12, 30, 14, 3, 0, 0, time.Local)

// testDownload is a download that has loaded done of total.
func testDownload(manual bool, done, total int64) *updateDownload {
	d := &updateDownload{tag: testNewer, cancel: func() {}, manual: manual}
	d.done.Store(done)
	d.total.Store(total)
	return d
}

// updateState is a state of the check and what it is called.
type updateState struct {
	name string
	set  func(u *Window)
}

var updateStates = []updateState{
	{"off", func(*Window) {}},
	{"not checked", func(u *Window) { on := true; u.settings.Update.Check = &on }},
	{"question", func(u *Window) { u.settings.Update.Check = nil }},
	{"up to date", func(u *Window) { u.upd.checked = longAgo }},
	{"available", func(u *Window) { u.upd.checked, u.upd.found.Tag = longAgo, testNewer }},
	{"checking", func(u *Window) { u.upd.run = &updateRun{cancel: func() {}} }},
	{"check failed", func(u *Window) { u.upd.err, u.upd.errAt = errors.New("why"), longAgo }},
	{"download failed", func(u *Window) {
		u.upd.found.Tag, u.upd.inst.err, u.upd.inst.errAt = testNewer, errors.New("why"), longAgo
	}},
	{"download starts", func(u *Window) { u.upd.inst.dl = testDownload(true, 0, 0) }},
	{"download", func(u *Window) { u.upd.inst.dl = testDownload(true, 84, 200) }},
	{"ready", func(u *Window) { u.upd.inst.staged = testNewer }},
	{"ready, as administrator", func(u *Window) {
		u.upd.inst.staged = testNewer
		updateAsAdminHook.use(u.testT(), func() bool { return true })
	}},
	{"installed", func(u *Window) { u.upd.inst.updatedFrom = "Alpha-2026-12-01.01" }},
}

// updateTexts returns what the check for new versions, the installation and
// the About dialog show in the language tag.
func updateTexts(t *testing.T, tag string) []asked {
	d := releaseDriver(t)
	u := d.u
	d.speak(tag)
	a := &pageAsker{asker: asker{d: d}, hide: []string{version.Version(), "VERSION", version.GoVersion(), "GO", version.Target(), "TARGET"}}
	check := u.settings.Update.Check
	for _, s := range updateStates {
		t.Run(s.name, func(t *testing.T) { // for the hooks
			current = t
			u.upd, u.settings.Update.Check = updateCheck{}, check
			s.set(u)
			d.frame()
			st, _, _, _ := u.updateStatus()
			act, _ := u.updateAction()
			a.add(s.name, st, act)
			r := u.upd.ask.closeRect.Union(u.upd.news.closeRect)
			if !r.Empty() {
				a.add(s.name+": line", a.texts(image.Rect(0, r.Min.Y, farAway, r.Max.Y))...)
			}
		})
	}
	current = nil
	u.upd, u.settings.Update.Check = updateCheck{}, check

	u.upd.checked, u.upd.found.Tag = longAgo, testNewer
	a.open("about", func() {
		u.showAbout()
		d.frame()
		o, l := u.dlg.BodyOrigin(), u.about.linkAt
		a.add("about: body", a.texts(image.Rect(o.X, o.Y, o.X+l.Min.X+l.Max.X, o.Y+l.Max.Y+60))...)
	})
	failed := func(err error) func() {
		return func() { u.downloaded(testDownload(true, 0, 0), update.Stage{}, err) }
	}
	a.open("cannot be downloaded", failed(errors.New("why")))
	a.open("cannot be downloaded, damaged", failed(update.ErrDamaged))
	a.open("not verified", failed(update.UnverifiedError{Reason: errors.New("why")}))
	updateAsAdminHook.use(t, func() bool { return true })
	a.open("as administrator", u.runUpdateAction)
	for _, why := range []string{"why", update.ErrDamaged.Error()} {
		dir, _ := updateStageDir()
		exe, _ := updateExe()
		data, err := json.Marshal(update.Stage{Tag: testNewer, From: testRelease, Exe: exe, Sum: "x", Failed: why})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(dir, "stage.json"), string(data))
		u.loadUpdateStage()
		d.waitFor("the dialog", u.dlg.IsOpen)
		a.open("not installed", func() {})
	}
	u.upd = updateCheck{}
	a.add("Update INSTALL", i18n.ErrText(d.runOn("Update INSTALL")))
	appVersion = func() string { return "dev" }
	st, _, _, _ := u.updateStatus()
	note, _ := updateCheckNote(u)
	a.add("no release", st, note)
	return a.done()
}

// current is the test updateStates are set in.
var current *testing.T

func (u *Window) testT() *testing.T { return current }

// twoParts are the parts of the first two check boxes, as a restore passes
// them on to the next start.
func twoParts() []string { return partNames(backupParts[:2]) }

// backupTexts returns what the page Backup, a backup and a restore show in
// the language tag.
func backupTexts(t *testing.T, tag string) []asked {
	now := backupAt(t)
	d, dir, _ := restoreDriver(t, map[string]string{keymapFile: `{"version": 1}`})
	u, root := d.u, d.u.lister().Path
	d.speak(tag)
	a := &pageAsker{asker: asker{d: d}, hide: []string{dir, "CONFIG", root, "DIR", version.Version(), "VERSION"}}

	if err := d.runOn("Backup SAVE"); err != nil {
		t.Fatal(err)
	}
	d.waitFor("the dialog", u.dlg.IsOpen)
	a.open("saved", func() {})
	d.askedRestore("Backup RESTORE FROM=x.zip")
	a.open("question", func() {})

	p := &restorePlan{from: "x.zip", c: &backup.Content{Manifest: backup.Manifest{Version: "v1"}, Unknown: []string{"later.json"}},
		unread: []string{keymapFile}, badSession: true, kept: []string{app.FavoritesFile, "own.json"}, removed: []string{toolbarsFile},
		folders: []string{`C:\gone`}, parts: backupParts, lacks: backupParts[4:6]}
	a.add("question, no time", p.text())
	p.c.Manifest.Created = now
	a.add("question, time", p.text())
	a.add("notes", p.notes(backupParts))
	p.c.Unknown = strings.Split("a b c d e f g h i j k l", " ")
	a.add("notes, many", p.notes(nil))
	a.open("all parts", func() { (&cmdCtx{u: u, p: u.pane(0)}).askRestore(p) })
	(&cmdCtx{u: u, p: u.pane(0)}).askRestore(p)
	lines := []string{u.dlg.Option, u.dlg.Validate(&u.dlg, dwidget.DialogResult{})}
	for _, o := range u.dlg.Options {
		lines = append(lines, o.Label)
	}
	a.add("check boxes", lines...)
	u.dlg.Close()
	u.dlgDone = nil

	report := func(r restored) func() {
		return func() {
			data, _ := json.Marshal(r)
			u.reportRestored(string(data))
		}
	}
	a.open("restored", report(restored{From: "x.zip", Saved: "s.zip"}))
	a.open("restored, parts", report(restored{From: "x.zip", Saved: "s.zip", Parts: twoParts()}))
	a.open("not restored", report(restored{From: "x.zip", Saved: "s.zip", Error: "why"}))

	bad := func(what string, files map[string]string, only ...backupPart) {
		path := filepath.Join(root, "bad.zip")
		writeZip(t, path, files)
		_, err := planRestore(path, only)
		if err == nil {
			t.Fatalf("%s: no error", what)
		}
		a.add("bad: "+what, i18n.ErrText(err))
	}
	manifest := func(s string) map[string]string { return map[string]string{backup.ManifestFile: s} }
	bad("no format", manifest(`{}`))
	bad("newer", manifest(`{"format": 99}`))
	bad("not JSON", manifest(`x`))
	bad("nothing in it", map[string]string{})
	bad("a name", map[string]string{"../x": ""})
	bad("lacks", map[string]string{keymapFile: `{"version": 1}`}, backupParts[4])
	writeFile(t, filepath.Join(root, "no.zip"), "x")
	for _, s := range []string{"no.zip", "."} {
		_, err := planRestore(filepath.Join(root, s), nil)
		a.add("bad: "+s, i18n.ErrText(err))
	}
	for _, to := range []string{"x.zip", "x.txt"} {
		_, err := saveBackupTo(root, to, nil, now)
		a.add("TO="+to, i18n.ErrText(err))
	}
	for _, line := range []string{"Backup SAVE FROM=x", "Backup RESTORE TO=x", "Backup SAVE ONLY=x", "Backup RESTORE FROM=x.zip ONLY=x", "Backup RESTORE FROM=x.zip ONLY=,"} {
		a.add(line, i18n.ErrText(d.runOn(line)))
	}

	d.frame()
	u.focusList = true
	d.settle()
	d.settleFocus()
	d.backupPage()
	b := &u.setPanel.backups
	d.waitFor("the list", func() bool { return b.known && len(b.reads) == 0 })
	list := func(what string) {
		d.frame()
		top := int(d.formPoint(b.list.Tag()).Y) - u.th2()
		bottom := top + 400
		x := u.setPanel.split.BarPos() + 10
		s, _ := b.status()
		a.add(what, append([]string{s}, a.texts(image.Rect(x, top, farAway, bottom))...)...)
	}
	b.items = []backup.Entry{{Path: "a", Made: longAgo.UTC(), N: 2, Size: 1 << 20}, {Path: "b", Made: longAgo.UTC(), Mark: backup.BeforeRestore, N: 1, Size: 10}}
	for i := range b.items {
		b.items[i].Made = time.Date(2025, 12, 30, 14, 3, 5, 0, time.UTC)
	}
	list("page")
	b.items = b.items[:1]
	list("page, one")
	status := func(what string) {
		s, _ := b.status()
		a.add("status: "+what, s)
	}
	b.items = nil
	status("none")
	b.err = errors.New("why")
	status("error")
	b.known, b.err = false, nil
	status("reading")
	b.reads = map[string]*backupRead{b.setting: {slow: true}}
	status("slow")
	b.reads = nil
	return a.done()
}

// th2 is half a line of the form, what formPoint adds.
func (u *Window) th2() int { return int(u.th.RowHeight) / 2 }

// TestUpdatesEnglish: the English texts are those from before there were
// translations.
func TestUpdatesEnglish(t *testing.T) {
	checkGolden(t, "updates-en.txt", append(updateTexts(t, i18n.English), backupTexts(t, i18n.English)...))
}

func TestUpdatesGerman(t *testing.T) {
	checkGolden(t, "updates-de.txt", append(updateTexts(t, "de"), backupTexts(t, "de")...))
}

// TestUpdatesTranslated: every text of updates, backups and About is
// translated but names and mistakes in the syntax of a command.
func TestUpdatesTranslated(t *testing.T) {
	foreign := map[string]bool{"why": true, "GitHub": true, "DuxNav": true, "github.com/waringer/DuxNav": true, version.Copyright + " · " + version.License: true,
		"x.zip": true, "s.zip": true, "GO · TARGET": true, "2025-12-30 14:03:05 (2)": true, "2025-12-30 14:03:05": true, "1.0 MB": true, "10 B": true}
	seen := 0
	for _, q := range append(updateTexts(t, i18n.PseudoTag), backupTexts(t, i18n.PseudoTag)...) {
		if strings.HasPrefix(q.name, "Backup ") {
			continue // syntax
		}
		for _, s := range append([]string{q.dlg.Title, q.dlg.Text}, q.dlg.Buttons...) {
			for p := range strings.FieldsFuncSeq(untranslated(s), func(r rune) bool { return strings.ContainsRune("|\n", r) }) {
				p = strings.TrimSpace(p)
				if strings.IndexFunc(p, unicode.IsLetter) < 0 || foreign[p] || strings.HasPrefix(p, "DIR") || strings.HasPrefix(p, "CONFIG") {
					continue
				}
				t.Errorf("%s: %q is not translated (%q)", q.name, p, s)
			}
			seen += strings.Count(s, "[")
		}
	}
	if seen < 120 {
		t.Errorf("only %d translated texts seen", seen)
	}
}

// TestUpdatesSwitch: another language takes effect at once in the line, the
// status, an error that stands there and the list of the backups; About is
// still closed for a dialog that follows.
func TestUpdatesSwitch(t *testing.T) {
	d := releaseDriver(t)
	u := d.u
	u.upd.found.Tag, u.upd.err, u.upd.errAt = testNewer, update.ErrTooLarge, longAgo
	for _, c := range [][3]string{
		{"de", "Prüfung fehlgeschlagen (30.12., 14:03): die Antwort von GitHub ist zu groß", "DuxNav " + testNewer + " ist verfügbar (installiert ist " + testRelease + ")."},
		{i18n.English, "Check failed at Dec 30, 14:03: the answer of GitHub is too large", "DuxNav " + testNewer + " is available (this is " + testRelease + ")."},
	} {
		d.speak(c[0])
		d.frame()
		if s, _, _, _ := u.updateStatus(); s != c[1] || u.upd.news.text != c[2] {
			t.Errorf("%s: status %q, line %q", c[0], s, u.upd.news.text)
		}
	}
	u.upd.err = nil

	d.speak("de")
	u.showAbout()
	d.frame()
	d.speak(i18n.English)
	u.downloaded(testDownload(true, 0, 0), update.Stage{}, update.ErrDamaged)
	d.frame()
	if u.dlg.Title != "Update" || !strings.Contains(u.dlg.Text, "SHA256") {
		t.Errorf("the dialog behind About: %q, %q", u.dlg.Title, u.dlg.Text)
	}
	d.key(key.NameReturn, 0)
	d.frame()

	u.focusList = true
	d.settle()
	d.settleFocus()
	d.backupPage()
	for _, c := range [][3]string{{"de", "Erstellt Hinweis Größe", "Keine Backups in diesem Ordner."}, {i18n.English, "Made Note Size", "No backups in this folder."}} {
		d.speak(c[0])
		b := &u.setPanel.backups
		d.waitFor("the list", func() bool { d.frame(); return b.known && len(b.reads) == 0 })
		var heads []string
		for _, col := range b.list.Columns {
			heads = append(heads, col.Title)
		}
		if s, _ := b.status(); s != c[2] || strings.Join(heads, " ") != c[1] {
			t.Errorf("%s: status %q, titles %q", c[0], s, heads)
		}
	}
}

// TestRestoredLanguage: the report after the restart names the parts in the
// language of the new process, which the backup may have changed; a name of
// another version stays.
func TestRestoredLanguage(t *testing.T) {
	d, dir, _ := restoreDriver(t, map[string]string{keymapFile: `{"version": 1}`})
	d.speak("de")
	r := &Restore{from: "x.zip", saved: "s.zip", dir: dir, parts: append(twoParts(), "later")}
	outcome := r.Apply()
	for tag, want := range map[string]string{"de": "Nur diese Teile: Einstellungen, Tasten und Maus, later", i18n.English: "Only these parts: Settings, Keys and mouse, later"} {
		d.speak(tag)
		d.u.reportRestored(outcome)
		d.frame()
		if !strings.Contains(d.u.dlg.Text, want) {
			t.Errorf("%s: %q, want %q", tag, d.u.dlg.Text, want)
		}
		d.key(key.NameReturn, 0)
		d.frame()
	}

	// The reason of a failure is in the language of the settings, which are
	// back; the log is English.
	d.speak("de")
	if err := os.Mkdir(filepath.Join(dir, "favorites.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	log := captureLog(t)
	outcome = (&Restore{from: "x.zip", saved: "s.zip", dir: dir, files: map[string][]byte{"favorites.json": []byte("x")}}).Apply()
	d.u.reportRestored(outcome)
	d.frame()
	if s := d.u.dlg.Text; !strings.Contains(s, "favorites.json kann nicht") {
		t.Errorf("not restored: %q", s)
	}
	if s := log.take(); !strings.Contains(s, "favorites.json cannot be") {
		t.Errorf("the log: %q", s)
	}
}

// TestLacksEnglishInLog: the parts a backup lacks are English in the log.
func TestLacksEnglishInLog(t *testing.T) {
	useLanguage(t, "de")
	path := filepath.Join(t.TempDir(), "x.zip")
	writeZip(t, path, map[string]string{keymapFile: `{"version": 1}`})
	_, err := planRestore(path, backupParts[:1])
	if err == nil || !strings.HasSuffix(err.Error(), "ONLY names: Settings") || !strings.HasSuffix(i18n.ErrText(err), "ONLY nennt: Einstellungen") {
		t.Errorf("%v; %s", err, i18n.ErrText(err))
	}
}

// TestBackupListFound: the search of the settings finds the list by its
// German and its English text.
func TestBackupListFound(t *testing.T) {
	useLanguage(t, "de")
	for _, q := range []string{"backup wiederherstellen", "restore a backup", "startet neu", "asks first"} {
		if !matchesMsg(q, backupListLabel, backupListHelp, backupListButton) {
			t.Errorf("%q does not find it", q)
		}
	}
}

// TestUpdatesFit: the line below the toolbars, the check boxes and buttons
// of the question and the columns of the list have room for their texts.
func TestUpdatesFit(t *testing.T) {
	for _, tag := range []string{i18n.English, "de"} {
		d := releaseDriver(t)
		u := d.u
		d.speak(tag)
		for _, wider := range []int{200, -200} {
			d.wider = wider
			for _, s := range updateStates {
				t.Run(s.name, func(t *testing.T) {
					current = t
					u.upd = updateCheck{}
					u.settings.Update.Check = new(bool)
					s.set(u)
					d.frame()
					d.frame()
					th, gtx := u.th, d.gtx()
					msg, rects := u.upd.news.text, []image.Rectangle{u.upd.news.actRect, u.upd.news.pageRect}
					if !u.upd.ask.closeRect.Empty() {
						msg, rects = u.upd.ask.text, []image.Rectangle{u.upd.ask.yesRect, u.upd.ask.noRect}
					} else if u.upd.news.closeRect.Empty() {
						return
					}
					end := 1000 + wider - gtx.Dp(th.BarHeight)
					for _, r := range rects {
						if !r.Empty() {
							end = min(end, r.Min.X)
						}
					}
					have := end - gtx.Dp(th.BarHeight) - gtx.Dp(th.Pad)
					if n := th.TextWidth(gtx, msg); n > have {
						if wider > 0 {
							t.Errorf("%s, %d: %q takes %d of %d", tag, wider, msg, n, have)
						} else {
							t.Logf("%s, %d: %q takes %d of %d", tag, wider, msg, n, have)
						}
					}
				})
			}
		}
		current = nil
	}
	d, _, _ := restoreDriver(t, map[string]string{keymapFile: `{"version": 1}`})
	d.speak("de")
	// whole reports texts that are not drawn or cut off.
	whole := func(d *uiDriver, texts ...string) {
		t.Helper()
		d.frame()
		d.frame()
		drawn := d.drawn()
		for _, s := range texts {
			if !slices.ContainsFunc(drawn, func(x drawnText) bool {
				return x.text == s && x.at.Dx() >= d.u.th.TextWidth(d.gtx(), s)-2*d.gtx().Dp(d.u.th.Pad)
			}) {
				t.Errorf("%q is not drawn or cut off", s)
			}
		}
	}
	p := &restorePlan{from: "x.zip", c: &backup.Content{}, parts: backupParts}
	(&cmdCtx{u: d.u, p: d.u.pane(0)}).askRestore(p)
	words := append(slices.Clone(d.u.dlg.Buttons), d.u.dlg.Option)
	whole(d, append(words, partLabels(backupParts)...)...)
	d.key(key.NameEscape, 0)
	d.frame()
	r := releaseDriver(t)
	r.speak("de")
	r.u.upd.checked, r.u.upd.found.Tag = longAgo, testNewer
	r.u.showAbout()
	whole(r, i18n.T(whatsNew), i18n.T("Check now"), i18n.T(updateTitle), i18n.T(version.Tagline), i18n.T("Copy"))

	d.u.focusList = true
	d.settle()
	d.settleFocus()
	d.backupPage()
	d.frame()
	th, gtx := d.u.th, d.gtx()
	b := &d.u.setPanel.backups
	for i, s := range []string{"2026-12-30 14:03:05 (2)", i18n.T("Before a restore"), "1.023,9 MB"} {
		for _, s := range []string{s, b.list.Columns[i].Title} {
			if n, w := th.TextWidth(gtx, s)+2*gtx.Dp(th.Pad), gtx.Dp(b.list.Columns[i].Width); n > w {
				t.Errorf("column %d: %q takes %d of %d", i, s, n, w)
			}
		}
	}
}

// TestReleasePageFails: that a page cannot be opened is said in German, by
// every way to it.
func TestReleasePageFails(t *testing.T) {
	d := releaseDriver(t)
	u := d.u
	d.speak("de")
	app.SetFileOpener(func(string) error { return &os.PathError{Op: "open", Path: "x", Err: os.ErrNotExist} })
	t.Cleanup(func() { app.SetFileOpener(func(string) error { return nil }) })
	for name, open := range map[string]func(){
		"Neuerungen":  u.openReleasePage,
		"Neuerungen ": func() { u.upd.inst.updatedFrom = "x"; d.frame(); d.click(rectCenter(u.upd.news.pageRect)) },
		"GitHub":      u.openRepo,
	} {
		open()
		d.waitFor("the dialog", func() bool { d.frame(); return u.dlg.IsOpen() })
		if want := i18n.ErrText(&os.PathError{Op: "open", Path: "x", Err: os.ErrNotExist}); u.dlg.Title != strings.TrimSpace(name) || u.dlg.Text != want || strings.Contains(want, "open x") {
			t.Errorf("%s: %q, %q", name, u.dlg.Title, u.dlg.Text)
		}
		u.dlg.Close()
		u.dlgDone = nil
	}
}

// TestBackupRest: the tooltip of the button of About, and why nothing was
// restored if the backup before it cannot be written.
func TestBackupRest(t *testing.T) {
	d, _, _ := restoreDriver(t, map[string]string{keymapFile: `{"version": 1}`})
	u, root := d.u, d.u.lister().Path
	d.speak("de")
	u.setSetting(settingDefs[defIndex(t, "backup.dir")], filepath.Join(root, "x.zip", "sub")) // below a file
	d.askedRestore("Backup RESTORE FROM=x.zip")
	d.goRestore()
	d.tabDialogIs("Befehl fehlgeschlagen")
	if s := d.tq().Text; !strings.Contains(s, "es wurde nichts wiederhergestellt, weil sich die jetzigen Einstellungen nicht sichern lassen: ") {
		t.Errorf("dialog %q", s)
	}

	d = newFileDriver(t, "a.txt")
	u = d.u
	d.speak("de")
	d.openSettings()
	pad, h := float32(u.th.Pad), float32(u.th.BarHeight)
	d.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(1000-pad-h-h/2, float32(u.setPanel.origin.Y)+pad+h/2)})
	d.frame()
	d.frame()
	d.skew += 600 * time.Millisecond
	d.frame()
	if s := u.setPanel.aboutTip.Drawn(); s != "Über DuxNav" {
		t.Errorf("tooltip %q", s)
	}
}

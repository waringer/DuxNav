package ui

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// TestStatusTranslated: every part of the status bar in English, German and
// the pseudo language.
func TestStatusTranslated(t *testing.T) {
	d, _ := newDirDriver(t)
	l := d.u.lister()
	path := l.Path
	reset := func() {
		l.Path, l.Unreachable, l.Denied, l.Missing = path, nil, false, false
		l.WatchFailed, l.Loading, l.Stopped, l.Sorting = false, false, false, false
		l.Dirs, l.Files, l.SelDirs, l.SelFiles, l.SelBytes, l.Bytes = 7, 12, 1, 2, 1536, 12_900_000
		l.Free, l.Total = 0, 0
	}
	search := app.FormatSearchPath(app.SearchQuery{From: path, Contains: "x"})
	key := func(line string) string { return shortcutIn(d.u.keys.list, line) }
	for _, c := range []struct {
		name            string
		set             func()
		english, german string
	}{
		{"unreachable", func() { l.Missing, l.Unreachable = true, errors.New("x") }, "not connected", "nicht verbunden"},
		{"denied", func() { l.Missing, l.Denied = true, true }, "access denied", "Zugriff verweigert"},
		{"missing", func() { l.Missing = true }, "not found", "nicht gefunden"},
		{"plain", func() {}, "", ""},
		{"loading", func() { l.Loading = true }, "loading… 19", "wird geladen… 19"},
		{"sorting", func() { l.Sorting = true }, "sorting…", "wird sortiert…"},
		{"found", func() { l.Path = search }, "19 found", "19 gefunden"},
		{"stopped", func() { l.Path, l.Stopped = search, true }, "stopped, 19 found", "angehalten, 19 gefunden"},
		{"not watched", func() { l.WatchFailed = true }, "not watched (F5 to refresh)", "nicht überwacht (F5 zum Aktualisieren)"},
	} {
		reset()
		c.set()
		counts, german := "1/7 folders  ·  2/12 files  ·  ≥ 1.5 KB / 12.3 MB", "1/7 Ordner  ·  2/12 Dateien  ·  ≥ 1,5 KB / 12,3 MB"
		if l.Path == search { // folders found have no size
			counts, german = strings.Replace(counts, "≥ ", "", 1), strings.Replace(german, "≥ ", "", 1)
		}
		// The list has no rows for the numbers above.
		if !l.Loading && !l.Sorting {
			counts, german = counts+"  ·  19 filtered out", german+"  ·  19 ausgefiltert"
		}
		switch {
		case l.Missing:
			counts, german = "", ""
		case c.english != "":
			counts, german = counts+"  ·  ", german+"  ·  "
		}
		if got := d.u.status(l).Left; got != counts+c.english {
			t.Errorf("%s: %q", c.name, got)
		}
		useLanguage(t, "de")
		if got := d.u.status(l).Left; got != german+c.german {
			t.Errorf("%s: %q", c.name, got)
		}
		useLanguage(t, i18n.PseudoTag)
		for _, s := range strings.Split(d.u.status(l).Left, "  ·  ") {
			if !isPseudo(s) && strings.TrimPrefix(s, "≥ ") != "1.5 KB / 12.3 MB" {
				t.Errorf("%s: %q is not translated", c.name, s)
			}
		}
		i18n.Use(nil)
	}

	reset()
	l.WatchFailed, l.Free, l.Total = true, 12_900_000, 25_800_000
	useLanguage(t, "de")
	d.u.keys.list, _ = applyKeymap(defaultListBindings, map[string]*string{"F5": nil}, "list", commands.Validate)
	if s := d.u.status(l); !strings.HasSuffix(s.Left, "  ·  nicht überwacht") || s.Right != "12,3 MB frei von 24,6 MB" {
		t.Errorf("without a key: %q, %q", s.Left, s.Right)
	}
	again := "Go REFRESH"
	d.u.keys.list, _ = applyKeymap(defaultListBindings, map[string]*string{"F5": nil, "Ctrl+Shift+R": &again}, "list", commands.Validate)
	if s := d.u.status(l).Left; key(again) != "Strg+Umschalt+R" || !strings.HasSuffix(s, "nicht überwacht (Strg+Umschalt+R zum Aktualisieren)") {
		t.Errorf("own key %q: %q", key(again), s)
	}
}

// TestStatusCounts: one drive is singular; filtered entries are counted.
func TestStatusCounts(t *testing.T) {
	d, _ := runDriver(t, "a.txt", "b.txt")
	l := d.u.lister()
	path, all := l.Path, l.Len()
	l.SetFilter("a.txt")
	d.settle()
	useLanguage(t, "de")
	if s := d.u.status(l).Left; l.Len() != 1 || !strings.HasSuffix(s, "  ·  "+i18n.Tf("%d filtered out", all-1)) || !strings.HasSuffix(s, " ausgefiltert") {
		t.Errorf("filtered: %q", s)
	}
	// Any rows do for the number.
	l.Path = app.ThisPC
	defer func() { l.Path = path }()
	if s := d.u.status(l).Left; s != "1 Laufwerk" {
		t.Errorf("one drive: %q", s)
	}
	i18n.Use(nil)
	if s := d.u.status(l).Left; s != "1 drive" {
		t.Errorf("one drive: %q", s)
	}
	l.Path = path
	l.SetFilter("")
	d.settle()
	l.Path = app.ThisPC
	if s := d.u.status(l).Left; !strings.HasSuffix(s, " drives") {
		t.Errorf("drives: %q", s)
	}
	useLanguage(t, "de")
	if s := d.u.status(l).Left; !strings.HasSuffix(s, " Laufwerke") {
		t.Errorf("drives: %q", s)
	}
}

// TestStatusSearching: a running search says so.
func TestStatusSearching(t *testing.T) {
	d, slow, g := loadDriver(t)
	g.hold()
	useLanguage(t, "de")
	l := d.u.lister()
	l.Navigate(app.FormatSearchPath(app.SearchQuery{From: slow, Contains: "x"}))
	d.frame()
	if s := d.u.status(l).Left; !strings.Contains(s, "  ·  Suche läuft… ") || !strings.HasSuffix(s, " gefunden") {
		t.Errorf("status %q", s)
	}
}

// TestStatusAsAdmin: the status bar names the rights.
func TestStatusAsAdmin(t *testing.T) {
	d, _ := adminDriver(t, func(context.Context, string) (vfs.Provider, func(), error) {
		return local.FS{}, func() {}, nil
	})
	if err := d.runOn("Go ADMIN"); err != nil {
		t.Fatal(err)
	}
	d.settle()
	useLanguage(t, "de")
	if s := d.u.status(d.u.lister()).Left; !strings.HasSuffix(s, "  ·  als Admin") {
		t.Errorf("status %q", s)
	}
}

// TestMissingTranslated: every title, reason and button of the notice.
func TestMissingTranslated(t *testing.T) {
	useLanguage(t, i18n.PseudoTag)
	open := func(context.Context, string) (vfs.Provider, func(), error) { return nil, nil, nil }
	off := &platform.ReconnectError{Drive: "M:", Err: fs.ErrNotExist}
	for name, l := range map[string]*app.Lister{
		"missing":      {Missing: true},
		"broken link":  {Missing: true, BrokenLink: "x"},
		"drive":        {Missing: true, Unreachable: off, Path: `M:\x`},
		"server":       {Missing: true, Unreachable: off, Path: `\\srv\x`},
		"denied":       {Missing: true, Denied: true, OpenAdmin: open},
		"through link": {Missing: true, Denied: true, OpenAdmin: open, DeniedLink: "x"},
		"admin denied": {Missing: true, Denied: true, OpenAdmin: open, DeniedAdmin: true},
		"admin error":  {Missing: true, Denied: true, OpenAdmin: open, AdminError: app.ErrAdminBlocked},
	} {
		if s := missingTitle(l); !isPseudo(s) {
			t.Errorf("%s: title %q", name, s)
		}
		if s := missingReason(l); s != "" && !isPseudo(s) || (s == "") != (name == "missing" || name == "denied") {
			t.Errorf("%s: reason %q", name, s)
		}
		labels := missingLabels(l)
		for _, s := range labels {
			if !isPseudo(s) {
				t.Errorf("%s: button %q", name, s)
			}
		}
		if want := map[bool]int{false: 3, true: 5}[l.Denied]; len(labels) != want {
			t.Errorf("%s: %d buttons", name, len(labels))
		}
	}
}

// TestSwitchLanguageNotice: the notice shown changes its language at once,
// its reason too, and does not list the folder again.
func TestSwitchLanguageNotice(t *testing.T) {
	d := newDriver(t)
	root := t.TempDir()
	d.u.Open(root)
	d.settle()
	l := d.u.lister()
	l.Restore(filepath.Join(root, "gone"))
	d.settle()
	l.Unreachable = &platform.ReconnectError{Drive: "M:", Err: fs.ErrNotExist}
	check := func(title, reason, first string) {
		t.Helper()
		if a, b, c := missingTitle(l), missingReason(l), missingLabels(l)[0]; a != title || b != reason || c != first || l.Loading {
			t.Errorf("title %q, reason %q, button %q, loading %v", a, b, c, l.Loading)
		}
	}
	const english = "Could not reconnect M:: file does not exist"
	check("Drive not connected", english, "Retry")
	d.speak("de")
	check("Laufwerk nicht verbunden", "M: ließ sich nicht wieder verbinden: die Datei gibt es nicht", "Wiederholen")
	d.speak("en")
	check("Drive not connected", english, "Retry")
}

// TestLoadingTranslated: the texts over the list while something is opened.
func TestLoadingTranslated(t *testing.T) {
	d, slow, g := loadDriver(t)
	useLanguage(t, "de")
	l, s := d.u.lister(), &d.tv().loading
	g.hold()
	l.Navigate(slow)
	d.lateFrame()
	if s.text != slow+" wird geöffnet…" || s.box.Empty() {
		t.Errorf("opening: %q in %v", s.text, s.box)
	}
	g.release()
	d.settle()
	end, _ := l.BeginOpen(`X:\a.txt`, true)
	d.frameAt(openTextAfter + time.Second)
	if s.text != "Windows hat a.txt noch nicht geöffnet…" {
		t.Errorf("unopened: %q", s.text)
	}
	end()
	d.frame()
	if s.text != "" {
		t.Errorf("still %q", s.text)
	}
	d.tv().waiting = append(d.tv().waiting, &waitingCmd{line: "Go X:", start: time.Now()})
	d.frameAt(waitTextAfter + time.Second)
	d.tv().waiting = nil
	if s.text != "Go X: wird ausgeführt…" {
		t.Errorf("waiting: %q", s.text)
	}
}

// TestCopyingGerman: the same while DuxNav copies the file first.
func TestCopyingGerman(t *testing.T) {
	d, _ := copyingDriver(t)
	useLanguage(t, "de")
	d.frameAt(openBarAfter + time.Second)
	if s := d.tv().loading.text; s != "a.txt wird kopiert: 1 B von 15 B…" && s != "a.txt wird kopiert: 0 B von 15 B…" {
		t.Errorf("copying: %q", s)
	}
}

// TestOpenDialogsGerman: dialogs about what could not be opened, and the
// hint below the pattern.
func TestOpenDialogsGerman(t *testing.T) {
	d, _ := runDriver(t, "a.txt")
	var n atomic.Int32
	app.SetFileOpener(func(string) error { n.Add(1); return fs.ErrPermission })
	t.Cleanup(func() { app.SetFileOpener(func(string) error { return nil }) })
	useLanguage(t, "de")
	l := d.u.lister()
	l.Activate(l.IndexOf("a.txt"))
	d.waitFor("the dialog", func() bool { d.frame(); return n.Load() == 1 && d.tq().IsOpen() })
	if q := d.tq(); q.Title != "Fehler" || q.Text != "a.txt lässt sich nicht öffnen: "+i18n.ErrText(fs.ErrPermission) {
		t.Errorf("dialog %q: %q", q.Title, q.Text)
	}
}

// TestSkippedReasonsGerman: the folders a search skipped, with the reasons.
func TestSkippedReasonsGerman(t *testing.T) {
	root := searchRoot(t)
	sub := filepath.Join(root, "sub")
	old := localFS
	localFS = func() vfs.Provider { return denyListFS{deny: sub} }
	t.Cleanup(func() { localFS = old })
	d := searchDriver(t, root)
	if err := d.runOn("Search HERE"); err != nil {
		t.Fatal(err)
	}
	d.settle()
	useLanguage(t, "de") // after the search: the dialog translates
	d.u.showSkipped(d.u.lister())
	d.frame()
	if s := d.tq().Text; !strings.HasSuffix(s, "\nZugriff verweigert: "+sub) {
		t.Errorf("dialog %q", s)
	}
}

// TestCommandErrorEnglish: commands and the errors about them stay English
// for now, with the text they had.
func TestCommandErrorEnglish(t *testing.T) {
	old := statPath
	statPath = func(string) (fs.FileInfo, error) {
		return nil, &platform.ReconnectError{Drive: "M:", Err: errors.New("odd")}
	}
	t.Cleanup(func() { statPath = old })
	const why = `Drive not connected: M:\x (Could not reconnect M:: odd)`
	if _, _, err := resolveTo(`C:\`, `M:\x`, true); err == nil || err.Error() != "TO: "+why {
		t.Errorf("error %v", err)
	}
}

// TestBarsGerman: the bars below the list and the hint about a pattern.
func TestBarsGerman(t *testing.T) {
	d := newFileDriver(t, "a.go", "b.go")
	d.settleFocus()
	useLanguage(t, "de")
	l, tv := d.u.lister(), d.tv()
	for sel, want := range map[bool]string{true: "Auswählen:", false: "Abwählen:"} {
		tv.patternSelect = sel
		if s := tv.patternLabel(); s != want {
			t.Errorf("pattern label %q, want %q", s, want)
		}
	}
	now := time.Now()
	if jump, count := filterBarTexts(l, tv, now); jump != "" || count != i18n.Tf("%d of %d", l.Matching(), l.Dirs+l.Files) || !strings.Contains(count, " von ") {
		t.Errorf("filter %q, %q", jump, count)
	}
	tv.jump, tv.jumpAt = "b", now
	if jump, _ := filterBarTexts(l, tv, now); jump != "Springen: b" {
		t.Errorf("jump %q", jump)
	}
	tv.jump = ""
	d.key("+", key.ModShortcut)
	d.frame()
	d.typeText("re:(")
	d.key(key.NameReturn, 0)
	d.frame()
	if !strings.HasPrefix(tv.pattern.Hint, "ungültiger regulärer Ausdruck: ") {
		t.Errorf("hint %q", tv.pattern.Hint)
	}
}

// TestPathErrorGerman: the dialog about a typed path that is none.
func TestPathErrorGerman(t *testing.T) {
	d := newFileDriver(t, "a.go")
	l := d.u.lister()
	l.Navigate(app.ThisPC)
	d.waitFor("This PC", func() bool { d.frame(); return l.Path == app.ThisPC && !l.Loading })
	useLanguage(t, "de")
	d.settleFocus()
	d.key("L", key.ModShortcut)
	d.frame()
	d.typeText("nowhere")
	d.key(key.NameReturn, 0)
	d.frame()
	if q := d.tq(); !q.IsOpen() || q.Title != "Öffnen nicht möglich" || q.Text != i18n.Tf("%s is not a full path", quoteName("nowhere")) {
		t.Fatalf("dialog: %v %q %q", q.IsOpen(), q.Title, q.Text)
	}
}

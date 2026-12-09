package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
)

// ctxMenuPath returns the path of contextmenu.json in the configuration
// folder of the test.
func ctxMenuPath(t *testing.T) string {
	t.Helper()
	dir, err := config.Dir()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, contextMenuFile)
}

// reloadCtxMenuFile writes contextmenu.json ("" deletes it) from outside
// of the window and gives it the result as the watcher would.
func reloadCtxMenuFile(t *testing.T, u *Window, data string) {
	t.Helper()
	p := ctxMenuPath(t)
	if data == "" {
		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
	} else if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	u.reloadContextMenu(readContextMenu())
}

// ownTexts returns the labels of the own entries of the context menu.
func ownTexts(u *Window) string {
	var ls []string
	for _, e := range u.ctxMenu {
		ls = append(ls, e.label())
	}
	return strings.Join(ls, ",")
}

// ctxMenuBad has a good and a skipped entry.
const ctxMenuBad = `{"version": 1, "entries": [
	{"text": "Good", "command": "Go UP"},
	{"text": "Bad", "match": ["re:("], "command": "Go UP"}
]}`

// TestReloadContextMenu: a contextmenu.json changed outside takes effect in
// the next menu; skipped entries show a dialog once, which goes once the
// file is without errors.
func TestReloadContextMenu(t *testing.T) {
	d := ctxMenuDriver(t, ctxMenuEntries, "a.jpg")
	u := d.u
	reloadCtxMenuFile(t, u, strings.Replace(ctxMenuEntries, `"Convert"`, `"Convert2"`, 1))
	got := d.ctxMenuOn("a.jpg")
	d.closeCtxMenu()
	if !slices.Contains(got, "Convert2") || slices.Contains(got, "Convert") {
		t.Fatalf("menu after the change %q", got)
	}

	reloadCtxMenuFile(t, u, ctxMenuBad)
	if ownTexts(u) != "Good" {
		t.Fatalf("entries %q", ownTexts(u))
	}
	if !u.dlg.IsOpen() || u.dlg.Title != "Context menu" || !strings.Contains(u.dlg.Text, "skipped") || !strings.Contains(u.dlg.Text, "entry 2 (Bad)") {
		t.Fatalf("dialog %v %q %q", u.dlg.IsOpen(), u.dlg.Title, u.dlg.Text)
	}
	reloadCtxMenuFile(t, u, strings.Replace(ctxMenuBad, `"Good"`, `"Good2"`, 1))
	if len(u.dlgQueue) != 0 || ownTexts(u) != "Good2" {
		t.Fatalf("again: %d queued, %q", len(u.dlgQueue), ownTexts(u))
	}
	reloadCtxMenuFile(t, u, ctxMenuEntries)
	if u.dlg.IsOpen() || ownTexts(u) != "Convert,AnyFile,separator,FolderOnly,Both" {
		t.Fatalf("without errors: dialog %v %q, entries %q", u.dlg.IsOpen(), u.dlg.Text, ownTexts(u))
	}
}

// TestReloadContextMenuBroken: a file that cannot be read keeps the
// entries, with a dialog once; readable again, the dialog goes. An error
// reported at the start is not reported again.
func TestReloadContextMenuBroken(t *testing.T) {
	d := ctxMenuDriver(t, ctxMenuEntries, "a.jpg")
	u := d.u
	reloadCtxMenuFile(t, u, `{`)
	if u.ctxMenuState.readErr == nil || ownTexts(u) != "Convert,AnyFile,separator,FolderOnly,Both" {
		t.Fatalf("readErr %v, entries %q", u.ctxMenuState.readErr, ownTexts(u))
	}
	if !u.dlg.IsOpen() || u.dlg.Title != "Context menu" || !strings.Contains(u.dlg.Text, "cannot be read") {
		t.Fatalf("dialog %v %q", u.dlg.IsOpen(), u.dlg.Text)
	}
	if got := ownLabels(d.ctxMenuOn("a.jpg")); !slices.Equal(got, []string{"Convert", "AnyFile"}) {
		t.Fatalf("menu %q", got)
	}
	d.closeCtxMenu()
	reloadCtxMenuFile(t, u, `{"version": 99, "entries": []}`)
	if len(u.dlgQueue) != 0 || !strings.Contains(u.ctxMenuState.readErr.Error(), "newer") {
		t.Fatalf("second error: %d queued, %v", len(u.dlgQueue), u.ctxMenuState.readErr)
	}
	reloadCtxMenuFile(t, u, ctxMenuBad)
	if u.ctxMenuState.readErr != nil || ownTexts(u) != "Good" || u.dlg.Title != "Context menu" || !strings.Contains(u.dlg.Text, "skipped") {
		t.Fatalf("readable: %v %q, dialog %q", u.ctxMenuState.readErr, ownTexts(u), u.dlg.Text)
	}

	d = ctxMenuDriver(t, `{`, "a.jpg")
	u = d.u
	if u.dlg.Title != "Configuration" || u.ctxMenuState.readErr == nil {
		t.Fatalf("start: dialog %q, %v", u.dlg.Title, u.ctxMenuState.readErr)
	}
	reloadCtxMenuFile(t, u, `{"version": 99, "entries": []}`)
	if len(u.dlgQueue) != 0 {
		t.Fatalf("reported again: %d queued", len(u.dlgQueue))
	}
}

// TestReloadContextMenuGone: a deleted contextmenu.json leaves no own
// entries, takes its dialog away and is not written again.
func TestReloadContextMenuGone(t *testing.T) {
	d := ctxMenuDriver(t, ctxMenuEntries, "a.jpg")
	u := d.u
	reloadCtxMenuFile(t, u, ctxMenuBad)
	if !u.dlg.IsOpen() {
		t.Fatal("no dialog")
	}
	reloadCtxMenuFile(t, u, "")
	if u.ctxMenu != nil || u.ctxMenuState.exists || u.dlg.IsOpen() {
		t.Fatalf("entries %q, exists %v, dialog %v", ownTexts(u), u.ctxMenuState.exists, u.dlg.IsOpen())
	}
	if got := ownLabels(d.ctxMenuOn("a.jpg")); len(got) != 0 {
		t.Fatalf("menu %q", got)
	}
	d.closeCtxMenu()
	d.settle()
	if _, err := os.Stat(ctxMenuPath(t)); err == nil {
		t.Fatal("contextmenu.json written")
	}
}

// TestWatchConfigContextMenu: the watcher brings changes of
// contextmenu.json to the window.
func TestWatchConfigContextMenu(t *testing.T) {
	d := ctxMenuDriver(t, ctxMenuEntries, "a.jpg")
	u := d.u
	t.Cleanup(u.watchConfig())
	time.Sleep(100 * time.Millisecond) // the watcher is up
	if err := os.WriteFile(ctxMenuPath(t), []byte(strings.Replace(ctxMenuEntries, `"AnyFile"`, `"Far"`, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(ownTexts(u), "Far") {
		if time.Now().After(deadline) {
			t.Fatalf("timed out: %q", ownTexts(u))
		}
		select {
		case <-d.dirty:
		case <-time.After(50 * time.Millisecond):
		}
		d.frame()
	}
}

// ctxMenuOf returns contextmenu.json with "$schema" and entries es.
func ctxMenuOf(t *testing.T, es ...any) string {
	t.Helper()
	if es == nil {
		es = []any{}
	}
	data, err := json.Marshal(map[string]any{"$schema": config.SchemaRef(contextMenuFile), "version": 1, "entries": es})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// ctxMenuProblems returns what DuxNav reports when it reads data as
// contextmenu.json.
func ctxMenuProblems(t *testing.T, data string) []string {
	t.Helper()
	useContextMenuFile(t, data)
	_, _, ps := loadContextMenu()
	return ps
}

// ctxMenuExample is the example of docs/contextmenu.md.
const ctxMenuExample = `{
  "$schema": "./schemas/contextmenu.schema.json",
  "version": 1,
  "entries": [
    { "text": "Convert to PNG", "icon": "tabler:photo", "match": ["*.jpg", "*.webp"],
      "command": "Run EACH PATH=magick.exe {file} {dir}\\{name}.png" },
    { "text": "Open in VS Code", "folders": true, "match": ["*.go", "*.md"],
      "command": "Run PATH=code.exe {selpaths}" },
    { "separator": true },
    { "text": "Git", "folders": true, "match": [], "menu": [
      { "text": "Log", "command": "Run PATH=cmd.exe DIR={file}" } ] }
  ]
}`

// TestContextMenuSchemaValid: the schema of contextmenu.json compiles; the
// example of docs/contextmenu.md, every field and nested menus are valid, and
// DuxNav reads them without errors.
func TestContextMenuSchemaValid(t *testing.T) {
	sch := compileSchema(t, contextMenuSchema())
	for _, f := range []string{
		ctxMenuExample,
		ctxMenuEntries,
		ctxMenuOf(t),
		ctxMenuOf(t,
			obj{"text": "A", "icon": "shell:C:\\Windows", "tip": "Tip", "match": []any{`re:\.txt$`}, "folders": false, "command": []any{"Go UP", "Go BACK"}},
			obj{"separator": true},
			obj{"text": "B", "icon": "%SystemRoot%\\system32\\shell32.dll,3", "folders": true, "menu": []any{
				obj{"text": "C", "icon": "tabler:copy", "tip": "x", "command": "Copy"},
				obj{"separator": true},
				obj{"text": "D", "menu": []any{obj{"text": "E", "command": "Go UP"}}},
			}}),
	} {
		if err := validate(t, sch, f); err != nil {
			t.Errorf("%s: %v", f, err)
		}
		if ps := ctxMenuProblems(t, f); len(ps) > 0 {
			t.Errorf("%s: DuxNav reports %q", f, ps)
		}
	}
}

// TestContextMenuSchemaRejects: what DuxNav skips, the schema rejects.
func TestContextMenuSchemaRejects(t *testing.T) {
	sch := compileSchema(t, contextMenuSchema())
	cmd := func(extra obj) obj {
		e := obj{"text": "T", "command": "Copy"}
		for k, v := range extra {
			e[k] = v
		}
		return e
	}
	for _, f := range []string{
		`{"version": 1, "entries": [], "extra": 1}`,
		`{"$schema": "./schemas/contextmenu.schema.json", "version": 1}`,
		ctxMenuOf(t, cmd(obj{"colour": "red"})),
		ctxMenuOf(t, cmd(obj{"match": "*.txt"})),
		ctxMenuOf(t, cmd(obj{"match": []any{""}})),
		ctxMenuOf(t, cmd(obj{"folders": "yes"})),
		ctxMenuOf(t, obj{"command": "Copy"}),
		ctxMenuOf(t, cmd(obj{"menu": []any{cmd(nil)}})),
		ctxMenuOf(t, cmd(obj{"command": "Copyy"})),
		ctxMenuOf(t, cmd(obj{"icon": "tabler:nope"})),
		ctxMenuOf(t, obj{"text": "M", "menu": []any{cmd(obj{"match": []any{"*.txt"}})}}),
		ctxMenuOf(t, obj{"text": "M", "menu": []any{cmd(obj{"folders": true})}}),
		ctxMenuOf(t, obj{"separator": true, "folders": true}),
		ctxMenuOf(t, obj{"text": "M", "tip": "x", "menu": []any{cmd(nil)}}),
	} {
		if err := validate(t, sch, f); err == nil {
			t.Errorf("%s is valid", f)
		}
		if ps := ctxMenuProblems(t, f); len(ps) == 0 {
			t.Errorf("%s: DuxNav reports nothing", f)
		}
	}
}

// TestContextMenuSchemaCovers: every built-in icon and every command is a
// suggestion of the schema.
func TestContextMenuSchemaCovers(t *testing.T) {
	root := contextMenuSchema()
	icon := root.Definitions["icon"]
	if icon == nil || len(icon.AnyOf) == 0 {
		t.Fatal("no icon")
	}
	for _, n := range uiicons.NamedIcons() {
		if !slices.Contains(icon.AnyOf[0].Enum, any(app.IconTabler+n)) {
			t.Errorf("icon %s missing", n)
		}
	}
	c := root.Definitions["command"]
	for _, n := range commands.Names() {
		if !slices.Contains(c.Examples, any(n)) || !slices.Contains(c.Items.Examples, any(n)) {
			t.Errorf("command %s missing", n)
		}
	}
	if _, ok := configSchemas[contextMenuFile]; !ok {
		t.Error("schema not written")
	}
}

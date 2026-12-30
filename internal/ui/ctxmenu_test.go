package ui

import (
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/config"
)

// useContextMenuFile points the configuration at a new folder holding
// contextmenu.json with data ("" for none).
func useContextMenuFile(t *testing.T, data string) {
	t.Helper()
	useToolbarsFile(t, "")
	if data == "" {
		return
	}
	dir, err := config.Dir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, contextMenuFile), []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

// ctxMenuDriver starts a window with contextmenu.json holding data on a
// folder with files names and the folder "d".
func ctxMenuDriver(t *testing.T, data string, names ...string) *uiDriver {
	t.Helper()
	useContextMenuFile(t, data)
	root := t.TempDir()
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(root, n), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(root, "d"), 0o755); err != nil {
		t.Fatal(err)
	}
	d := newDriver(t)
	d.u.Start(nil, root)
	d.u.setTreeShown(false)
	d.settle()
	return d
}

// ctxMenuOn opens the context menu of the entries called names (the first
// is clicked; more are selected with it) and returns its labels.
func (d *uiDriver) ctxMenuOn(names ...string) []string {
	d.t.Helper()
	l := d.u.lister()
	l.ClearSelection()
	if len(names) > 1 {
		sel := map[string]bool{}
		for _, n := range names {
			sel[n] = true
		}
		l.SelectNames(sel)
	}
	i := l.IndexOf(names[0])
	if i < 0 {
		d.t.Fatalf("no entry %q", names[0])
	}
	d.u.entryMenu(d.u.pane(0), i, image.Pt(50, 50), false)
	d.frame()
	return d.menuLabels(0)
}

// closeCtxMenu closes the open menu (and the shell menu with it).
func (d *uiDriver) closeCtxMenu() {
	d.u.menu.Close()
	d.frame()
}

const ctxMenuEntries = `{"version": 1, "entries": [
	{"text": "Convert", "match": ["*.jpg", "re:\\.webp$"], "command": "Run EACH PATH=x.exe {file}"},
	{"text": "AnyFile", "command": "Run PATH=y.exe {selpaths}"},
	{"separator": true},
	{"text": "FolderOnly", "folders": true, "match": [], "command": "Run PATH=z.exe DIR={file}"},
	{"text": "Both", "folders": true, "match": ["*.txt"], "menu": [
		{"text": "Inner", "command": "Run PATH=w.exe {file}"}]}
]}`

func TestLoadContextMenu(t *testing.T) {
	useContextMenuFile(t, ctxMenuEntries)
	es, st, ps := loadContextMenu()
	if len(ps) != 0 || st.readErr != nil {
		t.Fatalf("problems %q, %v", ps, st.readErr)
	}
	var got []string
	for _, e := range es {
		got = append(got, e.label())
	}
	if !slices.Equal(got, []string{"Convert", "AnyFile", "separator", "FolderOnly", "Both"}) {
		t.Fatalf("entries %q", got)
	}
	if len(es[0].pats) != 2 || es[1].Match != nil || es[3].Match == nil || !es[3].Folders || es[4].Menu == nil {
		t.Fatalf("fields %+v", es)
	}

	useContextMenuFile(t, "")
	if es, st, ps := loadContextMenu(); es != nil || st.readErr != nil || ps != nil {
		t.Fatalf("missing file: %v %v %q", es, st.readErr, ps)
	}

	for _, bad := range []string{`{"version": 1, "entries": [`, `{"version": 1, "entries": {}}`, `{"version": 9, "entries": []}`, `{"version": 1}`} {
		useContextMenuFile(t, bad)
		es, st, ps := loadContextMenu()
		if es != nil || st.readErr == nil || len(ps) != 1 || !strings.Contains(errText(ps[0]), "contextmenu.json cannot be read") {
			t.Errorf("%s: %v %v %q", bad, es, st.readErr, ps)
		}
	}

	useContextMenuFile(t, `{"version": 1, "other": 1, "entries": [
		{"text": "Good", "match": ["*.txt"], "command": "Go UP"},
		{"text": "Re", "match": ["re:("], "command": "Go UP"},
		{"text": "Empty", "match": [""], "command": "Go UP"},
		{"match": ["*.txt"], "command": "Go UP"},
		{"text": "Cmd", "command": "Foo"},
		{"text": "Sub", "menu": [{"text": "A", "match": ["*.txt"], "command": "Go UP"}]},
		{"separator": true, "folders": true},
		{"text": "Typo", "matches": ["*.txt"], "command": "Go UP"},
		{"text": "Menus", "menus": ["items"], "command": "Go UP"}
	]}`)
	es, _, ps = loadContextMenu()
	if len(es) != 1 || es[0].Text != "Good" {
		t.Fatalf("entries %+v", es)
	}
	for _, want := range []string{
		"contextmenu.json has errors; these entries are skipped:",
		`entry 2 (Re): match: "re:(": invalid regular expression`,
		`entry 3 (Empty): match: "": empty pattern`,
		`entry 4 (Go UP): needs a text`,
		`entry 5 (Cmd): unknown command "Foo"`,
		`entry 6 (Sub): json: unknown field "match"`,
		`entry 7 (separator): a separator has no other fields`,
		`entry 8 (Typo): json: unknown field "matches"`,
		`entry 9 (Menus): json: unknown field "menus"`,
		`unknown field "other"`,
	} {
		if len(ps) != 1 || !strings.Contains(errText(ps[0]), want) {
			t.Errorf("message lacks %q:\n%s", want, ps)
		}
	}
}

// ownLabels returns the labels of the own entries in labels: those after
// the built-in ones, up to the shell entries.
func ownLabels(labels []string) []string {
	var own []string
	for _, l := range labels {
		switch l {
		case "Convert", "AnyFile", "FolderOnly", "Both":
			own = append(own, l)
		}
	}
	return own
}

func TestContextMenuOwnEntries(t *testing.T) {
	d := ctxMenuDriver(t, ctxMenuEntries, "a.jpg", "B.WEBP", "c.txt", "e.png")
	for _, c := range []struct {
		names []string
		want  []string
	}{
		{[]string{"a.jpg"}, []string{"Convert", "AnyFile"}},
		{[]string{"B.WEBP"}, []string{"Convert", "AnyFile"}}, // case-insensitive, re:
		{[]string{"c.txt"}, []string{"AnyFile", "Both"}},
		{[]string{"e.png"}, []string{"AnyFile"}},
		{[]string{"d"}, []string{"FolderOnly", "Both"}},
		{[]string{"a.jpg", "B.WEBP"}, []string{"Convert", "AnyFile"}},
		{[]string{"a.jpg", "c.txt"}, []string{"AnyFile"}}, // all must match
		{[]string{"c.txt", "d"}, []string{"Both"}},
	} {
		got := d.ctxMenuOn(c.names...)
		d.closeCtxMenu()
		if own := ownLabels(got); !slices.Equal(own, c.want) {
			t.Errorf("%v: own entries %q, want %q (menu %q)", c.names, own, c.want, got)
		}
	}

	// After the built-in entries and a separator, before the shell's.
	got := d.ctxMenuOn("d")
	d.closeCtxMenu()
	k := slices.Index(got, "FolderOnly")
	if k < 1 || got[k-1] != "-" || k < slices.Index(got, "Copy path") {
		t.Fatalf("menu %q", got)
	}
	// The separator before FolderOnly is at the edge here: dropped.
	if want := []string{"FolderOnly", "Both"}; !slices.Equal(got[k:k+2], want) {
		t.Fatalf("own entries of a folder: %q", got)
	}
	if s := slices.Index(got, "Loading…"); s >= 0 && s < k {
		t.Fatalf("shell entries before own ones: %q", got)
	}
	got = d.ctxMenuOn("c.txt")
	d.closeCtxMenu()
	k = slices.Index(got, "AnyFile")
	if want := []string{"AnyFile", "-", "Both"}; k < 0 || !slices.Equal(got[k:k+3], want) {
		t.Fatalf("separator between own entries: %q", got)
	}
}

func TestContextMenuOwnRun(t *testing.T) {
	calls := holdRun(t, nil)
	d := ctxMenuDriver(t, ctxMenuEntries, "a.jpg", "b.jpg", "c.txt")
	root := d.u.lister().Path
	d.ctxMenuOn("a.jpg", "b.jpg")
	clickMenuItem(d, "Convert")
	d.settle()
	d.waitFor("two starts", func() bool { return len(calls()) == 2 })
	got := calls()
	if got[0].file != "x.exe" || !slices.Equal(got[0].args, []string{filepath.Join(root, "a.jpg")}) ||
		!slices.Equal(got[1].args, []string{filepath.Join(root, "b.jpg")}) {
		t.Fatalf("starts %+v", got)
	}

	// An item of a submenu runs on the entries too.
	d.ctxMenuOn("c.txt")
	d.frame()
	both := d.menuItem(0, "Both")
	if both.Sub == nil || len(both.Sub.Items) != 1 || both.Sub.Items[0].Label != "Inner" {
		t.Fatalf("submenu %+v", both.Sub)
	}
	d.u.menuActs[both.Sub.Items[0].ID](d.gtx())
	d.settle()
	d.waitFor("inner start", func() bool { return len(calls()) == 3 })
	if c := calls()[2]; c.file != "w.exe" || !slices.Equal(c.args, []string{filepath.Join(root, "c.txt")}) {
		t.Fatalf("inner start %+v", c)
	}
}

// An own entry whose command has nothing to do is greyed out; one with
// several lines runs as a sequence.
func TestContextMenuOwnGreyed(t *testing.T) {
	d := ctxMenuDriver(t, `{"version": 1, "entries": [
		{"text": "Off", "command": "Undo"},
		{"text": "On", "command": "Clipboard COPYPATHS"},
		{"text": "Seq", "command": ["Clipboard COPYPATHS", "Clipboard COPYPATHS"]}
	]}`, "a.txt")
	d.ctxMenuOn("a.txt")
	if !d.menuItem(0, "Off").Disabled || d.menuItem(0, "On").Disabled || d.menuItem(0, "Seq").Disabled {
		t.Fatalf("greyed: %+v", d.u.menu.Menu(0).Items)
	}
	clickMenuItem(d, "Seq")
	d.settle()
	if _, data, ok := d.router.WriteClipboard(); !ok || string(data) != filepath.Join(d.u.lister().Path, "a.txt") {
		t.Fatalf("sequence: %q %v", data, ok)
	}
}

// ctxFolderMenu opens the menu of the free area of the list and returns
// its labels.
func (d *uiDriver) ctxFolderMenu() []string {
	d.t.Helper()
	d.u.entryMenu(d.u.pane(0), -1, image.Pt(50, 50), false)
	d.frame()
	return d.menuLabels(0)
}

// The menu of the free area shows the own entries for folders: the
// folder counts as an entry, whatever is selected.
func TestContextMenuFolderMenu(t *testing.T) {
	d := ctxMenuDriver(t, ctxMenuEntries, "a.jpg", "c.txt")
	for _, sel := range []bool{false, true} {
		l := d.u.lister()
		l.ClearSelection()
		if sel {
			l.SelectNames(map[string]bool{"a.jpg": true})
		}
		got := d.ctxFolderMenu()
		d.closeCtxMenu()
		k := slices.Index(got, "FolderOnly")
		if own := ownLabels(got); !slices.Equal(own, []string{"FolderOnly", "Both"}) || k < 1 || got[k-1] != "-" || k < slices.Index(got, "Select all") {
			t.Fatalf("selected %v: menu %q", sel, got)
		}
	}
}

// The own entries of the menu of the free area run on the folder, also
// each line of a sequence; the cursor does not count.
func TestContextMenuFolderRun(t *testing.T) {
	d := ctxMenuDriver(t, `{"version": 1, "entries": [
		{"text": "Path", "folders": true, "command": "Clipboard COPYPATHS {file}"},
		{"text": "Seq", "folders": true, "command": ["Go REFRESH", "Clipboard COPYPATHS {name}"]}
	]}`, "a.txt")
	l := d.u.lister()
	root := l.Path
	l.Cursor = l.IndexOf("a.txt")
	d.ctxFolderMenu()
	clickMenuItem(d, "Path")
	d.settle()
	if _, data, ok := d.router.WriteClipboard(); !ok || string(data) != root {
		t.Fatalf("path: %q %v", data, ok)
	}
	d.ctxFolderMenu()
	clickMenuItem(d, "Seq")
	d.settle()
	if _, data, ok := d.router.WriteClipboard(); !ok || string(data) != filepath.Base(root) {
		t.Fatalf("sequence: %q %v", data, ok)
	}
}

// Under This PC the own entries of the menu of the free area have no
// folder, even with a selection: one that needs it reports that (binding
// errors do not grey out), one that does not runs.
func TestContextMenuFolderThisPC(t *testing.T) {
	d := ctxMenuDriver(t, `{"version": 1, "entries": [
		{"text": "Path", "folders": true, "command": "Clipboard COPYPATHS {file}"},
		{"text": "Plain", "folders": true, "command": "Go REFRESH"}
	]}`, "a.txt")
	l := d.u.lister()
	l.SelectNames(map[string]bool{"a.txt": true})
	if x := folderTarget(d.u.pane(0)); len(x.items) != 1 || x.items[0] != l.Path {
		t.Fatalf("target %q", x.items)
	}
	root := l.Path
	l.Path = app.ThisPC // only for the menu: no listing of the drives
	defer func() { l.Path = root }()
	if x := folderTarget(d.u.pane(0)); x.items == nil || len(x.items) != 0 {
		t.Fatalf("target under This PC %#v", x.items)
	}
	d.ctxFolderMenu()
	if d.menuItem(0, "Plain").Disabled {
		t.Fatalf("greyed: %+v", d.u.menu.Menu(0).Items)
	}
	clickMenuItem(d, "Path")
	d.frame()
	if _, data, ok := d.router.WriteClipboard(); ok {
		t.Fatalf("clipboard %q", data)
	}
	if !d.tq().IsOpen() || !strings.Contains(d.tq().Text, "no file for {file}") {
		t.Fatalf("dialog %v %q", d.tq().IsOpen(), d.tq().Text)
	}
}

// ctxTreeDriver starts a window with contextmenu.json holding data and the
// tree shown on a folder with the folders dirs.
func ctxTreeDriver(t *testing.T, data string, dirs ...string) (*uiDriver, string) {
	t.Helper()
	useContextMenuFile(t, data)
	d, root := newTreeDriver(t, dirs...)
	d.u.reloadContextMenu(readContextMenu()) // Open does not read the settings
	if len(d.u.ctxMenu) == 0 {
		t.Fatal("no own entries")
	}
	return d, root
}

// ctxTreeMenu opens the tree menu of n and returns its labels.
func (d *uiDriver) ctxTreeMenu(n *app.Node) []string {
	d.t.Helper()
	treeMenuItems(d, n)
	return d.menuLabels(0)
}

// The menu of a real folder of the tree shows the own entries for folders;
// groups and the free area show none.
func TestContextMenuTree(t *testing.T) {
	d, root := ctxTreeDriver(t, ctxMenuEntries, "sub")
	m := d.u.tree.model
	got := d.ctxTreeMenu(treeNodeOf(m, root))
	d.closeCtxMenu()
	k := slices.Index(got, "FolderOnly")
	if own := ownLabels(got); !slices.Equal(own, []string{"FolderOnly", "Both"}) || k < 1 || got[k-1] != "-" || k < slices.Index(got, "Refresh") {
		t.Fatalf("folder node: menu %q", got)
	}
	var group *app.Node
	for i := range m.Len() {
		if n := m.Node(i); n.Kind == app.NodeGroup {
			group = n
			break
		}
	}
	if group == nil {
		t.Fatal("no group node")
	}
	for _, n := range []*app.Node{group, nil} {
		got := d.ctxTreeMenu(n)
		d.closeCtxMenu()
		if own := ownLabels(got); len(own) != 0 {
			t.Errorf("node %v: own entries %q", n, own)
		}
	}
}

// The own entries of the tree menu run on its node, also each line of a
// sequence; the lister's selection does not count.
func TestContextMenuTreeRun(t *testing.T) {
	d, root := ctxTreeDriver(t, `{"version": 1, "entries": [
		{"text": "Path", "folders": true, "command": "Clipboard COPYPATHS {file}"},
		{"text": "Seq", "folders": true, "command": ["Go REFRESH", "Clipboard COPYPATHS {name}"]}
	]}`, "sub", "other")
	expandTreeRoot(d, root, "sub")
	d.u.lister().SelectNames(map[string]bool{"other": true})
	sub := filepath.Join(root, "sub")
	n := treeNodeOf(d.u.tree.model, sub)
	d.ctxTreeMenu(n)
	clickMenuItem(d, "Path")
	d.settle()
	if _, data, ok := d.router.WriteClipboard(); !ok || !app.SamePath(string(data), sub) {
		t.Fatalf("path: %q %v", data, ok)
	}
	d.ctxTreeMenu(n)
	clickMenuItem(d, "Seq")
	d.settle()
	if _, data, ok := d.router.WriteClipboard(); !ok || string(data) != "sub" {
		t.Fatalf("sequence: %q %v", data, ok)
	}
}

// ctxCrumbMenu opens the menu of the path bar segment for path and returns
// its labels.
func (d *uiDriver) ctxCrumbMenu(path string) []string {
	d.t.Helper()
	d.u.crumbContextMenu(d.u.pane(0), path, image.Pt(50, 50))
	d.frame()
	return d.menuLabels(0)
}

// The menu of a folder segment of the path bar shows the own entries for
// folders; This PC and a server show none.
func TestContextMenuCrumb(t *testing.T) {
	d := ctxMenuDriver(t, ctxMenuEntries, "a.jpg")
	got := d.ctxCrumbMenu(filepath.Join(d.u.lister().Path, "d"))
	d.closeCtxMenu()
	k := slices.Index(got, "FolderOnly")
	if own := ownLabels(got); !slices.Equal(own, []string{"FolderOnly", "Both"}) || k < 1 || got[k-1] != "-" || k < slices.Index(got, "Add to favorites") {
		t.Fatalf("folder segment: menu %q", got)
	}
	for _, p := range []string{app.ThisPC, `\\srv`} {
		got := d.ctxCrumbMenu(p)
		d.closeCtxMenu()
		if own := ownLabels(got); len(own) != 0 {
			t.Errorf("%q: own entries %q", p, own)
		}
	}
}

// The own entries of the path bar menu run on its segment, also each line
// of a sequence; the selection and the cursor do not count.
func TestContextMenuCrumbRun(t *testing.T) {
	d := ctxMenuDriver(t, `{"version": 1, "entries": [
		{"text": "Path", "folders": true, "command": "Clipboard COPYPATHS {file}"},
		{"text": "Seq", "folders": true, "command": ["Go REFRESH", "Clipboard COPYPATHS {name}"]}
	]}`, "a.txt")
	l := d.u.lister()
	root := l.Path
	l.SelectNames(map[string]bool{"a.txt": true})
	l.Cursor = l.IndexOf("a.txt")
	d.ctxCrumbMenu(root)
	clickMenuItem(d, "Path")
	d.settle()
	if _, data, ok := d.router.WriteClipboard(); !ok || !app.SamePath(string(data), root) {
		t.Fatalf("path: %q %v", data, ok)
	}
	d.ctxCrumbMenu(root)
	clickMenuItem(d, "Seq")
	d.settle()
	if _, data, ok := d.router.WriteClipboard(); !ok || string(data) != filepath.Base(root) {
		t.Fatalf("sequence: %q %v", data, ok)
	}
}

// TestContextMenuOwnChecked: an own entry whose line already holds shows a
// check mark, others do not.
func TestContextMenuOwnChecked(t *testing.T) {
	d := ctxMenuDriver(t, `{"version": 1, "entries": [
		{"text": "Details", "command": "Set VIEW=details"},
		{"text": "List", "command": "Set VIEW=list"}
	]}`, "a.txt")
	d.ctxMenuOn("a.txt")
	if !d.menuItem(0, "Details").Checked || d.menuItem(0, "List").Checked {
		t.Fatalf("checks: %+v", d.u.menu.Menu(0).Items)
	}
}

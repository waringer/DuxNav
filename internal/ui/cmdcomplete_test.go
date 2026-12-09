package ui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/vfs"
)

// compLabels returns the labels of the completions shown in the command
// bar and the selected one.
func (d *uiDriver) compLabels() ([]string, int) {
	items, sel := d.tv().cmdBar.Completions()
	var out []string
	for _, it := range items {
		out = append(out, it.Label)
	}
	return out, sel
}

// openBar opens the command bar empty.
func (d *uiDriver) openBar() {
	d.t.Helper()
	d.key("P", key.ModShortcut|key.ModShift)
	if !d.tv().cmdBar.Open {
		d.t.Fatal("Ctrl+Shift+P did not open the command bar")
	}
	d.settleFocus()
}

// TestCommandBarComplete: typing opens the completions above the bar; ↓ ↑
// select, Tab takes one, Enter takes and runs, Esc closes the list first;
// a click takes one; ↑ without a list browses the history; Ctrl+Space asks
// for the list; the syntax shows below the input.
func TestCommandBarComplete(t *testing.T) {
	d, root := newDirDriver(t, "dir")
	u, tv := d.u, d.tv()
	l := u.lister()
	dir := filepath.Join(root, "dir")
	l.Navigate(dir)
	d.settle()

	d.openBar()
	d.key(key.NameSpace, key.ModShortcut)
	if labels, _ := d.compLabels(); len(labels) == 0 {
		t.Fatal("Ctrl+Space on an empty line: no list")
	}
	d.key(key.NameEscape, 0)
	d.typeText("go ba")
	d.frame()
	if labels, _ := d.compLabels(); strings.Join(labels, "|") != "BACK|BACKGROUND" {
		t.Fatalf("go ba: %v", labels)
	}
	if !strings.HasPrefix(tv.cmdBar.Info, "Go [UP] ") {
		t.Fatalf("syntax %q", tv.cmdBar.Info)
	}
	d.key(key.NameDownArrow, 0)
	d.key(key.NameDownArrow, 0)
	d.key(key.NameUpArrow, 0)
	if _, sel := d.compLabels(); sel != 0 {
		t.Fatalf("↓ ↓ ↑ in the list: selected %d", sel)
	}
	d.key(key.NameTab, 0)
	// The arguments come with the paths, which are listed in a goroutine.
	joined := func() string { l, _ := d.compLabels(); return strings.Join(l, "|") }
	d.waitFor("go BACK: list", func() bool { return joined() != "" })
	labels, _ := d.compLabels()
	if tv.cmdBar.Text() != "go BACK " || !strings.Contains(strings.Join(labels, "|"), "UP") || strings.Contains(strings.Join(labels, "|"), "BACK|") {
		t.Fatalf("after Tab: %q, %v", tv.cmdBar.Text(), labels)
	}
	d.key(key.NameEscape, 0)
	if labels, _ := d.compLabels(); len(labels) != 0 || !tv.cmdBar.Open {
		t.Fatalf("first Esc: list %v, bar open %v", labels, tv.cmdBar.Open)
	}
	d.key(key.NameEscape, 0)
	if tv.cmdBar.Open {
		t.Fatal("second Esc: bar still open")
	}
	d.settleFocus()

	// Enter on a selected completion takes it and runs the line.
	d.openBar()
	d.typeText("go u")
	d.waitFor("go u: list", func() bool { return strings.HasPrefix(joined(), "UP") })
	d.key(key.NameDownArrow, 0)
	d.key(key.NameReturn, 0)
	d.settle()
	if tv.cmdBar.Open || !app.SamePath(l.Path, root) {
		t.Fatalf("Enter on UP: bar open %v, %q", tv.cmdBar.Open, l.Path)
	}

	// A click takes a completion; after KEY= the values follow.
	d.openBar()
	d.typeText("favorite mo")
	d.frame()
	labels, _ = d.compLabels()
	if strings.Join(labels, "|") != "MOVE=up|down" {
		t.Fatalf("favorite mo: %v", labels)
	}
	rowH := float32(u.th.RowHeight)
	top := float32(u.paneOrigin[0].Y + u.panes[0].listRect.Max.Y)
	x := float32(u.paneOrigin[0].X+u.th.TextWidth(d.gtx(), "Command:")) + 5
	d.click(f32.Pt(x, top-rowH/2))
	d.frame()
	if labels, _ := d.compLabels(); tv.cmdBar.Text() != "favorite MOVE=" || strings.Join(labels, "|") != "up|down" {
		t.Fatalf("after the click: %q, %v", tv.cmdBar.Text(), labels)
	}
	d.key(key.NameEscape, 0)
	d.key(key.NameEscape, 0)
	d.settleFocus()

	// ↑ without a list browses the history, twice in a row.
	d.runBar("Go BACK")
	d.openBar()
	d.key(key.NameUpArrow, 0)
	if tv.cmdBar.Text() != "Go BACK" {
		t.Fatalf("first ↑: %q", tv.cmdBar.Text())
	}
	d.key(key.NameUpArrow, 0)
	if tv.cmdBar.Text() != "go UP" {
		t.Fatalf("second ↑: %q (list %v)", tv.cmdBar.Text(), func() []string { l, _ := d.compLabels(); return l }())
	}
}

// TestCommandBarPaths: path values get the entries of their folder, a
// relative one from the lister's folder; PATH only folders, FILES files
// too; a folder is quoted when needed and lists its entries next; a late
// answer after the list closed is dropped.
func TestCommandBarPaths(t *testing.T) {
	d := newFileDriver(t, "file.txt")
	tv := d.tv()
	root := d.u.lister().Path
	for _, n := range []string{"sub dir", "Docs", filepath.Join("sub dir", "inner")} {
		if err := os.Mkdir(filepath.Join(root, n), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	d.settle()
	joined := func() string { l, _ := d.compLabels(); return strings.Join(l, "|") }
	reopen := func(line string) {
		t.Helper()
		if tv.cmdBar.Open {
			d.key(key.NameEscape, 0)
			d.key(key.NameEscape, 0)
			d.settleFocus()
		}
		d.openBar()
		d.typeText(line)
	}

	reopen("Go PATH=")
	d.waitFor("PATH= folders", func() bool { return strings.HasPrefix(joined(), `Docs\|sub dir\`) })
	if strings.Contains(joined(), "file.txt") {
		t.Fatalf("PATH= lists files: %s", joined())
	}

	// Positional: the arguments first, then the paths; the list scrolls.
	reopen("Go ")
	d.waitFor("arguments and paths", func() bool { return strings.Contains(joined(), `COUNT=<n>|Docs\|sub dir\`) })
	if !strings.HasPrefix(joined(), "UP|") {
		t.Fatalf("Go: %s", joined())
	}
	for range 13 { // to the 13th, Docs\
		d.key(key.NameDownArrow, 0)
	}
	if shown := tv.cmdBar.ShownCompletions(); len(shown) != 10 || shown[9].Label != `Docs\` {
		t.Fatalf("after 13×↓: shown %v", shown)
	}

	reopen("Go PATH=su")
	d.waitFor("su", func() bool { return joined() == `sub dir\` })
	d.key(key.NameTab, 0)
	if got := tv.cmdBar.Text(); got != `Go PATH="sub dir\"` {
		t.Fatalf("after Tab: %q", got)
	}
	d.waitFor("next level", func() bool { return joined() == `inner\` })

	reopen("clipboard COPY fi")
	d.waitFor("files", func() bool { return joined() == "FILES=<path>|file.txt" })
	d.key(key.NameDownArrow, 0)
	d.key(key.NameDownArrow, 0)
	d.key(key.NameTab, 0)
	if got := tv.cmdBar.Text(); got != "clipboard COPY file.txt " {
		t.Fatalf("file taken: %q", got)
	}

	// An absolute folder in an open quote.
	reopen(`Go "` + filepath.Join(root, "sub dir") + `\`)
	d.waitFor("absolute", func() bool { return joined() == `inner\` })
	d.key(key.NameTab, 0)
	if got, want := tv.cmdBar.Text(), `Go "`+filepath.Join(root, "sub dir", "inner")+`\"`; got != want {
		t.Fatalf("absolute: %q, want %q", got, want)
	}

	// A late answer after Enter (refused: the bar stays) stays unseen.
	hold, listed := make(chan struct{}), make(chan struct{})
	orig := listSuggestions
	listSuggestions = func(ctx context.Context, p vfs.Provider, dir string, vis app.Visibility, exts []string) ([]app.Folder, error) {
		defer close(listed)
		<-hold
		return orig(ctx, p, dir, vis, exts)
	}
	t.Cleanup(func() { listSuggestions = orig })
	reopen(`Favorite MOVE=up PATH="sub dir\`)
	d.key(key.NameReturn, 0)
	d.settle()
	close(hold)
	<-listed
	d.settle()
	if l, _ := d.compLabels(); len(l) != 0 || !tv.cmdBar.Open || tv.cmdBar.Hint == "" {
		t.Fatalf("late answer: list %v, bar open %v, hint %q", l, tv.cmdBar.Open, tv.cmdBar.Hint)
	}
}

// TestCommandBarPlaceholders: { offers the placeholders; after {dest} and
// {source} the folders of the other and the active lister follow the
// placeholder, which stays; with one lister {dest} has no folders.
func TestCommandBarPlaceholders(t *testing.T) {
	d, dest := dualFileDriver(t, "file.txt")
	tv := d.tv()
	src := d.u.lister().Path
	for _, p := range []string{filepath.Join(dest, "Docs"), filepath.Join(dest, "My Docs"), filepath.Join(src, "Src")} {
		if err := os.Mkdir(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	joined := func() string { l, _ := d.compLabels(); return strings.Join(l, "|") }
	reopen := func(line string) {
		t.Helper()
		if tv.cmdBar.Open {
			d.key(key.NameEscape, 0)
			d.key(key.NameEscape, 0)
			d.settleFocus()
		}
		d.openBar()
		d.typeText(line)
	}

	reopen("Go {")
	d.waitFor("placeholders", func() bool { return strings.HasPrefix(joined(), "{source} – folder of the active lister|{dest}") })
	if !strings.Contains(joined(), "{sel} –") {
		t.Fatalf("positional without {sel}: %s", joined())
	}
	d.typeText("de")
	d.waitFor("{de", func() bool { return joined() == "{dest} – folder of the other lister" })
	d.key(key.NameTab, 0)
	if got := tv.cmdBar.Text(); got != "Go {dest}" {
		t.Fatalf("after Tab: %q", got)
	}
	d.waitFor("folders of dest", func() bool { return joined() == `Docs\|My Docs\` })
	d.typeText(`\M`)
	d.waitFor(`\M`, func() bool { return joined() == `My Docs\` })
	d.key(key.NameTab, 0)
	if got := tv.cmdBar.Text(); got != `Go {dest}"\My Docs\"` {
		t.Fatalf("folder taken: %q", got)
	}
	d.key(key.NameReturn, 0)
	d.settle()
	if got, want := d.u.lister().Path, filepath.Join(dest, "My Docs"); got != want {
		t.Fatalf("Enter: in %q, want %q", got, want)
	}

	// TO= is no place for {sel}; {source} lists the active lister.
	d.u.lister().Navigate(src)
	d.settle()
	reopen("Clipboard PASTE TO={")
	d.waitFor("TO= placeholders", func() bool { return strings.HasPrefix(joined(), "{source}") })
	if strings.Contains(joined(), "{sel}") {
		t.Fatalf("{sel} after TO=: %s", joined())
	}
	reopen(`Go {source}\`)
	d.waitFor("folders of source", func() bool { return joined() == `Src\` })

	// One lister: no folders for {dest}.
	d.u.ws.ToggleDual()
	d.settle()
	reopen(`Go {dest}\`)
	d.settle()
	if joined() != "" {
		t.Fatalf("one lister: %s", joined())
	}
}

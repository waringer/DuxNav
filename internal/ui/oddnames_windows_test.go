package ui

import (
	"image"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// oddRoot is a folder with entries named like a variable: the folder
// %DUXTEST% with the folder in, and the file %DUXTEST%.txt. The variable is
// "other", and there are other and other.txt too: who expands it gets those.
func oddRoot(t *testing.T) (root, odd, file string) {
	t.Helper()
	t.Setenv("DUXTEST", "other")
	root = t.TempDir()
	odd, file = filepath.Join(root, "%DUXTEST%"), filepath.Join(root, "%DUXTEST%.txt")
	mkdir(t, odd)
	mkdir(t, filepath.Join(odd, "in"))
	mkdir(t, filepath.Join(root, "other"))
	for _, p := range []string{file, filepath.Join(root, "other.txt"), filepath.Join(root, "x.txt"), filepath.Join(odd, "%DUXTEST%.txt")} {
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root, odd, file
}

// What a placeholder stands for and the lines DuxNav makes name exactly the
// entry; a typed variable is expanded.
func TestNamesLikeVariables(t *testing.T) {
	root, odd, _ := oddRoot(t)
	other := filepath.Join(root, "other")
	d := searchDriver(t, root)
	run := func(line string, items ...string) {
		t.Helper()
		if err := d.runOn(line, items...); err != nil {
			t.Fatalf("%s: %v", line, err)
		}
	}

	for _, c := range []struct {
		line, item, want string
	}{
		{"Go PATH={file}", odd, odd},
		{"Go PATH={dir}", filepath.Join(odd, "in"), odd},
		{`Go PATH={dir}\in`, filepath.Join(odd, "in"), filepath.Join(odd, "in")},
		{goLine(odd), "", odd},
		{`Go "{%}DUXTEST{%}"`, "", odd},
		{"Go %DUXTEST%", "", other},
		{`Go "` + odd + `"`, "", other},
		{`Go "{dir}\%DUXTEST%"`, odd, other},
	} {
		d.goTo(root)
		var items []string
		if c.item != "" {
			items = []string{c.item}
		}
		run(c.line, items...)
		d.arrive(c.line, c.want)
	}

	// The path bar and what it suggests: the folder of the tab is meant as
	// it is shown.
	d.goTo(odd)
	d.typePath(odd + `\in`)
	d.arrive("path bar", filepath.Join(odd, "in"))
	d.goTo(odd)
	d.key("L", key.ModShortcut)
	d.frame()
	d.key(key.NameReturn, 0)
	d.settle()
	d.arrive("path bar unchanged", odd)
	d.typePath(odd)
	d.settle()
	d.arrive("path bar with the same text", odd)
	if got := (&pathSuggest{base: odd}).dirOf(odd + `\`); filepath.Clean(got) != odd {
		t.Errorf("suggestions of %q", got)
	}
	d.typePath(root + `\%DUXTEST%\..\%DUXTEST%`) // not only the folder: typed
	d.arrive("path bar, typed variable", other)

	d.goTo(root)
	if got, err := resolveFrom(&app.Lister{Path: odd}, odd); err != nil || got != odd {
		t.Errorf("From: %q, %v", got, err)
	}
	run("Favorite ADD PATH={file}", odd)
	if favs := d.u.favorites; favs.Index(odd) < 0 || favs.Index(other) >= 0 {
		t.Errorf("favorites %v", favs.Items)
	}
	run("Search FROM={file} HERE", odd)
	d.settle()
	if got := folderOf(d.u.lister().Path); got != odd {
		t.Errorf("searched in %q", got)
	}
}

// The path bar with the mouse: a click on a segment, Open in its menu and a
// folder in the list of a separator open that folder itself.
func TestPathBarClickNamesLikeVariables(t *testing.T) {
	root, odd, _ := oddRoot(t)
	d := searchDriver(t, root)
	segment := func(path string) f32.Point {
		t.Helper()
		d.frame()
		segs := d.tv().crumb.Segments()
		i := slices.IndexFunc(segs, func(s widget.CrumbSegment) bool { return s.Path == path })
		if i < 0 {
			t.Fatalf("no segment of %s", path)
		}
		at := d.u.ws.Active
		return widget.Center(segs[i].Rect.Add(d.u.panes[at].crumbRect.Min).Add(d.u.paneOrigin[at]))
	}
	choose := func(label string) {
		t.Helper()
		m := d.u.menu.Menu(0)
		if m == nil {
			t.Fatal("no menu")
		}
		i := slices.IndexFunc(m.Items, func(it widget.MenuItem) bool { return it.Label == label })
		if i < 0 {
			t.Fatalf("menu %v lacks %q", menuLabels(m), label)
		}
		act := d.u.menuActs[m.Items[i].ID]
		d.key(key.NameEscape, 0)
		act(d.gtx())
	}

	d.goTo(filepath.Join(odd, "in"))
	d.click(segment(odd))
	d.arrive("click", odd)

	d.goTo(filepath.Join(odd, "in"))
	d.clickMods(segment(odd), 0, true)
	d.frame()
	choose("Open")
	d.arrive("Open", odd)

	d.goTo(root)
	d.u.crumbMenu(d.u.pane(d.u.ws.Active), widget.Dropdown{Path: root}, image.Point{})
	d.waitFor("the subfolders", func() bool {
		m := d.u.menu.Menu(0)
		return m != nil && slices.Contains(menuLabels(m), "%DUXTEST%")
	})
	choose("%DUXTEST%")
	d.arrive("dropdown", odd)
}

// Open and Run start the file itself.
func TestStartNamesLikeVariables(t *testing.T) {
	root, odd, file := oddRoot(t)
	d := searchDriver(t, root)
	opened := make(chan string, 1)
	old := openPath
	t.Cleanup(func() { openPath = old })
	openPath = func(path string, open bool) (string, error) {
		opened <- path
		return "", nil
	}
	for _, line := range []string{"Open {file}", "Open PATH=" + command.Quote(file)} {
		if err := d.runOn(line, file); err != nil {
			t.Fatal(err)
		}
		if got := <-opened; got != file {
			t.Errorf("%s opened %q", line, got)
		}
		d.settle()
	}

	calls := holdRun(t, nil)
	if err := d.runOn(`Run PATH={file} DIR={dir}\%DUXTEST% {name}`, filepath.Join(odd, "%DUXTEST%.txt")); err != nil {
		t.Fatal(err)
	}
	d.waitFor("the start", func() bool { return len(calls()) == 1 })
	c := calls()[0]
	if c.file != filepath.Join(odd, "%DUXTEST%.txt") || c.dir != filepath.Join(odd, "other") || !slices.Equal(c.args, []string{"%DUXTEST%"}) {
		t.Errorf("started %+v", c)
	}
}

// Restore puts the item into the folder of the other lister itself.
func TestRestoreNamesLikeVariables(t *testing.T) {
	t.Setenv("DUXTEST", "sub")
	d, items, other, dst := binOther(t, filepath.Join(t.TempDir(), "a.txt"))
	odd := mkdir(t, filepath.Join(dst, "%DUXTEST%"))
	other.Navigate(odd)
	d.waitFor("the other lister", func() bool { return other.Path == odd && !other.Loading })
	if err := d.runOn("Restore TO={dest}", items[0]); err != nil {
		t.Fatal(err)
	}
	d.waitFor("the restored file", func() bool {
		return exists(filepath.Join(odd, "a.txt")) || exists(filepath.Join(dst, "sub", "a.txt"))
	})
	if !exists(filepath.Join(odd, "a.txt")) {
		t.Error("restored into sub")
	}
}

// An error shows the path as it was given.
func TestErrorNamesLikeVariables(t *testing.T) {
	root, _, file := oddRoot(t)
	d := searchDriver(t, root)
	const want = `"C:%DUXTEST%" is not a full path`
	if err := d.runOn("Go PATH=C:{name}", file); err == nil || err.Error() != want {
		t.Errorf("%q, want %q", err, want)
	}
}

// Files go into the folder that was meant and only the named file goes away.
func TestFilesNamesLikeVariables(t *testing.T) {
	root, odd, _ := oddRoot(t)
	d := searchDriver(t, root)
	rec := &fakeRecycle{bin: t.TempDir()}
	d.useQueue(rec)
	clp := testClip(t)
	x := filepath.Join(root, "x.txt")
	if err := clp.WriteFiles([]string{x}, false); err != nil {
		t.Fatal(err)
	}
	// The line of "Paste into folder".
	if err := d.runOn("Clipboard PASTE TO=" + command.Quote(odd)); err != nil {
		t.Fatal(err)
	}
	d.waitFor("the paste", func() bool { return exists(filepath.Join(odd, "x.txt")) })
	if err := d.runOn("Copy "+command.Quote(x)+" TO={dir}", filepath.Join(odd, "in", "y")); err != nil {
		t.Fatal(err)
	}
	d.waitFor("the copy", func() bool { return exists(filepath.Join(odd, "in", "x.txt")) })
	if exists(filepath.Join(root, "other", "x.txt")) {
		t.Error("a file went to other")
	}
	inner := filepath.Join(odd, "%DUXTEST%.txt")
	if err := d.runOn(`Delete .\{%}DUXTEST{%}\{name}.txt`, filepath.Join(root, "%DUXTEST%.txt")); err != nil {
		t.Fatal(err)
	}
	d.waitFor("the recycle bin", func() bool { return slices.Equal(rec.got(), []string{inner}) })
}

package ui

import (
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
)

// rooted is the path p without its drive (\dir\x).
func rooted(p string) string { return p[len(filepath.VolumeName(p)):] }

// goTo shows folder in the lister.
func (d *uiDriver) goTo(folder string) {
	d.t.Helper()
	d.u.lister().Navigate(folder)
	d.arrive("start", folder)
}

// arrive waits until the lister shows folder.
func (d *uiDriver) arrive(what, folder string) {
	d.t.Helper()
	l := d.u.lister()
	d.waitFor(what+": "+folder, func() bool { d.frame(); return l.Path == folder && !l.Loading && l.Message == "" })
}

// typePath enters text in the path bar.
func (d *uiDriver) typePath(text string) {
	d.t.Helper()
	d.key("L", key.ModShortcut)
	d.frame()
	d.typeText(text)
	d.key(key.NameReturn, 0)
	d.frame()
}

// Go, Open and the path bar take a relative path from the folder of the
// lister and one from the root (\x) on its drive, not from the working
// folder of the process; "C:x" is refused.
func TestRelativePaths(t *testing.T) {
	root := exactRoot(t)
	d := searchDriver(t, root)
	foo := filepath.Join(root, "foo.")
	for _, p := range []string{"foo.", rooted(foo)} {
		for _, cmd := range []string{"Go PATH=", "Open PATH="} {
			d.goTo(root)
			if err := d.runOn(cmd + command.Quote(p)); err != nil {
				t.Fatalf("%s%s: %v", cmd, p, err)
			}
			d.arrive(cmd+p, foo)
		}
		d.goTo(root)
		d.typePath(p)
		d.arrive("path bar "+p, foo)
	}

	d.goTo(root)
	bad := filepath.VolumeName(root) + "foo"
	for _, line := range []string{"Go PATH=" + bad, "Open PATH=" + bad, "Open CONTAINING PATH=" + bad, "Run PATH=" + bad, "Run PATH=x.exe DIR=" + bad} {
		if err := d.runOn(line); err == nil || !strings.Contains(err.Error(), "is not a full path") {
			t.Errorf("%s: %v", line, err)
		}
	}
	d.typePath(bad)
	if !strings.Contains(d.tq().Text, "is not a full path") {
		t.Errorf("path bar: %s without a dialog", bad)
	}
	if l := d.u.lister(); l.Path != root {
		t.Errorf("went to %s", l.Path)
	}
}

// In This PC there is no folder to start from; its name and that of the
// recycle bin stay locations.
func TestGoPath(t *testing.T) {
	search := app.FormatSearchPath(app.SearchQuery{From: `D:\a`})
	for _, c := range []struct{ at, p, want string }{ // want "-": refused
		{app.ThisPC, "x", "-"},
		{app.ThisPC, `\x`, "-"},
		{app.ThisPC, "c:", `c:\`},
		{app.RecycleBin, "x", "-"},
		{search, "x", `D:\a\x`},
		{search, `\x`, `D:\x`},
		{`D:\a`, "this pc", app.ThisPC},
		{`D:\a`, "", app.ThisPC},
		{`D:\a`, "Recycle Bin", app.RecycleBin},
		{`D:\a`, search, search},
		{`D:\a`, `"C:\foo" `, `C:\foo`},
		{`D:\a`, ` "C:\foo "`, `C:\foo `},
		{`D:\a`, `C:\foo `, `C:\foo `},
		{`D:\a`, `foo `, `D:\a\foo `},
		{`D:\a`, ` foo`, `D:\a\ foo`},
		{`D:\a`, ` `, `D:\a\ `},
		{`D:\a`, `" foo"`, `D:\a\ foo`},
		{`D:\a`, `""`, app.ThisPC},
		{`D:\a`, "\r\n", app.ThisPC},
		{`D:\a`, " C:\\foo\r\n", `C:\foo`},
		{`D:\a`, ` c:`, `c:\`},
		{`D:\a`, ` C:x`, `-`},
		{`D:\a`, ` \\srv\share\x`, `\\srv\share\x`},
		{`D:\a`, ` This PC `, app.ThisPC},
		{`D:\a`, ` recycle bin`, app.RecycleBin},
		{app.ThisPC, ` `, `-`},
	} {
		got, err := goPath(c.at, c.p)
		if err != nil {
			got = "-"
		}
		if got != c.want {
			t.Errorf("at %q, %q: %q, want %q", c.at, c.p, got, c.want)
		}
	}
}

// A space at the end of a path typed in the path bar belongs to the name:
// "one " is not the folder one.
func TestPathBarSpaceAtEnd(t *testing.T) {
	root := exactRoot(t)
	d := searchDriver(t, root)
	d.typePath(filepath.Join(root, "one") + " ")
	l := d.u.lister()
	d.waitFor("one with a space", func() bool { d.frame(); return !l.Loading && l.Path != root || l.Message != "" })
	if l.Path == filepath.Join(root, "one") {
		t.Error("opened one")
	}
}

// A space at the beginning of a name typed in the path bar or given to Go
// belongs to it; before a full path it does not count.
func TestPathBarSpaceAtBeginning(t *testing.T) {
	root := exactRoot(t)
	lead := mkdir(t, filepath.Join(root, " lead"))
	d := searchDriver(t, root)
	d.typePath(" lead")
	d.arrive("path bar", lead)
	d.goTo(root)
	if err := d.runOn("Go \" lead\""); err != nil {
		t.Fatal(err)
	}
	d.arrive("Go", lead)
	d.typePath(" " + root)
	d.arrive("full path", root)
}

// Run takes \x on the drive of the lister, an address as it is.
func TestRunPath(t *testing.T) {
	for _, c := range []struct {
		p, base string
		bare    bool
		want    string // "-": refused
	}{
		{`x.exe`, `D:\a`, true, `x.exe`},
		{`x.exe`, ``, true, `x.exe`},
		{`t\x.exe`, `D:\a`, true, `D:\a\t\x.exe`},
		{`.\x.exe`, `D:\a`, true, `D:\a\x.exe`},
		{`\foo.\x.exe`, `D:\a`, true, `D:\foo.\x.exe`},
		{`D:foo.\x.exe`, `D:\a`, true, `-`},
		{`t\x.exe`, ``, true, `-`},
		{`https://example.com/x`, `D:\a`, true, `https://example.com/x`},
		{`ms-settings://x`, ``, true, `ms-settings://x`},
		{`sub\https://example.com/x`, `D:\a`, true, `D:\a\sub\https:\example.com\x`},
		{`\s\a://b`, `D:\a`, true, `D:\s\a:\b`},
		{`://x`, `D:\a`, true, `D:\a\:\x`},
		{`sub`, `D:\a`, false, `D:\a\sub`},
		{`\sub`, `D:\a`, false, `D:\sub`},
		{`D:`, `C:\a`, false, `D:\`},
		{``, `D:\a`, false, `D:\a`},
	} {
		got, err := runPath(c.p, c.base, c.bare)
		if err != nil {
			got = "-"
		}
		if got != c.want {
			t.Errorf("runPath(%q, %q, %v) = %q, want %q", c.p, c.base, c.bare, got, c.want)
		}
	}
}

// The path bar suggests the folders of the lister for a name, in a search
// those of the folder it started in, and goes where the suggestion says.
func TestPathBarSuggestsRelative(t *testing.T) {
	root := exactRoot(t)
	d := searchDriver(t, root)
	crumb := &d.tv().crumb
	d.key("L", key.ModShortcut)
	d.frame()
	d.typeText("on")
	d.waitFor("suggestion one", func() bool { d.frame(); s, _ := crumb.Suggestions(); return len(s) > 0 && s[0] == "one" })
	d.key(key.NameDownArrow, 0)
	d.key(key.NameReturn, 0)
	d.arrive("suggestion", filepath.Join(root, "one"))

	if got := folderOf(app.FormatSearchPath(app.SearchQuery{From: root})); got != root {
		t.Errorf("a search starts paths at %q", got)
	}
}

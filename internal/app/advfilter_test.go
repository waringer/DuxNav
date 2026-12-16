package app

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/vfs"
)

// fixNow sets the clock of relative filter times to now for the test.
func fixNow(t *testing.T, now time.Time) {
	t.Helper()
	old := filterNow
	filterNow = func() int64 { return now.Unix() }
	t.Cleanup(func() { filterNow = old })
}

func mustFilter(t *testing.T, kv ...string) AdvFilter {
	t.Helper()
	m := map[string]string{}
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[i]] = kv[i+1]
	}
	f, err := ParseAdvFilter(m)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestAdvFilterParse(t *testing.T) {
	fixNow(t, time.Date(2026, 11, 27, 12, 0, 0, 0, time.Local))
	for _, c := range []struct{ key, text, err string }{
		{"SIZE", "1MB..", ""},
		{"SIZE", "..500 kb", ""},
		{"SIZE", "1.5MB..2GB", ""},
		{"SIZE", "100", ""},
		{"SIZE", "abc", "invalid size"},
		{"SIZE", "2MB..1MB", "more than"},
		{"SIZE", "..", "expected a size"},
		{"SIZE", ">1MB", ""},
		{"SIZE", "<= 2 KB", ""},
		{"SIZE", "=0", ""},
		{"SIZE", "<0", "less than 0"},
		{"SIZE", ">abc", "invalid size"},
		{"MODIFIED", ">7d", ""},
		{"MODIFIED", "<=2026-01-01", ""},
		{"MODIFIED", "=7d", "needs a range"},
		{"MODIFIED", ">", "expected a date"},
		{"MODIFIED", "<2026-02-30", "invalid date"},
		{"MODIFIED", "7d..", ""},
		{"MODIFIED", "30d..7d", ""},
		{"MODIFIED", "7d..30d", "not before"},
		{"MODIFIED", "..2026-01-01", ""},
		{"MODIFIED", "2026-01-01..2026-02-01", ""},
		{"MODIFIED", "2026-01-01", ""},
		{"MODIFIED", "7d", "needs a range"},
		{"CREATED", "2026-13-01..", "invalid date"},
		{"ATTR", "+r-h", ""},
		{"ATTR", "+x", "unknown attribute"},
		{"ATTR", "r", "expected +x"},
		{"EXT", "jpg, .PNG", ""},
		{"EXT", "a/b", "invalid extension"},
		{"EXT", "jp*,htm?,*", ""},
		{"EXT", "*.tar.gz", "invalid extension"},
		{"SHOW", "files", ""},
		{"SHOW", "dirs", "expected all"},
		{"NAME", "re:(", "invalid regular"},
		{"COLOR", "red", "unknown filter"},
	} {
		var f AdvFilter
		err := f.Set(c.key, c.text)
		switch {
		case c.err == "" && err != nil:
			t.Errorf("%s=%s: %v", c.key, c.text, err)
		case c.err != "" && (err == nil || !strings.Contains(err.Error(), c.err)):
			t.Errorf("%s=%s: %v, want %q", c.key, c.text, err, c.err)
		case c.err != "" && !f.Empty():
			t.Errorf("%s=%s: filter changed on an error", c.key, c.text)
		}
	}

	f := mustFilter(t, "EXT", " jpg, *.PNG ", "SIZE", "1MB..", "SHOW", "all", "ATTR", "+r")
	want := [][2]string{{"SIZE", "1MB.."}, {"ATTR", "+r"}, {"EXT", "jpg,PNG"}}
	if !slices.Equal(f.Terms(), want) {
		t.Fatalf("terms %v", f.Terms())
	}
	g := mustFilter(t, "SIZE", "1MB..", "ATTR", "+r", "EXT", "jpg,PNG")
	if !f.Equal(g) {
		t.Fatal("round trip differs")
	}
	if err := f.Set("SIZE", ""); err != nil || f.Get("SIZE") != "" || f.Get("EXT") == "" {
		t.Fatalf("removing SIZE: %v %v", err, f.Terms())
	}
}

func TestAdvFilterKeep(t *testing.T) {
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.Local)
	fixNow(t, now)
	day := func(y int, m time.Month, d int) int64 { return time.Date(y, m, d, 10, 0, 0, 0, time.Local).Unix() }
	recent, old := now.Add(-2*24*time.Hour).Unix(), now.Add(-40*24*time.Hour).Unix()
	dir := vfs.Entry{Name: "folder", Attr: vfs.AttrDir, ModTime: old}
	es := []vfs.Entry{
		{Name: "big.jpg", Size: 5 << 20, ModTime: recent, Created: day(2026, 1, 15), Attr: vfs.AttrReadOnly},
		{Name: "small.txt", Size: 10, ModTime: old, Created: day(2026, 2, 1), Attr: vfs.AttrArchive},
		{Name: "noext", Size: 2 << 20, ModTime: recent, Attr: vfs.AttrHidden},
		{Name: "$R1.png", Size: 10, ModTime: recent, Ext: &vfs.EntryExt{Display: "photo.PNG"}},
	}
	keep := func(f AdvFilter) []string {
		out := []string{}
		for _, e := range append([]vfs.Entry{dir}, es...) {
			if f.keep(&e, now.Unix()) {
				out = append(out, e.DisplayName())
			}
		}
		return out
	}
	for _, c := range []struct {
		kv   []string
		want []string
	}{
		{nil, []string{"folder", "big.jpg", "small.txt", "noext", "photo.PNG"}},
		{[]string{"SIZE", "1MB.."}, []string{"folder", "big.jpg", "noext"}},
		{[]string{"SIZE", "..1KB"}, []string{"folder", "small.txt", "photo.PNG"}},
		{[]string{"SIZE", "10"}, []string{"folder", "small.txt", "photo.PNG"}},
		{[]string{"SIZE", ">10"}, []string{"folder", "big.jpg", "noext"}},
		{[]string{"SIZE", ">=10"}, []string{"folder", "big.jpg", "small.txt", "noext", "photo.PNG"}},
		{[]string{"SIZE", "<10"}, []string{"folder"}},
		{[]string{"SIZE", "<2MB"}, []string{"folder", "small.txt", "photo.PNG"}},
		{[]string{"SIZE", "<=2MB"}, []string{"folder", "small.txt", "noext", "photo.PNG"}},
		{[]string{"SIZE", "=2MB"}, []string{"folder", "noext"}},
		{[]string{"MODIFIED", ">7d"}, []string{"folder", "small.txt"}},
		{[]string{"MODIFIED", "<7d"}, []string{"folder", "big.jpg", "noext", "photo.PNG"}},
		{[]string{"CREATED", ">2026-01-15"}, []string{"folder", "small.txt"}},
		{[]string{"CREATED", ">=2026-01-15"}, []string{"folder", "big.jpg", "small.txt"}},
		{[]string{"CREATED", "<2026-02-01"}, []string{"folder", "big.jpg"}},
		{[]string{"CREATED", "<=2026-01-15"}, []string{"folder", "big.jpg"}},
		{[]string{"CREATED", "=2026-02-01"}, []string{"folder", "small.txt"}},
		{[]string{"MODIFIED", "7d.."}, []string{"folder", "big.jpg", "noext", "photo.PNG"}},
		{[]string{"MODIFIED", "..7d"}, []string{"folder", "small.txt"}},
		{[]string{"CREATED", "2026-01-15"}, []string{"folder", "big.jpg"}},
		{[]string{"CREATED", "..2026-01-31"}, []string{"folder", "big.jpg"}},
		{[]string{"CREATED", "2026-02-01.."}, []string{"folder", "small.txt"}},
		{[]string{"ATTR", "+r"}, []string{"folder", "big.jpg"}},
		{[]string{"ATTR", "-h-r"}, []string{"folder", "small.txt", "photo.PNG"}},
		{[]string{"EXT", "png,JPG"}, []string{"folder", "big.jpg", "photo.PNG"}},
		{[]string{"EXT", "J*"}, []string{"folder", "big.jpg"}},
		{[]string{"EXT", "?x?"}, []string{"folder", "small.txt"}},
		{[]string{"EXT", "*"}, []string{"folder", "big.jpg", "small.txt", "photo.PNG"}},
		{[]string{"EXT", "*.png, .txt"}, []string{"folder", "small.txt", "photo.PNG"}},
		{[]string{"NAME", "*o*"}, []string{"folder", "noext", "photo.PNG"}},
		{[]string{"SHOW", "files"}, []string{"big.jpg", "small.txt", "noext", "photo.PNG"}},
		{[]string{"SHOW", "folders"}, []string{"folder"}},
		{[]string{"SIZE", "1MB..", "MODIFIED", "7d..", "ATTR", "-h", "SHOW", "files"}, []string{"big.jpg"}},
	} {
		if got := keep(mustFilter(t, c.kv...)); !slices.Equal(got, c.want) {
			t.Errorf("%v: %v, want %v", c.kv, got, c.want)
		}
	}
	// Relative times count from the time the filter is applied.
	f := mustFilter(t, "MODIFIED", "7d..")
	e := es[0]
	if !f.keep(&e, now.Unix()) || f.keep(&e, now.Add(6*24*time.Hour).Unix()) {
		t.Fatal("7d.. does not move with now")
	}
}

// A file of exactly the age belongs to >= and <=, not to > and <.
func TestAdvFilterAgeBounds(t *testing.T) {
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.Local)
	fixNow(t, now)
	bound := now.Add(-7 * 24 * time.Hour).Unix()
	es := []vfs.Entry{
		{Name: "older", ModTime: bound - 1},
		{Name: "exact", ModTime: bound},
		{Name: "newer", ModTime: bound + 1},
	}
	for _, c := range []struct {
		text string
		want []string
	}{
		{">7d", []string{"older"}},
		{">=7d", []string{"older", "exact"}},
		{"<7d", []string{"newer"}},
		{"<=7d", []string{"exact", "newer"}},
		{"7d..", []string{"exact", "newer"}},
		{"..7d", []string{"older"}},
	} {
		f := mustFilter(t, "MODIFIED", c.text)
		got := []string{}
		for _, e := range es {
			if f.keep(&e, now.Unix()) {
				got = append(got, e.Name)
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.text, got, c.want)
		}
	}
}

func TestListerAdvFilter(t *testing.T) {
	es := files("a.go", "b.txt", "c.go")
	es = append(es, vfs.Entry{Name: "sub", Attr: vfs.AttrDir})
	l := newMemLister(es)
	l.SetShowSystem(true) // nothing else filters: the advanced filter alone makes it active
	l.SetFilter("a")
	l.SetAdvFilter(mustFilter(t, "EXT", "go"))
	// The quick filter hides folders too, the advanced one does not.
	if got := viewNames(l); !slices.Equal(got, []string{"a.go"}) || l.FilteredOut() != 3 {
		t.Fatalf("both filters: %v (%d out)", got, l.FilteredOut())
	}
	l.SetFilter("")
	if got := viewNames(l); !slices.Equal(got, []string{"sub", "a.go", "c.go"}) {
		t.Fatalf("advanced filter alone: %v", got)
	}
	l.SetAdvFilter(AdvFilter{})
	if l.Len() != 4 {
		t.Fatalf("without filter: %v", viewNames(l))
	}

	// Large listings are filtered in the background.
	var big []vfs.Entry
	for i := range syncFilterLimit + 10 {
		big = append(big, vfs.Entry{Name: fmt.Sprintf("f%06d.%s", i, []string{"go", "txt"}[i%2])})
	}
	l = newMemLister(big)
	l.SetAdvFilter(mustFilter(t, "EXT", "txt"))
	waitView(t, l)
	if l.Len() != (syncFilterLimit+10)/2 {
		t.Fatalf("background filter: %d", l.Len())
	}
}

// The advanced filter stays when the tab goes to another folder, the quick
// filter goes; a duplicated tab takes it along.
func TestAdvFilterNavigate(t *testing.T) {
	root := t.TempDir()
	mkdirs(t, root, "sub")
	for _, f := range []string{"a.go", "b.txt", filepath.Join("sub", "c.go"), filepath.Join("sub", "d.txt")} {
		if err := os.WriteFile(filepath.Join(root, f), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	h := newWS(t)
	l := h.w.AddTab(0, root, -1, true)
	h.settle(t)
	l.SetAdvFilter(mustFilter(t, "EXT", "go"))
	l.SetFilter("a")
	l.Navigate(filepath.Join(root, "sub"))
	h.settle(t)
	if got := viewNames(l); l.Filter != "" || !slices.Equal(got, []string{"c.go"}) {
		t.Fatalf("after navigating: quick %q, view %v", l.Filter, got)
	}
	d := h.w.DuplicateTab(0, h.w.Panes[0].Index(l))
	if !d.AdvFilter().Equal(l.AdvFilter()) {
		t.Fatalf("duplicate: %v", d.AdvFilter().Terms())
	}
}

// TestNamePatternStem: a NAME without wildcards also keeps a name whose
// part before the last dot matches; with wildcards or "re:" the whole
// name must match, and selection patterns are unchanged.
func TestNamePatternStem(t *testing.T) {
	names := []string{"claude", "claude.exe", "CLAUDE.EXE", "claude.tar.gz", "claude-code.exe", "my.claude.exe", ".claude", "claude1.exe"}
	keep := func(f AdvFilter) []string {
		out := []string{}
		for _, n := range names {
			e := vfs.Entry{Name: n}
			if f.keep(&e, 0) {
				out = append(out, n)
			}
		}
		return out
	}
	for _, c := range []struct {
		name string
		want []string
	}{
		{"claude", []string{"claude", "claude.exe", "CLAUDE.EXE"}},
		{"claude.tar", []string{"claude.tar.gz"}},
		{"claude*", []string{"claude", "claude.exe", "CLAUDE.EXE", "claude.tar.gz", "claude-code.exe", "claude1.exe"}},
		{"claude?", []string{}},
		{"re:^claude$", []string{"claude"}},
	} {
		if got := keep(mustFilter(t, "NAME", c.name)); !slices.Equal(got, c.want) {
			t.Errorf("NAME=%s: %v, want %v", c.name, got, c.want)
		}
	}
	p, err := ParsePattern("claude")
	if err != nil || p.Match("claude.exe") || !p.Match("claude") {
		t.Errorf("select pattern: %v %v", p.Match("claude.exe"), err)
	}
}

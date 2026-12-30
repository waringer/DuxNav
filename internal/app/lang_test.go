package app

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs"
)

// useLanguage makes tag the language of the interface until t ends.
func useLanguage(t *testing.T, tag string) {
	t.Helper()
	t.Cleanup(func() { i18n.Use(nil) })
	c, _, err := i18n.Load(tag, nil)
	if err != nil {
		t.Fatal(err)
	}
	i18n.Use(c)
}

func isPseudo(s string) bool { return strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") }

// TestFormatsTranslated: sizes, times and types in English and German.
func TestFormatsTranslated(t *testing.T) {
	now := time.Date(2026, 5, 20, 12, 0, 0, 0, time.UTC)
	texts := func() []string {
		out := []string{FormatSize(12), FormatSize(12_900_000), FormatSize(1536)}
		for _, days := range []int{0, -1, -2, -3} {
			out = append(out, FormatTimeAt(now.AddDate(0, 0, days).Unix(), now, true))
		}
		for _, e := range []vfs.Entry{{Name: "d", Attr: vfs.AttrDir}, {Name: "l", Attr: vfs.AttrDir | vfs.AttrLink}, {Name: "f"}, {Name: "a.pdf"}} {
			out = append(out, TypeName(&e))
		}
		return out
	}
	check := func(want ...string) {
		t.Helper()
		if got := texts(); !slices.Equal(got, want) {
			t.Errorf("got  %q\nwant %q", got, want)
		}
	}
	check("12 B", "12.3 MB", "1.5 KB", "Today 12:00", "Yesterday 12:00", "2 days ago 12:00", "17.05.2026 12:00",
		"File Folder", "Folder Link", "File", "PDF File")
	useLanguage(t, "de")
	check("12 B", "12,3 MB", "1,5 KB", "Heute 12:00", "Gestern 12:00", "Vorgestern 12:00", "17.05.2026 12:00",
		"Dateiordner", "Ordnerlink", "Datei", "PDF-Datei")
	useLanguage(t, i18n.PseudoTag)
	if got := FormatSize(1536); got != "1.5 KB" {
		t.Errorf("pseudo size %q", got)
	}
}

// TestGroupTitlesTranslated: every fixed title of a group is translated, its
// key is the same in all languages; names stay as they are.
func TestGroupTitlesTranslated(t *testing.T) {
	now := time.Now()
	file := func(name string, size int64, mod time.Time) vfs.Entry {
		return vfs.Entry{Name: name, Size: size, ModTime: mod.Unix()}
	}
	folder := vfs.Entry{Name: "d", Attr: vfs.AttrDir}
	drive := vfs.Entry{Name: `C:\`, Attr: vfs.AttrDir, Ext: &vfs.EntryExt{Kind: platform.Drive{Type: platform.DriveFixed}.TypeName()}}
	type tc struct {
		k    SortKey
		e    vfs.Entry
		key  string
		name bool // the title is a name
	}
	cases := []tc{
		{ByName, file("_", 0, now), "Other", false}, {ByName, file("1", 0, now), "0–9", true}, {ByName, file("b", 0, now), "B", true},
		{ByType, folder, "Folders", false}, {ByExt, folder, "Folders", false}, {BySize, folder, "Folders", false},
		{ByType, file("a", 0, now), "File", false}, {ByType, file("a.txt", 0, now), ".txt", false}, {ByType, drive, "Local Disk", false},
		{ByExt, file("a", 0, now), "No extension", false}, {ByExt, file("a.TXT", 0, now), "txt", true},
		{ByOrigin, file("a", 0, now), "Unknown location", false}, {ByFolder, file("a", 0, now), "Folder of the search", false},
		{ByOrigin, vfs.Entry{Name: "a", Ext: &vfs.EntryExt{Origin: `C:\x`}}, `C:\x`, true},
		{ByFS, drive, "Not ready", false},
	}
	for i, s := range sizeSteps {
		if e := file("a", min(s.max, 5<<30), now); sizeStep(e.Size) != i {
			t.Fatalf("size step %d", i)
		} else {
			cases = append(cases, tc{BySize, e, string(s.label), false})
		}
	}
	for _, days := range []int{1, 0, -1, -4000} {
		cases = append(cases, tc{ByModified, file("a", 0, now.AddDate(0, 0, days)), map[int]string{1: "Future", 0: "Today", -1: "Yesterday", -4000: "Older"}[days], false})
	}
	cases = append(cases, tc{ByModified, vfs.Entry{Name: "a"}, "No date", false})
	for _, lang := range []string{"en", i18n.PseudoTag} {
		useLanguage(t, lang)
		for _, c := range cases {
			key, label := groupTitle(&c.e, SortSpec{Group: GroupBy(c.k), dates: newDateSteps(now)})
			if key != c.key {
				t.Errorf("%s: key %q, want %q", lang, key, c.key)
			}
			if lang != "en" && isPseudo(label) == c.name {
				t.Errorf("group %q is titled %q", key, label)
			}
			if lang == "en" && label != c.key && key != ".txt" {
				t.Errorf("group %q is titled %q", key, label)
			}
		}
	}
	for _, m := range dateLabels {
		if !isPseudo(i18n.T(m)) {
			t.Errorf("%q", m)
		}
	}
}

// TestFoldSurvivesLanguage: a collapsed group stays so in another language,
// has the title of that, and opens again.
func TestFoldSurvivesLanguage(t *testing.T) {
	h := newHarness(t)
	h.l.Navigate(makeTree(t, 3))
	h.settle(t)
	l := h.l
	l.SetGroup(GroupBy(ByType))
	l.CollapseAll(true)
	titles := func() (out []string) {
		for _, g := range l.Groups() {
			if !g.Collapsed {
				t.Errorf("%q is open", g.Label)
			}
			out = append(out, g.Label)
		}
		return out
	}
	english := titles()
	useLanguage(t, i18n.PseudoTag)
	l.LanguageChanged()
	got := titles()
	if len(got) == 0 || len(got) != len(english) {
		t.Fatalf("groups %q, were %q", got, english)
	}
	for _, g := range got {
		if !isPseudo(g) {
			t.Errorf("title %q", g)
		}
	}
	l.recompute(true)
	titles()
	l.Collapse(l.Groups()[0].Key, false)
	if l.Groups()[0].Collapsed || l.Len() == 0 {
		t.Error("the group does not open")
	}

	first := func(what string, collapsed bool) {
		t.Helper()
		if got := l.Groups()[0].Collapsed; got != collapsed {
			t.Errorf("%s: collapsed %v", what, got)
		}
	}
	l.MoveCursor(0, false, false)
	l.CollapseAtCursor()
	first("at the cursor", true)
	if !l.CanReopen() {
		t.Error("cannot reopen")
	}
	l.Reopen()
	first("reopened", false)
	id := l.view[0]
	l.CollapseAtCursor()
	if !l.openGroup(id) {
		t.Error("the group of an entry does not open")
	}
}

// TestLocationNames: the path field takes the names of the places in
// English and in the language of the interface, and only these.
func TestLocationNames(t *testing.T) {
	base := t.TempDir()
	check := func(typed, want string) {
		t.Helper()
		if got, ok := Location(base, typed); !ok || got != want {
			t.Errorf("%q is %q %v, want %q", typed, got, ok, want)
		}
	}
	names := map[string]string{"This PC": ThisPC, "this pc": ThisPC, "Recycle Bin": RecycleBin, "recycle bin": RecycleBin}
	german := map[string]string{"Dieser PC": ThisPC, "dieser pc": ThisPC, "Papierkorb": RecycleBin, "papierkorb": RecycleBin}
	for n, want := range names {
		check(n, want)
	}
	for n := range german {
		check(n, filepath.Join(base, n))
	}
	if VirtualName(RecycleBin) != "Recycle Bin" {
		t.Errorf("English name %q", VirtualName(RecycleBin))
	}
	useLanguage(t, "de")
	for n, want := range names {
		check(n, want)
	}
	for n, want := range german {
		check(n, want)
	}
	check(`.`+string(filepath.Separator)+`Papierkorb`, filepath.Join(base, "Papierkorb"))
	f := &Favorites{Items: []Favorite{{Name: "This PC", Path: ThisPC}, {Name: "Mine", Path: RecycleBin}}}
	for i, want := range []string{filepath.Base(base), "Mine"} {
		if err := f.SetPath(i, []string{base, filepath.Dir(base)}[i]); err != nil || f.Items[i].Name != want {
			t.Errorf("favorite %d is named %q %v, want %q", i, f.Items[i].Name, err, want)
		}
	}
	if VirtualName(RecycleBin) != "Papierkorb" {
		t.Errorf("German name %q", VirtualName(RecycleBin))
	}
}

// TestFavoriteNamesTranslated: a new favorite of a place gets its name in
// the language of the interface; an old default name still counts as one.
func TestFavoriteNamesTranslated(t *testing.T) {
	useLanguage(t, "de")
	if a, b := FavoriteName(ThisPC), FavoriteName(RecycleBin); a != "Dieser PC" || b != "Papierkorb" {
		t.Errorf("names %q %q", a, b)
	}
	for _, c := range []struct {
		name, path string
		want       bool
	}{
		{"This PC", ThisPC, true}, {"Dieser PC", ThisPC, true}, {"Mine", ThisPC, false},
		{"Recycle Bin", RecycleBin, true}, {"Papierkorb", RecycleBin, true}, {"This PC", RecycleBin, false},
		{"This PC", filepath.Join(t.TempDir(), "x"), false},
	} {
		if got := isFavoriteName(c.name, c.path); got != c.want {
			t.Errorf("%q of %q: %v", c.name, c.path, got)
		}
	}
}

// TestTreeLanguage: the tree names its groups, folders, the recycle bin and
// drives without a name anew, and keeps the nodes with what they have.
func TestTreeLanguage(t *testing.T) {
	for _, place := range []string{BinUserFolders, BinThisPC} {
		t.Run(place, func(t *testing.T) {
			tr, wait, _ := knownTestTree(t, TreeSettings{RecycleBin: place})
			t.Cleanup(func() { i18n.Use(nil) })
			vol := tr.Group(GroupThisPC).Children[0].Path
			tr.drivesFor = func() []platform.Drive {
				return []platform.Drive{{Root: vol, Type: platform.DriveFixed, Ready: true}}
			}
			docs := tr.Group(GroupKnown).Children[1]
			tr.Expand(docs)
			wait("sub", func() bool { return docs.Loaded })
			sub, drive := docs.Children[0], tr.Group(GroupThisPC).Children[0]
			useLanguage(t, i18n.PseudoTag)
			tr.LanguageChanged()
			wait("this pc", func() bool { return !tr.Group(GroupThisPC).Loading })
			seen := 0
			for _, g := range tr.Groups {
				if !isPseudo(g.Label) {
					t.Errorf("group %q", g.Label)
				}
				for _, c := range g.Children {
					if seen++; !strings.HasPrefix(c.Label, "[") {
						t.Errorf("node %q", c.Label)
					}
				}
			}
			if seen < 6 {
				t.Errorf("only %d nodes", seen)
			}
			if n := tr.Group(GroupKnown).Children[1]; n != docs || !n.Expanded || n.Children[0] != sub {
				t.Error("the folder is another node")
			}
			if tr.Group(GroupThisPC).Children[0] != drive {
				t.Error("the drive is another node")
			}
		})
	}
	useLanguage(t, i18n.PseudoTag)
	for _, id := range []string{GroupFavorites, GroupKnown, GroupThisPC, GroupNetwork} {
		if !isPseudo(GroupLabel(id)) {
			t.Errorf("group %q is %q", id, GroupLabel(id))
		}
	}
	for _, id := range UserFolderIDs() {
		if !isPseudo(UserFolderLabel(id)) {
			t.Errorf("folder %q is %q", id, UserFolderLabel(id))
		}
	}
	useLanguage(t, "de") // tells the contexts apart
	for _, k := range platform.KnownFolders() {
		if i18n.T(k.Name) != UserFolderLabel(k.ID) {
			t.Errorf("%q is %q in the tree and %q in the settings", k.ID, i18n.T(k.Name), UserFolderLabel(k.ID))
		}
	}
}

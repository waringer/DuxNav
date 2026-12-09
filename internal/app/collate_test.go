package app

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"golang.org/x/text/language"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs"
)

func sortedBy(t language.Tag, names ...string) []string {
	c := newNameCollatorFor(t)
	ns := slices.Clone(names)
	slices.SortFunc(ns, func(a, b string) int { return compareByKey(a, b, c.key(a), c.key(b)) })
	return ns
}

func TestNameCollation(t *testing.T) {
	de, sv := language.German, language.Swedish
	cases := []struct {
		tag  language.Tag
		in   []string
		want []string
	}{
		// Numbers by value, zero included, also very long ones.
		{de, []string{"file10", "file2", "file1", "file0", "a1b", "a0b"}, []string{"a0b", "a1b", "file0", "file1", "file2", "file10"}},
		{de, []string{"x100000000000000000000", "x99999999999999999999", "x9"}, []string{"x9", "x99999999999999999999", "x100000000000000000000"}},
		// Case only decides between otherwise equal names, then fixed.
		{de, []string{"b", "B", "a", "A"}, []string{"A", "a", "B", "b"}},
		// German: umlauts next to their base letter.
		{de, []string{"zebra", "apfel", "Äpfel", "ärger", "bach"}, []string{"apfel", "Äpfel", "ärger", "bach", "zebra"}},
		// Swedish: ä after z.
		{sv, []string{"zebra", "apfel", "Äpfel", "bach"}, []string{"apfel", "bach", "zebra", "Äpfel"}},
		// The neutral order works without a language.
		{language.Und, []string{"é", "f", "e"}, []string{"e", "é", "f"}},
	}
	for _, c := range cases {
		if got := sortedBy(c.tag, c.in...); !slices.Equal(got, c.want) {
			t.Errorf("%v: %v, want %v", c.tag, got, c.want)
		}
	}
	// Leading zeros: same value, ordered by the names.
	if got := sortedBy(de, "file2", "file02", "file002"); !slices.Equal(got, []string{"file002", "file02", "file2"}) {
		t.Errorf("leading zeros: %v", got)
	}
	if CompareNames("a10", "a9") <= 0 || CompareNames("x", "x") != 0 {
		t.Error("CompareNames")
	}

	// Files: the name without extension first, then the extension;
	// folder names stay whole.
	es := []vfs.Entry{
		{Name: "001 - x.txt"}, {Name: "001.txt"}, {Name: "001 (2).txt"}, {Name: "001.jpg"},
		{Name: "001_b.txt"}, {Name: ".gitignore"}, {Name: "002.txt"},
		{Name: "d - x", Attr: vfs.AttrDir}, {Name: "d.x", Attr: vfs.AttrDir},
	}
	SortEntries(es, SortSpec{})
	var got []string
	for _, e := range es {
		got = append(got, e.Name)
	}
	want := []string{"d - x", "d.x", ".gitignore", "001.jpg", "001.txt", "001 - x.txt", "001 (2).txt", "001_b.txt", "002.txt"}
	if !slices.Equal(got, want) {
		t.Errorf("files %v, want %v", got, want)
	}

	// Sorting by name compares the name without extension, so a further
	// level decides between equal names; alone, the extension does.
	es = []vfs.Entry{{Name: "002.txt"}, {Name: "001.txt"}, {Name: "001.a"}, {Name: "HDEncode.txt"}}
	names := func() []string {
		var out []string
		for _, e := range es {
			out = append(out, e.Name)
		}
		return out
	}
	SortEntries(es, SortSpec{Key: ByName})
	if want := []string{"001.a", "001.txt", "002.txt", "HDEncode.txt"}; !slices.Equal(names(), want) {
		t.Errorf("by name: %v", names())
	}
	SortEntries(es, SortSpec{Key: ByName}.Added(ByType).Added(ByType))
	if want := []string{"001.txt", "001.a", "002.txt", "HDEncode.txt"}; !slices.Equal(names(), want) {
		t.Errorf("by name, type desc: %v", names())
	}
}

func BenchmarkSortNames100k(b *testing.B) {
	r := rand.New(rand.NewPCG(1, 2))
	es := make([]vfs.Entry, 100_000)
	for i := range es {
		es[i] = vfs.Entry{Name: fmt.Sprintf("Datei_%c%c_%d_Übung.txt", 'a'+r.IntN(26), 'A'+r.IntN(26), r.IntN(1_000_000))}
	}
	b.Run("keys", func(b *testing.B) {
		for b.Loop() {
			newNameCollator().keys(es)
		}
	})
	ks := newNameCollator().keys(es)
	b.Run("sort", func(b *testing.B) {
		ids := make([]int32, len(es))
		for b.Loop() {
			for i := range ids {
				ids[i] = int32(i)
			}
			sortIDs(ids, es, ks, SortSpec{})
		}
	})
	b.Run("natural", func(b *testing.B) {
		for b.Loop() {
			s := slices.Clone(es)
			slices.SortFunc(s, func(a, b vfs.Entry) int { return NaturalCompare(a.Name, b.Name) })
		}
	})
}

// TestSortLanguage: the sort language of the settings orders names from
// then on (also through CompareNames and the tree); "" is the language of
// the system, an unknown one is refused and changes nothing.
func TestSortLanguage(t *testing.T) {
	t.Cleanup(func() { SetSortLanguage("") })
	for _, s := range []string{"und", "de-u-co-phonebk", "sv", "zh-u-co-stroke"} {
		if _, err := ParseSortLanguage(s); err != nil {
			t.Errorf("%s: %v", s, err)
		}
	}
	for _, s := range []string{"xx", "en-", "qaa"} {
		if _, err := ParseSortLanguage(s); err == nil {
			t.Errorf("%s accepted", s)
		}
	}

	if err := SetSortLanguage("sv"); err != nil {
		t.Fatal(err)
	}
	if SortLanguage() != language.Swedish || CompareNames("äb", "zz") <= 0 {
		t.Fatalf("sv: %v %d", SortLanguage(), CompareNames("äb", "zz"))
	}
	if SetSortLanguage("xx") == nil || SortLanguage() != language.Swedish {
		t.Fatalf("xx: %v", SortLanguage())
	}
	if err := SetSortLanguage("de"); err != nil {
		t.Fatal(err)
	}
	if CompareNames("äb", "zz") >= 0 {
		t.Fatal("de: äb after zz")
	}
	if err := SetSortLanguage(""); err != nil {
		t.Fatal(err)
	}
	if SortLanguage() != SystemSortLanguage() {
		t.Fatalf("system: %v, want %v", SortLanguage(), SystemSortLanguage())
	}

	// The tree orders its loaded folders again.
	root := t.TempDir()
	mkdirs(t, root, "zz", "äb", "ab")
	SetSortLanguage("de")
	tr, wait := newTestTree(t, []string{GroupKnown}, []platform.KnownFolder{{Name: "Root", Path: root}})
	rootNode := tr.Node(1)
	wait("probe of root", func() bool { return rootNode.Sub == SubYes })
	tr.Expand(rootNode)
	wait("children", func() bool { return rootNode.Loaded })
	if got := labels(rootNode.Children); !slices.Equal(got, []string{"ab", "äb", "zz"}) {
		t.Fatalf("de: %v", got)
	}
	SetSortLanguage("sv")
	tr.Resort()
	if got := labels(rootNode.Children); !slices.Equal(got, []string{"ab", "zz", "äb"}) {
		t.Fatalf("sv: %v", got)
	}
	if tr.Node(4).Label != "äb" {
		t.Fatalf("row 4: %s", tr.Node(4).Label)
	}
}

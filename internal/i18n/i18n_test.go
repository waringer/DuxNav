package i18n

import (
	"fmt"
	"io"
	"io/fs"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/waringer/DuxNav/internal/i18n/po"
)

// files are files with translations: the plural rule of each, and entries.
func files(contents ...string) fstest.MapFS {
	m := fstest.MapFS{}
	for i := 0; i < len(contents); i += 3 {
		m[contents[i]] = &fstest.MapFile{Data: []byte(
			"msgid \"\"\nmsgstr \"Plural-Forms: " + contents[i+1] + "\\n\"\n" + contents[i+2])}
	}
	return m
}

const two = "nplurals=2; plural=(n != 1);"

// entry is an entry of a file.
func entry(id, str string) string {
	return "\nmsgid \"" + id + "\"\nmsgstr \"" + str + "\"\n"
}

// own are the files in m as those of the user.
func own(m fstest.MapFS) Files {
	fs := Files{}
	for name, f := range m {
		fs[strings.TrimSuffix(name, ".po")] = File{Name: name, Data: f.Data}
	}
	return fs
}

// use makes a language the active one for a test and returns its problems.
func use(t testing.TB, tag string, builtIn fs.FS, user fstest.MapFS) []string {
	t.Helper()
	return useFiles(t, tag, builtIn, own(user))
}

func useFiles(t testing.TB, tag string, builtIn fs.FS, user Files) []string {
	t.Helper()
	c, problems, err := load(tag, builtIn, user)
	if err != nil {
		t.Fatal(err)
	}
	Use(c)
	t.Cleanup(func() { Use(nil) })
	var texts []string
	for _, p := range problems {
		texts = append(texts, p.String())
	}
	return texts
}

func same(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%q, want %q", got, want)
	}
}

func TestEnglish(t *testing.T) {
	same(t, T("Open 100%"), "Open 100%")
	same(t, T("verb\x04Open"), "Open")
	same(t, C("verb", "Open"), "Open")
	same(t, Tf("noun\x04%s of %d", "a", 2), "a of 2")
	for n, want := range map[int]string{0: "0 items", 1: "1 item", -1: "-1 item", 2: "2 items"} {
		same(t, N(n, "ctx\x04%d item", "%d items", n), want)
	}
}

func TestGerman(t *testing.T) {
	p := use(t, "de", files("de.po", two, entry("Open", "Offen")+
		"msgctxt \"verb\""+entry("Open", "Öffnen")+
		entry("%s of %q", "„%[2]s“ mit %[1]s")+
		"\nmsgid \"%d item\"\nmsgid_plural \"%d items\"\nmsgstr[0] \"%d Eintrag\"\nmsgstr[1] \"%d Einträge\"\n"+
		"\nmsgctxt \"tab\"\nmsgid \"%d item\"\nmsgid_plural \"%d items\"\nmsgstr[0] \"%d Reiter\"\nmsgstr[1] \"%d Reiter\"\n"), nil)
	if p != nil {
		t.Error(p)
	}
	same(t, T("Open"), "Offen")
	same(t, T("verb\x04Open"), "Öffnen")
	same(t, C("verb", "Open"), "Öffnen")
	same(t, C("other", "Open"), "Open")
	same(t, T("Close"), "Close")
	same(t, Tf("%s of %q", "a", "b"), "„b“ mit a")
	same(t, N(1, "%d item", "%d items", 1), "1 Eintrag")
	same(t, N(0, "%d item", "%d items", 0), "0 Einträge")
	same(t, N(2, "tab\x04%d item", "%d items", 2), "2 Reiter")
	// Other plural forms are another text, and so is one without any.
	same(t, N(2, "%d item", "%d entries", 2), "2 entries")
	same(t, T("%d item"), "%d item")
}

// TestFallback: pt-BR takes what it lacks from pt, each text with the rule
// of its own file; the files of the user go first for the same language.
func TestFallback(t *testing.T) {
	plural := func(one, other string) string {
		return "\nmsgid \"%d " + one + "\"\nmsgid_plural \"%d " + one + "s\"\nmsgstr[0] \"%d " + other + "\"\nmsgstr[1] \"%d " + other + "s\"\n"
	}
	builtIn := files(
		"pt.po", two, entry("a", "pt")+entry("b", "pt")+entry("c", "pt")+entry("d", "pt")+plural("file", "ficheiro"),
		"pt-BR.po", "nplurals=2; plural=n > 1;", entry("c", "br")+entry("d", "br")+plural("tab", "aba"))
	user := files(
		"pt.po", two, entry("b", "user pt")+entry("c", "user pt")+entry("d", "user pt"),
		"pt-BR.po", two, entry("d", "user br"))
	for _, tag := range []string{"pt-BR", "pt_br"} {
		if p := use(t, tag, builtIn, user); p != nil {
			t.Error(p)
		}
		same(t, T("a")+", "+T("b")+", "+T("c")+", "+T("d")+", "+T("e"), "pt, user pt, br, user br, e")
		same(t, N(0, "%d file", "%d files", 0), "0 ficheiros")
		same(t, N(0, "%d tab", "%d tabs", 0), "0 aba")
	}
	use(t, "pt", builtIn, nil)
	same(t, T("d"), "pt")
	use(t, "zh-TW", files("zh.po", two, entry("a", "zh"), "zh-Hant.po", two, entry("b", "hant")), nil)
	same(t, T("a")+T("b"), "ahant") // zh is written in other characters
}

// TestProblems: a mistake costs one text or one file, not more.
func TestProblems(t *testing.T) {
	user := files(
		"de.po", two, entry("good", "gut")+
			entry("%d files", "%s Dateien")+
			"\n#, fuzzy"+entry("fuzzy", "ungeprüft")+
			entry("empty", "")+
			"\n#~ msgid \"old\"\n#~ msgstr \"alt\"\n"+
			"\n#, no-go-format"+entry("50%off", "50%Rabatt")+
			entry("60%off", "60%Rabatt")+
			"\nmsgid \"%d tab\"\nmsgid_plural \"%d tabs\"\nmsgstr[0] \"%d Tab\"\n"+
			"\nmsgid \"%d row\"\nmsgid_plural \"%d rows\"\nmsgstr[0] \"%d Zeile\"\nmsgstr[1] \"\"\n"+
			"\nmsgid \"%d job\"\nmsgid_plural \"%d jobs\"\nmsgstr[0] \"ein Job\"\nmsgstr[1] \"%d Jobs\"\n"+
			"\nmsgid \"%d pane\"\nmsgid_plural \"%d panes\"\nmsgstr[0] \"\"\nmsgstr[1] \"\"\n",
		"de-AT.po", two, "msgid \"broken",
		"de-CH.po", "nplurals=2; plural=n;", entry("good", "guet"))
	user["de.po"].Data = append(user["de.po"].Data,
		"\nmsgid \"One hit\"\nmsgid_plural \"%d hits\"\nmsgstr[0] \"%d Treffer\"\nmsgstr[1] \"%d Treffer\"\n"...)
	builtIn := files("de.po", two, entry("%d files", "%d Dateien")+entry("fuzzy", "geprüft"))
	german := []string{
		`de.po:7: "%d files": the placeholder of argument 1 is %s, not %d`,
		`de.po:21: "50%off": the placeholder of argument 1 is %R, not %o`, // the flag does not help
		`de.po:24: "60%off": the placeholder of argument 1 is %R, not %o`,
		`de.po:27: "%d tab": 1 plural forms instead of 2`,
		`de.po:31: "%d row": the plural form 1 is missing`,
		`de.po:36: "%d job": the placeholder %d of argument 1 is missing`,
	}
	for tag, want := range map[string][]string{
		"de":    german,
		"de-AT": append(german[:6:6], `de-AT.po:3: string without an end`),
		"de-CH": append(german[:6:6], `de-CH.po:1: Plural-Forms: no form for 2`),
	} {
		if got := use(t, tag, builtIn, user); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %s\nwant %s", tag, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		same(t, T("good"), "gut")
		same(t, Tf("%d files", 3), "3 Dateien") // of the built-in file
		same(t, T("fuzzy"), "geprüft")
		same(t, T("empty")+T("old"), "emptyold")
		same(t, T("50%off"), "50%off")
		same(t, T("60%off"), "60%off")
		same(t, N(1, "One hit", "%d hits", 1), "1 Treffer")
		same(t, N(1, "%d tab", "%d tabs", 1)+N(2, "%d row", "%d rows", 2)+N(1, "%d job", "%d jobs", 1)+N(2, "%d pane", "%d panes", 2),
			"1 tab2 rows1 job2 panes")
	}
}

// endless is a file without an end that counts what is read of it.
type endless struct {
	fs.FS
	read *int
}
type endlessFile struct{ endless }

func (e endless) Open(string) (fs.File, error)         { return endlessFile{e}, nil }
func (endlessFile) Stat() (fs.FileInfo, error)         { return nil, fs.ErrInvalid }
func (endlessFile) Close() error                       { return nil }
func (f endlessFile) Read(p []byte) (n int, err error) { *f.read += len(p); return len(p), nil }

func TestLoadFiles(t *testing.T) {
	read := 0
	if p := use(t, "de", endless{read: &read}, nil); len(p) != 1 || !strings.Contains(p[0], "larger") || !strings.HasPrefix(p[0], "built-in de.po:") {
		t.Error(p)
	}
	if read > 2*po.MaxSize {
		t.Errorf("%d bytes read", read)
	}
	if p := useFiles(t, "de", files("de.po", two, entry("a", "b")), Files{"de": {Name: "de.po", Err: fs.ErrPermission}}); len(p) != 1 || p[0] != "de.po: permission denied" {
		t.Error(p)
	}
	same(t, T("a"), "b")

	for _, tag := range []string{"", "und", "not a tag", "fr", "../de"} {
		if c, _, err := load(tag, files("de.po", two, ""), Files{}); err == nil || c != nil {
			t.Errorf("%q: %v, %v", tag, c, err)
		}
	}
	for _, tag := range []string{"en", "en-GB"} {
		if c, p, err := load(tag, files("de.po", two, ""), Files{}); c != nil || p != nil || err != nil {
			t.Errorf("%s: %v, %v, %v", tag, c, p, err)
		}
	}
	use(t, "en-GB", files(), files("en.po", two, entry("Color", "Colour")))
	same(t, T("Color"), "Colour")
}

// TestLanguages: English first, then every file of DuxNav.
func TestLanguages(t *testing.T) {
	names, err := fs.Glob(embedded, "lang/*.po")
	if err != nil {
		t.Fatal(err)
	}
	got := Languages()
	if len(got) != len(names)+1 || got[0] != English || !slices.Contains(got, "de") {
		t.Fatalf("%q for %q", got, names)
	}
}

// TestMatch: the first language with translations counts, also by its
// general one; English is one of them.
func TestMatch(t *testing.T) {
	for _, c := range []struct {
		prefs string
		want  string
	}{
		{"", English},
		{"de", "de"},
		{"de-DE", "de"},
		{"de-AT en-US", "de"},
		{"en-US de-DE", English},
		{"fr-FR de-DE", "de"},
		{"fr-FR", English},
		{"fr-FR en-GB de", English},
		{"und not_a_tag! DE", "de"},
		{PseudoTag + " de", "de"},
	} {
		if got := Match(strings.Fields(c.prefs), nil); got != c.want {
			t.Errorf("%q: %q, want %q", c.prefs, got, c.want)
		}
	}
	user := Files{"fr": {}, "de-AT": {}, "en-GB": {}}
	for prefs, want := range map[string]string{"fr-CA de": "fr", "de-AT": "de-AT", "de-DE fr": "de", "en-GB": "en-GB", "sv en-US fr": English} {
		if got := Match(strings.Fields(prefs), user); got != want {
			t.Errorf("own files, %q: %q, want %q", prefs, got, want)
		}
	}
}

// BenchmarkLoad reads a file about as large as that of all of DuxNav.
func BenchmarkLoad(b *testing.B) {
	var s strings.Builder
	s.WriteString("msgid \"\"\nmsgstr \"Plural-Forms: nplurals=2; plural=(n != 1);\\n\"\n")
	for i := range 1400 {
		fmt.Fprintf(&s, "\n#: internal/ui/menus.go\n#, go-format\nmsgid \"Text %d of %%s, as long as a sentence of a help\"\nmsgstr \"Text %d von %%s, so lang wie ein Satz einer Hilfe\"\n", i, i)
	}
	fsys := fstest.MapFS{"de.po": {Data: []byte(s.String())}}
	for b.Loop() {
		if c, problems, err := load("de", fsys, nil); len(c.texts) != 1400 || problems != nil || err != nil {
			b.Fatal(len(c.texts), problems, err)
		}
	}
}

// TestEmbedded: the files of DuxNav have no mistakes.
func TestEmbedded(t *testing.T) {
	names, err := fs.Glob(embedded, "lang/*.po")
	if err != nil || len(names) == 0 {
		t.Fatal(names, err)
	}
	for _, name := range names {
		tag := strings.TrimSuffix(strings.TrimPrefix(name, "lang/"), ".po")
		c, problems, err := Load(tag, nil)
		if c == nil || problems != nil || err != nil {
			t.Errorf("%s: %v, %v, %v", tag, c, problems, err)
		}
		f, err := embedded.Open(name)
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		if file, err := po.Parse(data); err != nil || file.Field("Language") != tag {
			t.Errorf("%s: language %q, %v", name, file.Field("Language"), err)
		}
	}
}

func TestCheckFormat(t *testing.T) {
	for _, c := range []struct{ text, translated, err string }{
		{"no format", "kein Format", ""},
		{"%s of %d", "%[2]d mit %[1]s", ""},
		{"%s of %d", "%d mit %s", "argument 1 is %d, not %s"},
		{"%s of %d", "%s", "%d of argument 2 is missing"},
		{"%s", "%s und %s", "has no argument 2"},
		{"%s", "%[1]s und %[1]s", ""},
		{"%s", "%[1]s und %[1]q", "argument 1 is %q, not %s"},
		{"%q", "„%s“", ""},
		{"%q", "%v", "is %v, not %q"},
		{"%[1]s %[1]q", "%s", ""},
		{"%5.1f%%", "%.2f %%", ""},
		{"%d%%", "%d %", "wrong"},
		{"%d", "%[1", "wrong"},
		{"%d", "%d 5%, so", "wrong"},
		{"no format", "%s", "has no argument 1"},
		{"%d", "%[0]d", "wrong"},
		{"%d", "%[x]d", "wrong"},
		{"%d", "%[99999999999999999999]d", "wrong"},
		{"%*d", "%[1]*[2]d", ""},
		{"%*d", "%d %d", "argument 1 is %d, not %*"},
		{"%.*f", "%.[1]*[2]f", ""},
		{"100%", "100 %", ""},
		{"100% (all)", "%s", ""},
		{"50% off", "50 % Rabatt", ""},
		{"%d% off", "%d % Rabatt", "is %R, not %o"},
		{"%d%% done", "%d % fertig", "has no argument 2"},
		{"%06d", "%d", ""},
		{"%d", "%99d", ""},
		{"%s", "%1000000s", "%1000000s is too wide"},
		{"%s", "%-100s", "too wide"},
		{"%.1f", "%.100f", "too wide"},
		{"%s", "%.0s", "%.0s has a precision"},
		{"%s of %.1f", "%.1[1]s von %.1[2]f", "%.1[1]s has a precision"},
		{"%[1]s %.1[2]f", "%.2[2]f %[1]s", ""},
		{"%d%%", "%d %100%", "too wide"},
	} {
		err := CheckFormat(c.text, c.translated)
		if c.err == "" && err != nil || c.err != "" && (err == nil || !strings.Contains(err.Error(), c.err)) {
			t.Errorf("%q, %q: %v, want %q", c.text, c.translated, err, c.err)
		}
	}
}

func TestPseudo(t *testing.T) {
	use(t, PseudoTag, nil, nil)
	same(t, T("Copy"), "[Çöpý··]")
	same(t, T("verb\x04Open"), "[Öpéñ··]")
	same(t, T(""), "")
	same(t, T("Line\none\n"), "[Lîñé\nöñé····]\n")
	same(t, T("100%"), "[100%··]")
	same(t, Tf("%[2]s in %[1]q", "some", "nice"), `[nice îñ "some"··]`)
	same(t, Tf("%d%% done", 5), "[5% döñé··]")
	same(t, N(1, "%d item", "%d items", 1), "[1 îtém··]")
	same(t, N(2, "ctx\x04%d item", "%d items", 2), "[2 îtémš···]")
	long := strings.Repeat("word ", 20)
	if got := len([]rune(T(Msg(long)))); got < 135 || got > 145 {
		t.Errorf("%d characters for 100", got)
	}
}

// TestSwitch changes the language while others read; with -race.
func TestSwitch(t *testing.T) {
	c, _, err := load("de", files("de.po", two, entry("Open", "Offen")), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { Use(nil) })
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 5000 {
				if s := T("Open"); s != "Open" && s != "Offen" {
					t.Errorf("%q", s)
					return
				}
				_ = N(2, "%d item", "%d items", 2)
			}
		})
	}
	for i := range 5000 {
		if i%2 == 0 {
			Use(c)
		} else {
			Use(nil)
		}
	}
	wg.Wait()
}

// TestNoAllocs: T runs for each text in each frame.
func TestNoAllocs(t *testing.T) {
	check := func(name string) {
		if n := testing.AllocsPerRun(100, func() { _ = T("verb\x04Open") + C("verb", "Open")[:0] }); n > 0 {
			t.Errorf("%s: %v allocations", name, n)
		}
	}
	check("English")
	use(t, "de", files("de.po", two, "msgctxt \"verb\""+entry("Open", "Öffnen")), nil)
	check("German")
}

func BenchmarkT(b *testing.B) {
	run := func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			T("Open the folder of the entry")
		}
	}
	b.Run("English", run)
	use(b, "de", files("de.po", two, entry("Open the folder of the entry", "Ordner des Eintrags öffnen")), nil)
	b.Run("German", run)
}

// TestTextToShow: a translation with a control character or a very long one is
// left out, as is one with a placeholder that the flag would have hidden.
func TestTextToShow(t *testing.T) {
	long := strings.Repeat("ä", maxText)
	user := files("de.po", two,
		entry("title", `Dieser\000 PC`)+entry("bell", `a\a`)+entry("c1", `a\302\205`)+entry("cr", `a\r\nb`)+
			entry("lines", `a\n\tb`)+entry("long", long)+entry("longer", long+"ä")+
			"\n#, no-go-format"+entry("%s", "%1000000s"))
	want := []string{
		`de.po:4: "title": the control character U+0000 is not allowed`,
		`de.po:7: "bell": the control character U+0007 is not allowed`,
		`de.po:10: "c1": the control character U+0085 is not allowed`,
		`de.po:13: "cr": the control character U+000D is not allowed`,
		`de.po:22: "longer": 10001 characters, more than 10000`,
		`de.po:26: "%s": the placeholder %1000000s is too wide`,
	}
	if got := use(t, "de", files(), user); !reflect.DeepEqual(got, want) {
		t.Errorf("%s\nwant %s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	same(t, T("title")+T("bell")+T("cr"), "titlebellcr")
	same(t, T("lines"), "a\n\tb")
	same(t, T("long"), long)
}

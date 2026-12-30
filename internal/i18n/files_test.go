package i18n

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/waringer/DuxNav/internal/i18n/po"
)

// TestReadFiles: the names say the language, as BCP 47 or with _; what is
// none or comes twice is left out with the reason.
func TestReadFiles(t *testing.T) {
	dir := t.TempDir()
	for name, data := range map[string]string{
		"fr.po": "f", "pt_BR.po": "p", "SV.PO": "s", "zh-Hant.po": "z", "de-AT.po": "1", "de_AT.po": "2",
		"x-pseudo.po": "", "und.po": "", "my words.po": "", "fr.temp.po": "", ".po": "",
		"duxnav.pot": "", "fr.mo": "", "notes.txt": "",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "it.po"), 0o755); err != nil {
		t.Fatal(err)
	}
	files, skipped, err := ReadFiles(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := files.Tags(); !slices.Equal(got, []string{"de-AT", "fr", "pt-BR", "sv", "zh-Hant"}) {
		t.Errorf("languages %q", got)
	}
	if f := files["pt-BR"]; f.Name != "pt_BR.po" || string(f.Data) != "p" || f.Err != nil {
		t.Errorf("pt-BR %+v", f)
	}
	if f := files["de-AT"]; string(f.Data) != "1" {
		t.Errorf("de-AT %+v", f)
	}
	var names []string
	for _, p := range skipped {
		names = append(names, p.File)
	}
	slices.Sort(names)
	if want := []string{".po", "de_AT.po", "fr.temp.po", "my words.po", "und.po", "x-pseudo.po"}; !slices.Equal(names, want) {
		t.Errorf("left out %q, want %q", names, want)
	}
	if _, _, err := ReadFiles(filepath.Join(dir, "none")); err == nil {
		t.Error("no error without the folder")
	}
}

// TestReadLarge: of a file that is too large only the start is read.
func TestReadLarge(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "fr.po")
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, 3*po.MaxSize); err != nil {
		t.Fatal(err)
	}
	files, _, err := ReadFiles(dir)
	if err != nil || len(files["fr"].Data) != po.MaxSize+1 {
		t.Fatalf("%d bytes, %v", len(files["fr"].Data), err)
	}
	if p := files.Problems(); len(p) != 1 || !p[0].Whole || !strings.Contains(p[0].Text, "larger") {
		t.Errorf("problems %v", p)
	}
}

func TestFilesSame(t *testing.T) {
	a := Files{"pt": {Name: "pt.po", Data: []byte("1")}, "fr": {Name: "fr.po", Data: []byte("1")}}
	b := Files{"pt": {Name: "pt.po", Data: []byte("2")}, "fr": {Name: "fr.po", Data: []byte("1")}}
	if a.Equal(b) || !a.Equal(a) || a.Equal(nil) || !Files(nil).Equal(Files{}) {
		t.Error("Equal is wrong")
	}
	if a.SameFor(b, "pt-BR") || !a.SameFor(b, "fr") || !a.SameFor(b, "de") || a.SameFor(nil, "fr") {
		t.Error("SameFor is wrong")
	}
	if a.Equal(Files{"pt": a["pt"], "fr": {Name: "fr.po", Data: []byte("1"), Err: fs.ErrPermission}}) {
		t.Error("an error is no difference")
	}
}

// TestProblemWhole: a mistake in the form costs the file, one in a text not.
func TestProblemWhole(t *testing.T) {
	fs := own(files("fr.po", two, entry("%d files", "%s"), "sv.po", two, "msgid \"broken"))
	p := fs.Problems()
	if len(p) != 2 || p[0].Whole || !p[1].Whole {
		t.Errorf("%+v", p)
	}
}

// TestTemplate: all texts of the built-in file, none translated, and Poedit's
// result of it can be loaded.
func TestTemplate(t *testing.T) {
	data, err := Template()
	if err != nil {
		t.Fatal(err)
	}
	f, err := po.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	de, err := embedded.ReadFile("lang/de.po")
	if err != nil {
		t.Fatal(err)
	}
	g, err := po.Parse(de)
	if err != nil {
		t.Fatal(err)
	}
	texts := func(f *po.File) (ks []key) {
		for _, e := range f.Entries {
			if !e.Obsolete {
				ks = append(ks, key{e.Context, e.ID, e.Plural})
			}
		}
		return ks
	}
	if got, want := texts(f), texts(g); len(want) < 1000 || !slices.Equal(got, want) {
		t.Errorf("%d texts, want %d", len(got), len(want))
	}
	for _, e := range f.Entries {
		if e.Obsolete || strings.Join(e.Str, "") != "" || (len(e.Str) == 2) != (e.Plural != "") {
			t.Errorf("%q: %q", e.ID, e.Str)
		}
	}
	if f.Field("Language") != "" || strings.Contains(string(data), "German") {
		t.Error("the header is that of German")
	}
}

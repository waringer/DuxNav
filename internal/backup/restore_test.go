package backup

import (
	"archive/zip"
	"bytes"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/waringer/DuxNav/internal/config"
)

var names = Names{Files: []string{"a.json", "b.json", "c.json"}, Session: "session.json", Themes: "themes", Langs: "lang"}

const okManifest = `{"format": 1, "version": "v1"}`

type entry struct{ name, data string }

// zipOf makes a ZIP file of es, uncompressed, so that its data can be found.
func zipOf(t *testing.T, es ...entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, e := range es {
		w, err := z.CreateHeader(&zip.FileHeader{Name: e.name, Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(e.data))
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// tree returns the files below dir by name with /.
func tree(t *testing.T, dir string) map[string]string {
	t.Helper()
	got := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		rel, _ := filepath.Rel(dir, p)
		got[filepath.ToSlash(rel)] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// TestRoundTrip: what Build saves, Read and Apply put back byte for byte;
// files the backup lacks and foreign ones in the themes stay.
func TestRoundTrip(t *testing.T) {
	dir := t.TempDir()
	saved := map[string]string{"a.json": "{\r\n // x\r\n}", "b.json": "", "themes/mine/theme.json": "{}", "themes/mine/i/a.svg": "<svg/>", "lang/fr.po": "x"}
	put(t, dir, saved)
	data, err := Build(Source{Dir: dir, Files: names.Files, Themes: "themes", Langs: "lang", Extra: map[string][]byte{"session.json": []byte("s")}}, Manifest{Version: "v1", Created: at})
	if err != nil {
		t.Fatal(err)
	}
	c, err := Read(data, names)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Manifest.Absent) != 0 || c.Manifest.Version != "v1" || !c.Manifest.Created.Equal(at) || len(c.Unknown) != 0 {
		t.Errorf("manifest %+v, unknown %v", c.Manifest, c.Unknown)
	}
	to := t.TempDir()
	put(t, to, map[string]string{"a.json": "new", "c.json": "stays", "themes/mine/theme.json": "new", "themes/mine/notes.txt": "mine", "lang/fr.po": "new", "lang/sv.po": "stays"})
	if err := Apply(to, c.Files, c.Manifest.Absent); err != nil {
		t.Fatal(err)
	}
	want := maps.Clone(saved)
	want["session.json"], want["c.json"], want["themes/mine/notes.txt"], want["lang/sv.po"] = "s", "stays", "mine", "stays"
	if got := tree(t, to); !maps.Equal(got, want) {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

// TestAbsent: a backup with NoteAbsent takes files away again that did not
// exist; names that are no configuration file or are in the backup do not
// count.
func TestAbsent(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, map[string]string{"a.json": "1"})
	data, err := Build(Source{Dir: dir, Files: names.Files, NoteAbsent: true}, Manifest{Created: at})
	if err != nil {
		t.Fatal(err)
	}
	c, err := Read(data, names)
	if err != nil || !slices.Equal(c.Manifest.Absent, []string{"b.json", "c.json"}) {
		t.Fatalf("absent %v, %v", c, err)
	}
	put(t, dir, map[string]string{"a.json": "2", "b.json": "2"})
	if err := Apply(dir, c.Files, c.Manifest.Absent); err != nil {
		t.Fatal(err)
	}
	if got := tree(t, dir); !maps.Equal(got, map[string]string{"a.json": "1"}) {
		t.Errorf("got %q", got)
	}
	c, err = Read(zipOf(t, entry{ManifestFile, `{"format": 1, "absent": ["../x", "duxnav.log", "session.json", "a.json", "b.json"]}`}, entry{"a.json", "1"}), names)
	if err != nil || !slices.Equal(c.Manifest.Absent, []string{"b.json"}) {
		t.Errorf("absent %v, %v", c, err)
	}
}

// TestReadRejects: what is no whole backup, or has names that could lead
// elsewhere, is refused with the reason.
func TestReadRejects(t *testing.T) {
	m := entry{ManifestFile, okManifest}
	good := zipOf(t, m, entry{"a.json", "content"})
	if _, err := Read(good, names); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		data []byte
		want string
	}{
		"cut off":     {good[:len(good)-30], "no complete ZIP"},
		"no zip":      {[]byte("hello"), "no complete ZIP"},
		"damaged":     {bytes.Replace(good, []byte("content"), []byte("c0ntent"), 1), "damaged"},
		"no manifest": {zipOf(t, entry{"a.json", "1"}), "is missing"},
		"no format":   {zipOf(t, entry{ManifestFile, `{}`}), "has no format"},
		"manifest":    {zipOf(t, entry{ManifestFile, `{`}), "cannot be read"},
		"newer":       {zipOf(t, entry{ManifestFile, `{"format": 2, "version": 7}`}), "newer version"},
		"twice":       {zipOf(t, m, entry{"themes/a/x.svg", "1"}, entry{"themes/A/X.svg", "2"}), "twice"},
	} {
		if _, err := Read(c.data, names); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
	for _, n := range []string{"../a.json", "themes/../../x.svg", "/a.json", "C:x.svg", "themes/a:b/x.svg", `themes\a\x.svg`,
		"themes/NUL/theme.json", "themes/com1.x/x.svg", "themes/LPT² .a/x.svg", "themes/a./x.svg", "themes/a /x.svg", "themes//x.svg", "themes/a/\x01.svg", "../"} {
		if _, err := Read(zipOf(t, m, entry{n, ""}), names); err == nil || !strings.Contains(err.Error(), "not allowed") {
			t.Errorf("%q: %v", n, err)
		}
	}
}

// TestReadUnknown: files without a use are listed, not taken; folders are
// passed over.
func TestReadUnknown(t *testing.T) {
	c, err := Read(zipOf(t, entry{ManifestFile, okManifest}, entry{"z.json", "1"}, entry{"themes/", ""}, entry{"themes/x.svg", "1"},
		entry{"themes/a/readme.txt", "1"}, entry{"themes/a/b/theme.json", "1"}, entry{"themes/a/b/x.SVG", "1"}, entry{"themes/com10/theme.json", "1"},
		entry{"lang/", ""}, entry{"lang/fr.po", "1"}, entry{"lang/duxnav.pot", "1"}, entry{"lang/a/fr.po", "1"}, entry{"fr.po", "1"}), names)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"fr.po", "lang/a/fr.po", "lang/duxnav.pot", "themes/a/b/theme.json", "themes/a/readme.txt", "themes/x.svg", "z.json"}; !slices.Equal(c.Unknown, want) {
		t.Errorf("unknown %q", c.Unknown)
	}
	if got := slices.Sorted(maps.Keys(c.Files)); !slices.Equal(got, []string{"lang/fr.po", "themes/a/b/x.SVG", "themes/com10/theme.json"}) {
		t.Errorf("files %q", got)
	}
}

// TestReadLimits: the sizes are counted while unpacking.
func TestReadLimits(t *testing.T) {
	f, a, n := maxFile, maxTotal, maxEntries
	t.Cleanup(func() { maxFile, maxTotal, maxEntries = f, a, n })
	ten := strings.Repeat("x", 100)
	data := zipOf(t, entry{ManifestFile, okManifest}, entry{"a.json", ten}, entry{"b.json", ten})
	maxFile = 100
	if _, err := Read(data, names); err != nil {
		t.Fatal(err)
	}
	maxFile = 99
	if _, err := Read(data, names); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Errorf("one file: %v", err)
	}
	maxFile, maxTotal = 100, 200
	if _, err := Read(data, names); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Errorf("in all: %v", err)
	}
	path := filepath.Join(t.TempDir(), "x.zip")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadZip(path); err == nil || !strings.Contains(err.Error(), "larger than") {
		t.Errorf("the ZIP file: %v", err)
	}
	maxTotal, maxEntries = a, 2
	if _, err := Read(data, names); err == nil || !strings.Contains(err.Error(), "more than 2 files") {
		t.Errorf("entries: %v", err)
	}
}

// TestApplyFails: an error half way puts all back, also files that were not
// there; one before the first write changes nothing.
func TestApplyFails(t *testing.T) {
	old := writeFile
	t.Cleanup(func() { writeFile = old })
	dir := t.TempDir()
	was := map[string]string{"a.json": "a", "c.json": "c", "z.json": "z"}
	put(t, dir, was)
	locked := errors.New("locked")
	writeFile = func(path string, data []byte) error {
		if filepath.Base(path) == "z.json" {
			return locked
		}
		return config.WriteFile(path, data)
	}
	files := map[string][]byte{"a.json": []byte("1"), "b.json": []byte("1"), "z.json": []byte("1")}
	err := Apply(dir, files, []string{"c.json"})
	if !errors.Is(err, locked) || !strings.Contains(err.Error(), "z.json cannot be replaced") || strings.Contains(err.Error(), "put back") {
		t.Errorf("error %v", err)
	}
	if got := tree(t, dir); !maps.Equal(got, was) {
		t.Errorf("got %q", got)
	}

	// A folder in place of a file, met after the removal of c.json.
	writeFile = old
	if err := os.MkdirAll(filepath.Join(dir, "d.json", "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := Apply(dir, map[string][]byte{"a.json": []byte("1")}, []string{"c.json", "d.json"}); err == nil || !strings.Contains(err.Error(), "d.json cannot be read") {
		t.Errorf("error %v", err)
	}
	if got := tree(t, dir); !maps.Equal(got, was) {
		t.Errorf("got %q", got)
	}
}

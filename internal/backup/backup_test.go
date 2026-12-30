package backup

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

var at = time.Date(2026, 12, 28, 14, 3, 7, 0, time.UTC)

// put writes files, given by their paths with /, below dir.
func put(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, data := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// unzip returns the files of the ZIP file data by name.
func unzip(t *testing.T, data []byte) map[string]string {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, f := range z.File {
		if _, ok := got[f.Name]; ok {
			t.Fatalf("%s twice", f.Name)
		}
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		r.Close()
		got[f.Name] = string(b)
	}
	return got
}

// TestBuild: the files byte for byte, also with comments or broken, the
// themes without foreign files and links; missing files are left out.
func TestBuild(t *testing.T) {
	dir := t.TempDir()
	want := map[string]string{
		"a.json":                  "{\r\n  // note\r\n  \"x\": 1,\r\n}",
		"b.json":                  "{ broken",
		"themes/mine/theme.json":  "{}",
		"themes/mine/bug.svg":     "<svg/>",
		"themes/mine/icons/X.SVG": "<svg>x</svg>",
		"themes/grün/theme.json":  "{ }",
		"themes/onlyicons/a.svg":  "<svg>a</svg>",
		"lang/fr.po":              "x",
		"lang/pt_BR.PO":           "broken \"",
	}
	put(t, dir, want)
	put(t, dir, map[string]string{
		"duxnav.log": "log", "a.json.bad": "x", "session.json": "old",
		"themes/readme.svg": "x", "themes/theme.json": "x",
		"lang/duxnav.pot": "x", "lang/fr.mo": "x", "lang/old/sv.po": "x",
		"themes/mine/notes.txt": "x", "themes/mine/old/theme.json": "x", "backups/old.zip": "x",
	})
	outside := t.TempDir()
	put(t, outside, map[string]string{"theme.json": "outside", "o.svg": "outside"})
	if err := os.Symlink(outside, filepath.Join(dir, "themes", "linked")); err != nil {
		t.Logf("no links here: %v", err)
	}
	src := Source{Dir: dir, Files: []string{"a.json", "b.json", "missing.json"}, Themes: "themes", Langs: "lang",
		Extra: map[string][]byte{"session.json": []byte("now")}}
	data, err := Build(src, Manifest{Version: "v1", Platform: "windows/amd64", Created: at})
	if err != nil {
		t.Fatal(err)
	}
	got := unzip(t, data)
	var m map[string]any
	if err := json.Unmarshal([]byte(got[ManifestFile]), &m); err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(m, map[string]any{"format": 1.0, "version": "v1", "platform": "windows/amd64", "created": "2026-12-28T14:03:07Z"}) {
		t.Errorf("manifest %v", m)
	}
	delete(got, ManifestFile)
	want["session.json"] = "now"
	if !maps.Equal(got, want) {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

// TestBuildNoThemes: a configuration folder without the folder of the
// themes, or none at all.
func TestBuildNoThemes(t *testing.T) {
	for _, dir := range []string{t.TempDir(), filepath.Join(t.TempDir(), "none")} {
		data, err := Build(Source{Dir: dir, Files: []string{"a.json"}, Themes: "themes", Langs: "lang"}, Manifest{Created: at})
		if err != nil {
			t.Fatal(err)
		}
		if got := slices.Collect(maps.Keys(unzip(t, data))); !slices.Equal(got, []string{ManifestFile}) {
			t.Errorf("files %v", got)
		}
	}
}

// TestBuildUnreadable: a file that is there but cannot be read (here: a
// folder in its place) is an error that names it.
func TestBuildUnreadable(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "a.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Build(Source{Dir: dir, Files: []string{"a.json"}}, Manifest{Created: at}); err == nil || !strings.Contains(err.Error(), "a.json cannot be read") {
		t.Fatalf("error %v", err)
	}
}

// TestSave: names by time with a counter, the folder made if need be, a
// file that is there never replaced.
func TestSave(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "a", "b")
	for n, want := range []string{"duxnav-backup-20261228-140307.zip", "duxnav-backup-20261228-140307-2.zip", "duxnav-backup-20261228-140307-3.zip"} {
		path, err := SaveIn(dir, at, "", []byte{byte(n)})
		if err != nil || path != filepath.Join(dir, want) {
			t.Fatalf("%s, %v, want %s", path, err, want)
		}
	}
	first := filepath.Join(dir, Name(at, "", 1))
	if err := SaveAs(first, []byte("new")); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("over a file: %v", err)
	}
	if b, _ := os.ReadFile(first); string(b) != "\x00" {
		t.Fatalf("replaced by %q", b)
	}
}

// TestSaveFails: a file not written whole does not stay.
func TestSaveFails(t *testing.T) {
	old := writeTo
	t.Cleanup(func() { writeTo = old })
	full := errors.New("disk full")
	writeTo = func(f io.Writer, data []byte) error {
		f.Write(data[:1])
		return full
	}
	dir := t.TempDir()
	if _, err := SaveIn(dir, at, "", []byte("data")); !errors.Is(err, full) {
		t.Fatalf("error %v", err)
	}
	if es, _ := os.ReadDir(dir); len(es) != 0 {
		t.Fatalf("left behind: %v", es)
	}
}

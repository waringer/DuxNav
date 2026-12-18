package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

type sample struct {
	Version int      `json:"version"`
	Name    string   `json:"name"`
	Tags    []string `json:"tags"`
}

// TestLoadPlain: comments and trailing commas make a file not plain; it is
// read all the same.
func TestLoadPlain(t *testing.T) {
	dir := t.TempDir()
	SetDir(dir)
	t.Cleanup(func() { SetDir("") })
	for _, tc := range []struct {
		data  string
		plain bool
	}{
		{`{"version": 1, "name": "a"}`, true},
		{"{\n  \"version\": 1,\n  \"name\": \"a // b\"\n}\n", true}, // // in a string
		{"{\"version\": 1, \"name\": \"a\"} // c\n", false},
		{`{"version": 1, /* c */ "name": "a"}`, false},
		{`{"version": 1, "name": "a",}`, false},
	} {
		if err := os.WriteFile(filepath.Join(dir, "p.json"), []byte(tc.data), 0o644); err != nil {
			t.Fatal(err)
		}
		var s sample
		plain, err := LoadPlain("p.json", &s, []Migration{func(map[string]any) error { return nil }})
		if err != nil || plain != tc.plain || s.Name == "" {
			t.Errorf("%s: plain %v, %+v, %v", tc.data, plain, s, err)
		}
	}
	if _, err := LoadPlain("missing.json", &sample{}, nil); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing: %v", err)
	}
}

func TestLoadJSONCAndMigrate(t *testing.T) {
	SetDir(t.TempDir())
	t.Cleanup(func() { SetDir("") })
	dir, _ := Dir()
	src := `{
		// version 0 used "title"
		"title": "old",
		"tags": ["a", "b",], /* trailing comma */
	}`
	if err := os.WriteFile(filepath.Join(dir, "s.json"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	migrations := []Migration{func(m map[string]any) error {
		m["name"] = m["title"]
		delete(m, "title")
		return nil
	}}
	var s sample
	if err := Load("s.json", &s, migrations); err != nil {
		t.Fatal(err)
	}
	if s.Version != 1 || s.Name != "old" || len(s.Tags) != 2 {
		t.Fatalf("%+v", s)
	}
	if err := os.WriteFile(filepath.Join(dir, "new.json"), []byte(`{"version": 2}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Load("new.json", &s, migrations); err == nil {
		t.Fatal("a file newer than the program must be rejected")
	}
	if err := Load("missing.json", &s, nil); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing file: %v", err)
	}
}

func TestSaveRoundTripAtomic(t *testing.T) {
	SetDir(filepath.Join(t.TempDir(), "sub")) // created by Save
	t.Cleanup(func() { SetDir("") })
	in := sample{Version: 1, Name: "x", Tags: []string{"y"}}
	if err := Save("s.json", in); err != nil {
		t.Fatal(err)
	}
	if err := Save("s.json", in); err != nil { // replaces the existing file
		t.Fatal(err)
	}
	var out sample
	if err := Load("s.json", &out, []Migration{nil}); err != nil {
		t.Fatal(err)
	}
	if out.Name != "x" || out.Tags[0] != "y" {
		t.Fatalf("%+v", out)
	}
	dir, _ := Dir()
	files, _ := os.ReadDir(dir)
	if len(files) != 1 {
		t.Fatalf("temp files left: %v", files)
	}
}

func TestDirFor(t *testing.T) {
	exe := filepath.Join("opt", "duxnav", "duxnav.exe")
	marker := filepath.Join("opt", "duxnav", PortableMarker)
	exists := func(p string) bool { return p == marker }
	if got := dirFor(exe, "cfg", "windows", exists); got != filepath.Join("opt", "duxnav", "config") {
		t.Errorf("portable: %q", got)
	}
	none := func(string) bool { return false }
	if got := dirFor(exe, "cfg", "windows", none); got != filepath.Join("cfg", "DuxNav") {
		t.Errorf("windows: %q", got)
	}
	if got := dirFor(exe, "cfg", "linux", none); got != filepath.Join("cfg", "duxnav") {
		t.Errorf("linux: %q", got)
	}
}

func TestQuarantine(t *testing.T) {
	dir := t.TempDir()
	SetDir(dir)
	t.Cleanup(func() { SetDir("") })
	// An older copy is kept: the second one gets the next free name.
	names := []string{"s.json.bad", "s.json.2.bad"}
	for i, data := range []string{"first", "second"} {
		if err := os.WriteFile(filepath.Join(dir, "s.json"), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
		bad, err := Quarantine("s.json")
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := os.ReadFile(bad); string(got) != data || filepath.Base(bad) != names[i] {
			t.Fatalf("%s holds %q", bad, got)
		}
		if _, err := os.Stat(filepath.Join(dir, "s.json")); err == nil {
			t.Fatal("original still there")
		}
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "s.json.bad")); string(got) != "first" {
		t.Fatalf("first copy holds %q", got)
	}
	if _, err := Quarantine("missing.json"); err == nil {
		t.Fatal("quarantine of a missing file")
	}
	// All names taken: an error, the file stays.
	for n := 3; n <= maxQuarantined; n++ {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("s.json.%d.bad", n)), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "s.json"), []byte("third"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Quarantine("s.json"); err == nil {
		t.Fatal("quarantine with all names taken")
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "s.json")); string(got) != "third" {
		t.Fatalf("file holds %q after a failed quarantine", got)
	}
}

func TestCacheDirFor(t *testing.T) {
	exe := filepath.Join("opt", "duxnav", "duxnav.exe")
	marker := filepath.Join("opt", "duxnav", PortableMarker)
	exists := func(p string) bool { return p == marker }
	if got := cacheDirFor(exe, "local", "windows", exists); got != filepath.Join("opt", "duxnav", "cache") {
		t.Errorf("portable: %q", got)
	}
	none := func(string) bool { return false }
	if got := cacheDirFor(exe, "local", "windows", none); got != filepath.Join("local", "DuxNav") {
		t.Errorf("windows: %q", got)
	}
	if got := cacheDirFor(exe, "local", "linux", none); got != filepath.Join("local", "duxnav") {
		t.Errorf("linux: %q", got)
	}
	if got := cacheDirFor(exe, "", "linux", none); got != "" {
		t.Errorf("no user cache: %q", got)
	}
}

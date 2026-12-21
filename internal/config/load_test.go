package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// renameMigration is version 0 → 1 of sample: "title" became "name".
var renameMigration = []Migration{func(m map[string]any) error {
	m["name"] = m["title"]
	delete(m, "title")
	return nil
}}

// TestLoadMigrationBackup: a file that is migrated is kept as it was, once;
// a file that needs no migration leaves no copy.
func TestLoadMigrationBackup(t *testing.T) {
	SetDir(t.TempDir())
	t.Cleanup(func() { SetDir("") })
	dir, _ := Dir()
	path := filepath.Join(dir, "s.json")
	old := "{\"title\": \"old\"} // version 0\n"
	if err := os.WriteFile(path, []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	var s sample
	if err := Load("s.json", &s, renameMigration); err != nil || s.Name != "old" {
		t.Fatalf("load: %v, %+v", err, s)
	}
	bak := path + ".v0.bak"
	if got, err := os.ReadFile(bak); err != nil || string(got) != old {
		t.Fatalf("backup: %q, %v", got, err)
	}
	// A second migration of another version-0 file keeps the first copy.
	if err := os.WriteFile(path, []byte(`{"title": "other"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadPlain("s.json", &s, renameMigration); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(bak); string(got) != old {
		t.Fatalf("backup overwritten: %q", got)
	}
	// No migration, no copy.
	if err := os.WriteFile(filepath.Join(dir, "n.json"), []byte(`{"version": 1, "name": "x"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Load("n.json", &s, renameMigration); err != nil {
		t.Fatal(err)
	}
	if m, _ := filepath.Glob(filepath.Join(dir, "n.json.*")); len(m) != 0 {
		t.Fatalf("copies without a migration: %v", m)
	}
}

// TestLoadTooLarge: a file over the limit is an error; one at the limit
// loads.
func TestLoadTooLarge(t *testing.T) {
	SetDir(t.TempDir())
	t.Cleanup(func() { SetDir("") })
	old := maxConfigSize
	t.Cleanup(func() { maxConfigSize = old })
	dir, _ := Dir()
	data := `{"version": 1, "name": "x"}`
	maxConfigSize = int64(len(data))
	for name, text := range map[string]string{"fit.json": data, "big.json": data + " "} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var s sample
	if err := Load("fit.json", &s, renameMigration); err != nil {
		t.Fatalf("file at the limit: %v", err)
	}
	if err := Load("big.json", &s, renameMigration); err == nil || !strings.Contains(err.Error(), "larger") {
		t.Fatalf("file over the limit: %v", err)
	}
	if _, err := LoadPlain("big.json", &s, renameMigration); err == nil {
		t.Fatal("LoadPlain: file over the limit")
	}
}

// TestBackupInterrupted: a copy that cannot be written completely is never
// seen under its name and leaves nothing behind; the next load makes it.
func TestBackupInterrupted(t *testing.T) {
	SetDir(t.TempDir())
	t.Cleanup(func() { SetDir("") })
	dir, _ := Dir()
	path := filepath.Join(dir, "s.json")
	bak := path + ".v0.bak"
	text := `{"title": "old"}`
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	old := writeTo
	t.Cleanup(func() { writeTo = old })
	calls := 0
	writeTo = func(f *os.File, data []byte) error {
		calls++
		f.Write(data[:len(data)/2])
		if _, err := os.Lstat(bak); err == nil {
			t.Error("the copy has its name before it is complete")
		}
		return errors.New("disk full")
	}
	var s sample
	if err := Load("s.json", &s, renameMigration); err != nil || s.Name != "old" {
		t.Fatalf("load: %v, %+v", err, s)
	}
	if calls != 1 {
		t.Fatalf("%d writes", calls)
	}
	if m, _ := filepath.Glob(path + ".*"); len(m) != 0 {
		t.Fatalf("left behind: %v", m)
	}
	writeTo = old
	if err := Load("s.json", &s, renameMigration); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(bak); err != nil || string(got) != text {
		t.Fatalf("backup: %q, %v", got, err)
	}
}

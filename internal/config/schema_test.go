package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestSchemaRef: the schema of a file is named after it, relative to it.
func TestSchemaRef(t *testing.T) {
	if got := SchemaRef("settings.json"); got != "./schemas/settings.schema.json" {
		t.Fatalf("SchemaRef %q", got)
	}
}

// TestWriteSchema: a schema is written into SchemaDir; the same content
// again leaves the file as it is, another one replaces it.
func TestWriteSchema(t *testing.T) {
	dir := t.TempDir()
	SetDir(dir)
	t.Cleanup(func() { SetDir("") })
	s := (&Schema{Draft: SchemaDraft, Type: "object"}).Closed()
	if err := WriteSchema("x.json", s); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, SchemaDir, "x.schema.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := "{\n  \"$schema\": \"http://json-schema.org/draft-07/schema#\",\n  \"type\": \"object\",\n  \"additionalProperties\": false\n}\n"
	if string(data) != want {
		t.Fatalf("written %q", data)
	}
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	if err := WriteSchema("x.json", s); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(path); err != nil || !fi.ModTime().Equal(old) {
		t.Fatalf("written again: %v", err)
	}
	s.Description = "changed"
	if err := WriteSchema("x.json", s); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(path); err != nil || fi.ModTime().Equal(old) {
		t.Fatalf("not written: %v", err)
	}
}

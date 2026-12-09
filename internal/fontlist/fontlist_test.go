package fontlist

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/go-text/typesetting/fontscan"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
)

// footprint writes data to dir/file and returns its footprint, indexed as
// family.
func footprint(t *testing.T, dir, file string, data []byte, family string) fontscan.Footprint {
	t.Helper()
	p := filepath.Join(dir, file)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return fontscan.Footprint{Location: fontscan.Location{File: p}, Family: family}
}

func TestFamilies(t *testing.T) {
	dir := t.TempDir()
	fps := []fontscan.Footprint{
		footprint(t, dir, "mono.ttf", gomono.TTF, Key("Go Mono")),
		footprint(t, dir, "regular.ttf", goregular.TTF, Key("Go")),
		footprint(t, dir, "bold.ttf", gobold.TTF, Key("Go")), // same family
		footprint(t, dir, "vertical.ttf", goregular.TTF, "@go"),
		footprint(t, dir, "other.ttf", goregular.TTF, "notgo"), // indexed as another family
		{Location: fontscan.Location{File: filepath.Join(dir, "missing.ttf")}, Family: "missing"},
	}
	got := Families(fps)
	if want := []string{"Go", "Go Mono"}; !slices.Equal(got, want) {
		t.Errorf("Families = %q, want %q", got, want)
	}
	keys := Keys(fps)
	if !keys["go"] || !keys["gomono"] || keys["Go"] {
		t.Errorf("Keys = %v", keys)
	}
}

func TestKey(t *testing.T) {
	if Key("Segoe UI") != Key("segoeui") || Key("Segoe UI") != Key(" SEGOE  UI") {
		t.Errorf("Key does not ignore case and spaces: %q %q %q", Key("Segoe UI"), Key("segoeui"), Key(" SEGOE  UI"))
	}
	if Key("Segoe UI") == Key("Segoe Print") {
		t.Error("different families have the same key")
	}
}

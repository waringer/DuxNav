package app

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/config"
)

// LoadSettingsDoc returns the file as read, unknown fields included;
// SetDocValue changes one path and CloneDoc copies deeply.
func TestSettingsDoc(t *testing.T) {
	dir := t.TempDir()
	config.SetDir(dir)
	t.Cleanup(func() { config.SetDir("") })
	s, doc, err := LoadSettingsDoc()
	if err != nil || doc == nil || s.Lister.TypeAhead != TypeAheadFilter {
		t.Fatalf("missing file: %+v %v %v", s, doc, err)
	}
	if l, _ := doc["lister"].(map[string]any); l["typeAhead"] != TypeAheadFilter {
		t.Fatalf("doc of the defaults: %v", doc)
	}
	data := `{"version": 1, "future": {"x": [1, 2]}, "lister": {"typeAhead": "jump", "extra": true}}`
	if err := os.WriteFile(filepath.Join(dir, SettingsFile), []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	s, doc, err = LoadSettingsDoc()
	if err != nil || s.Lister.TypeAhead != TypeAheadJump || s.Lister.RowRightClick != RightClickRow || !s.Tree.Follow {
		t.Fatalf("read: %+v %v", s, err)
	}
	c := CloneDoc(doc)
	SetDocValue(doc, "lister.typeAhead", TypeAheadFilter)
	SetDocValue(doc, "tabs.wheelDown", WheelDownRight)
	l := doc["lister"].(map[string]any)
	if l["typeAhead"] != TypeAheadFilter || l["extra"] != true || doc["tabs"].(map[string]any)["wheelDown"] != WheelDownRight {
		t.Fatalf("set: %v", doc)
	}
	if c["lister"].(map[string]any)["typeAhead"] != TypeAheadJump || c["tabs"] != nil {
		t.Fatalf("the clone changed: %v", c)
	}
	if f := c["future"].(map[string]any)["x"].([]any); len(f) != 2 {
		t.Fatalf("future: %v", c["future"])
	}
	// A file that cannot be read has no document.
	if err := os.WriteFile(filepath.Join(dir, SettingsFile), []byte(`{"lister": 5}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if s, doc, err = LoadSettingsDoc(); err == nil || doc != nil || s.Lister.TypeAhead != TypeAheadFilter {
		t.Fatalf("bad file: %+v %v %v", s, doc, err)
	}
}

// ReadSettingsDoc leaves a missing file missing; DocKey does not depend on
// the order of the keys or the Go type of numbers.
func TestReadSettingsDoc(t *testing.T) {
	dir := t.TempDir()
	config.SetDir(dir)
	t.Cleanup(func() { config.SetDir("") })
	s, doc, err := ReadSettingsDoc()
	if !errors.Is(err, fs.ErrNotExist) || doc != nil || s.Lister.TypeAhead != TypeAheadFilter {
		t.Fatalf("missing: %+v %v %v", s, doc, err)
	}
	if _, err := os.Stat(filepath.Join(dir, SettingsFile)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("created: %v", err)
	}
	a := map[string]any{"version": 1, "lister": map[string]any{"slowClick": 500, "typeAhead": "jump"}}
	b := map[string]any{"lister": map[string]any{"typeAhead": "jump", "slowClick": 500.0}, "version": 1.0}
	if DocKey(a) != DocKey(b) || DocKey(a) == "" {
		t.Fatalf("keys differ: %s, %s", DocKey(a), DocKey(b))
	}
	b["lister"].(map[string]any)["slowClick"] = 501
	if DocKey(a) == DocKey(b) {
		t.Fatal("keys equal for different documents")
	}
}

// lister.confirmNoBin is on unless it is false.
func TestConfirmNoBinDefault(t *testing.T) {
	for in, want := range map[string]bool{`{}`: true, `{"confirmNoBin": null}`: true, `{"confirmNoBin": true}`: true, `{"confirmNoBin": false}`: false} {
		var s ListerSettings
		if err := json.Unmarshal([]byte(in), &s); err != nil || s.AskNoBin() != want {
			t.Errorf("%s: AskNoBin %v, %v", in, s.AskNoBin(), err)
		}
	}
}

// lister.markBlanks is on unless it is false.
func TestMarkBlanksDefault(t *testing.T) {
	for in, want := range map[string]bool{`{}`: true, `{"markBlanks": null}`: true, `{"markBlanks": true}`: true, `{"markBlanks": false}`: false} {
		var s ListerSettings
		if err := json.Unmarshal([]byte(in), &s); err != nil || s.MarksBlanks() != want {
			t.Errorf("%s: MarksBlanks %v, %v", in, s.MarksBlanks(), err)
		}
	}
}

// lister.markExtBlanks is on unless it is false, whatever markBlanks is.
func TestMarkExtBlanksDefault(t *testing.T) {
	for in, want := range map[string]bool{`{}`: true, `{"markBlanks": false}`: true, `{"markExtBlanks": null}`: true, `{"markExtBlanks": false}`: false} {
		var s ListerSettings
		if err := json.Unmarshal([]byte(in), &s); err != nil || s.MarksExtBlanks() != want {
			t.Errorf("%s: MarksExtBlanks %v, %v", in, s.MarksExtBlanks(), err)
		}
	}
}

// TestSettingsCreatedWithSchema: a settings.json created at the start
// names its schema.
func TestSettingsCreatedWithSchema(t *testing.T) {
	dir := t.TempDir()
	config.SetDir(dir)
	t.Cleanup(func() { config.SetDir("") })
	if _, doc, err := LoadSettingsDoc(); err != nil || doc["$schema"] != "./schemas/settings.schema.json" {
		t.Fatalf("doc %v (%v)", doc, err)
	}
	var m map[string]any
	if err := config.Load(SettingsFile, &m, settingsMigrations); err != nil || m["$schema"] != "./schemas/settings.schema.json" {
		t.Fatalf("file %v (%v)", m, err)
	}
}

// TestFilterBannerDefault: search results show the banner of their filter
// unless the file says otherwise.
func TestFilterBannerDefault(t *testing.T) {
	off := false
	if !DefaultSettings().Tabs.ShowFilterBanner() || !(TabsSettings{}).ShowFilterBanner() || (TabsSettings{FilterBanner: &off}).ShowFilterBanner() {
		t.Fatal("filter banner")
	}
}

// TestCloseButtonOf: the × of the tabs shows on hover unless the file says
// always or never; unknown values are hover.
func TestCloseButtonOf(t *testing.T) {
	for in, want := range map[string]string{
		"": CloseButtonHover, "hover": CloseButtonHover, "always": CloseButtonAlways,
		"never": CloseButtonNever, "Always": CloseButtonHover, "sometimes": CloseButtonHover,
	} {
		if got := (TabsSettings{CloseButton: in}).CloseButtonOf(); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	if got := DefaultSettings().Tabs.CloseButtonOf(); got != CloseButtonHover {
		t.Errorf("default %q", got)
	}
}

// TestTabsAndToolbarDefaults: tabs show the drive and toolbars small icons
// unless the file says otherwise.
func TestTabsAndToolbarDefaults(t *testing.T) {
	s := DefaultSettings()
	if !s.Tabs.DriveInLabel() || s.Appearance.LargeToolbarIcons() || s.Appearance.ToolbarIcons != ToolbarIconsSmall {
		t.Fatalf("defaults: drive %v, large %v (%q)", s.Tabs.DriveInLabel(), s.Appearance.LargeToolbarIcons(), s.Appearance.ToolbarIcons)
	}
	off := false
	s.Tabs.ShowDrive = &off
	s.Appearance.ToolbarIcons = ToolbarIconsLarge
	if s.Tabs.DriveInLabel() || !s.Appearance.LargeToolbarIcons() {
		t.Fatal("set: drive shown or icons small")
	}
	if (AppearanceSettings{ToolbarIcons: "huge"}).LargeToolbarIcons() || !(TabsSettings{}).DriveInLabel() {
		t.Fatal("unknown or missing values are not the defaults")
	}
}

// ChannelFor: a valid saved channel wins; unset or unknown follows the
// build.
func TestUpdateChannelFor(t *testing.T) {
	for _, c := range []struct {
		saved string
		pre   bool
		want  string
	}{
		{"", true, ChannelPreRelease},
		{"", false, ChannelRelease},
		{"other", true, ChannelPreRelease},
		{"other", false, ChannelRelease},
		{ChannelRelease, true, ChannelRelease},
		{ChannelPreRelease, false, ChannelPreRelease},
	} {
		if got := (UpdateSettings{Channel: c.saved}).ChannelFor(c.pre); got != c.want {
			t.Errorf("%q, pre-release build %v: %q, want %q", c.saved, c.pre, got, c.want)
		}
	}
}

func TestThumbCacheSizeOf(t *testing.T) {
	for _, c := range []struct {
		v    *int
		want int
	}{
		{nil, DefaultThumbCacheSize}, {new(0), DefaultThumbCacheSize}, {new(-5), DefaultThumbCacheSize},
		{new(1), 1}, {new(2048), 2048}, {new(MaxThumbCacheSize + 1), MaxThumbCacheSize},
	} {
		if got := (ThumbnailsSettings{CacheSize: c.v}).CacheSizeOf(); got != c.want {
			t.Errorf("%v: %d, want %d", c.v, got, c.want)
		}
	}
}

func TestElevatedIdleOf(t *testing.T) {
	for _, c := range []struct {
		v    string
		want time.Duration
	}{
		{"", 30 * time.Second}, {"bogus", 30 * time.Second}, {"5s", 30 * time.Second},
		{"0s", 0}, {"30s", 30 * time.Second}, {"2m", 2 * time.Minute}, {"10m", 10 * time.Minute},
	} {
		if got := (JobsSettings{ElevatedIdle: c.v}).ElevatedIdleOf(); got != c.want {
			t.Errorf("ElevatedIdleOf(%q) = %v, want %v", c.v, got, c.want)
		}
	}
}

func TestFreeSpaceEvery(t *testing.T) {
	for _, c := range []struct {
		v              string
		local, network time.Duration
	}{
		{"", 10 * time.Second, 30 * time.Second}, {"bogus", 10 * time.Second, 30 * time.Second},
		{"1s", 10 * time.Second, 30 * time.Second},
		{"never", 0, 0}, {"5s", 5 * time.Second, 5 * time.Second}, {"5m", 5 * time.Minute, 5 * time.Minute},
	} {
		if got := (ListerSettings{FreeSpaceLocal: c.v}).FreeSpaceEvery(false); got != c.local {
			t.Errorf("local %q: %v, want %v", c.v, got, c.local)
		}
		if got := (ListerSettings{FreeSpaceNetwork: c.v}).FreeSpaceEvery(true); got != c.network {
			t.Errorf("network %q: %v, want %v", c.v, got, c.network)
		}
	}
}

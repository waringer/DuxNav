package version

import (
	"runtime/debug"
	"strings"
	"testing"
	"time"
)

func TestFormat(t *testing.T) {
	zone := time.FixedZone("CET", 3600)
	vcs := func(modified string) []debug.BuildSetting {
		return []debug.BuildSetting{
			{Key: "vcs", Value: "git"},
			{Key: "vcs.revision", Value: "893a2441b2c3d4e5f60718293a4b5c6d7e8f9012"},
			{Key: "vcs.time", Value: "2026-11-29T13:03:12Z"},
			{Key: "vcs.modified", Value: modified},
		}
	}
	for _, c := range []struct {
		name     string
		version  string
		settings []debug.BuildSetting
		none     bool
		want     string
	}{
		{"tag", "v0.1.0", vcs("false"), false, "v0.1.0"},
		{"tag modified", "v0.1.0+dirty", vcs("true"), false, "v0.1.0 (modified)"},
		{"tag pre-release", "v0.2.0-rc.1", vcs("false"), false, "v0.2.0-rc.1"},
		{"pseudo", "v0.0.0-20261129130312-893a2441b2c3", vcs("false"), false, "dev (893a244, 2026-11-29 14:03)"},
		{"pseudo modified", "v0.0.0-20261129130312-893a2441b2c3+dirty", vcs("true"), false, "dev (893a244, 2026-11-29 14:03, modified)"},
		{"pseudo after a tag", "v0.1.1-0.20261129130312-893a2441b2c3", vcs("false"), false, "dev (893a244, 2026-11-29 14:03)"},
		{"devel", "(devel)", vcs("true"), false, "dev (893a244, 2026-11-29 14:03, modified)"},
		{"devel without vcs", "(devel)", nil, false, "dev"},
		{"no build info", "", nil, true, "dev"},
	} {
		bi := &debug.BuildInfo{Main: debug.Module{Path: "github.com/waringer/DuxNav", Version: c.version}, Settings: c.settings}
		if c.none {
			bi = nil
		}
		if got := format(bi, !c.none, zone); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestOverride(t *testing.T) {
	defer func(o string) { Override = o }(Override)
	Override = "v9.9.9"
	if got := Version(); got != "v9.9.9" {
		t.Errorf("Version %q", got)
	}
	if s := Summary(); !strings.HasPrefix(s, "DuxNav v9.9.9\n") || !strings.HasSuffix(s, Platform()) {
		t.Errorf("Summary %q", s)
	}
}

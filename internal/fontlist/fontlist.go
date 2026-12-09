// Package fontlist lists the font families installed on the system, from
// the index that the text shaper of Gio builds as well (go-text fontscan).
package fontlist

import (
	"os"
	"sort"
	"strings"

	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/fontscan"
)

// Footprints returns the fonts of the system index. The shaper of Gio has
// built it already (once per process); this reads it again. Reads the
// disk if the index is not built yet.
func Footprints() ([]fontscan.Footprint, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	return fontscan.SystemFonts(discard{}, dir)
}

// Keys returns the set of the normalized families of fps (see Key).
func Keys(fps []fontscan.Footprint) map[string]bool {
	keys := make(map[string]bool, len(fps))
	for _, fp := range fps {
		keys[fp.Family] = true // the index stores them normalized
	}
	return keys
}

// Key returns the normalized family name, which ignores case and spaces,
// as in the index.
func Key(name string) string { return font.NormalizeFamily(name) }

// Families returns the names of the families of fps, as the fonts name
// them, sorted ignoring case and without duplicates. Vertical variants
// ("@…" on Windows) are left out. It opens one file per family: not on the
// UI goroutine.
func Families(fps []fontscan.Footprint) []string {
	seen := map[string]bool{}
	var names []string
	for _, fp := range fps {
		if seen[fp.Family] || strings.HasPrefix(fp.Family, "@") {
			continue // vertical: without opening the file
		}
		name := familyName(fp.Location)
		if name == "" || Key(name) != fp.Family {
			continue // unreadable, or another family than indexed
		}
		seen[fp.Family] = true
		names = append(names, name)
	}
	sort.SliceStable(names, func(i, j int) bool {
		return strings.ToLower(names[i]) < strings.ToLower(names[j])
	})
	return names
}

// familyName reads the family name of the face at loc, "" if it cannot be
// read.
func familyName(loc fontscan.Location) string {
	f, err := os.Open(loc.File)
	if err != nil {
		return ""
	}
	defer f.Close()
	lds, err := opentype.NewLoaders(f)
	if err != nil || int(loc.Index) >= len(lds) {
		return ""
	}
	d, _ := font.Describe(lds[loc.Index], nil)
	return strings.TrimSpace(d.Family)
}

// discard drops the warnings of the scan.
type discard struct{}

func (discard) Printf(string, ...any) {}

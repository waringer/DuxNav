package theme

import (
	"encoding/json"
	"fmt"
	"image/color"
	"path"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
)

// FileName is the name of a theme file in its folder (themes/<id>/).
const FileName = "theme.json"

// FileVersion is the version of the theme file format.
const FileVersion = 1

// fileMigrations upgrade theme files; there are none yet, version 0 (no
// version) is the same as 1.
var fileMigrations = []config.Migration{func(map[string]any) error { return nil }}

// File is a theme file as read: its display name ("" if it has none) and
// its colors, those of the base theme where it names none.
type File struct {
	Name   string
	Base   string
	Colors Colors
	// Icons are the UI icons it replaces: by ID (uiicons.All) a built-in
	// icon (IconTabler + name) or an SVG file relative to the theme's
	// folder (slashes). Entries that cannot be used are left out.
	Icons map[string]string
}

// IconTabler starts an icon of a theme file that is a built-in Tabler
// icon.
const IconTabler = "tabler:"

// iconProblem returns why v cannot be the icon id of a theme file, "" if
// it can.
func iconProblem(id, v string) string {
	if !slices.Contains(uiicons.All, id) {
		//i18n:skip the reason, in English as in the log
		return fmt.Sprintf("icons.%s: there is no such icon", id)
	}
	if n, ok := strings.CutPrefix(v, IconTabler); ok {
		if !uiicons.HasNamed(n) {
			//i18n:skip the reason, in English as in the log
			return fmt.Sprintf(`icons.%s: "%s" is not a built-in icon`, id, v)
		}
		return ""
	}
	clean := path.Clean(v)
	switch {
	case !strings.EqualFold(path.Ext(v), ".svg"):
		//i18n:skip the reason, in English as in the log
		return fmt.Sprintf(`icons.%s: "%s" is not an SVG file (.svg) or tabler:<name>`, id, v)
	case strings.Contains(v, `\`), path.IsAbs(v), strings.Contains(v, ":"), clean == ".." || strings.HasPrefix(clean, "../"):
		//i18n:skip the reason, in English as in the log
		return fmt.Sprintf(`icons.%s: "%s" is not a file in the theme's folder (a relative path with /)`, id, v)
	}
	return ""
}

// TokenHelp describes the color tokens, by token name (Tokens), for the
// schema of theme files.
var TokenHelp = map[string]string{
	"bg":             "Background of the lists, the tree and the panels.",
	"bgAlt":          "Background of every other row.",
	"bar":            "Toolbars, column header, tab bars, status bar, menus; the title bars of the windows (Windows 11).",
	"barHover":       "A bar or button under the mouse.",
	"barPressed":     "A button while it is pressed, or while its menu is open.",
	"border":         "Lines between and around areas; the frame of the windows (Windows 11).",
	"sel":            "Selected rows of the active lister.",
	"selInactive":    "Selected rows of the inactive lister.",
	"cursorInactive": "Frame of the cursor row of the inactive lister.",
	"cursor":         "Frame of the cursor row.",
	"fg":             "Text and single-colored icons; the title of the active window (Windows 11).",
	"fgDim":          "Secondary text, hidden files; the title of an inactive window (Windows 11).",
	"fgDir":          "Folder names.",
	"fgOff":          "Disabled controls.",
	"accent":         "Highlights: focus, the default button, the progress of jobs.",
	"contrastFg":     "Text on the accent color.",
	"error":          "Error texts and marks.",
	"attention":      "Mark of a tab with a question waiting for an answer, and of the scroll button towards it.",
	"meterBg":        "Free-space meter, empty part.",
	"meterFull":      "Free-space meter above 90 %.",
	"graph":          "Background of the throughput graph of a job.",
	"graphGrid":      "Grid lines of the throughput graph.",
	"overlay":        "Scrim behind dialogs; mostly transparent (#rrggbbaa).",
	"hover":          "Over the row under the mouse (lists, tree); mostly transparent (#rrggbbaa).",
}

// Tokens returns the names of the color tokens in a theme file: the fields
// of Colors in lowerCamelCase, in their order.
func Tokens() []string {
	t := reflect.TypeFor[Colors]()
	names := make([]string, t.NumField())
	for i := range names {
		names[i] = tokenName(t.Field(i).Name)
	}
	return names
}

// tokenName is the token of field f of Colors.
func tokenName(f string) string {
	r, n := utf8.DecodeRuneInString(f)
	return string(unicode.ToLower(r)) + f[n:]
}

// setToken sets token name of c; false if there is no such token.
func setToken(c *Colors, name string, v color.NRGBA) bool {
	t := reflect.TypeFor[Colors]()
	for i := range t.NumField() {
		if tokenName(t.Field(i).Name) == name {
			reflect.ValueOf(c).Elem().Field(i).Set(reflect.ValueOf(v))
			return true
		}
	}
	return false
}

// Token returns token name of c (as #rrggbb or #rrggbbaa); false if there
// is no such token.
func (c Colors) Token(name string) (string, bool) {
	t := reflect.TypeFor[Colors]()
	for i := range t.NumField() {
		if tokenName(t.Field(i).Name) == name {
			return FormatColor(reflect.ValueOf(c).Field(i).Interface().(color.NRGBA)), true
		}
	}
	return "", false
}

// ParseColor reads a color as #rrggbb or #rrggbbaa (any case).
func ParseColor(s string) (color.NRGBA, bool) {
	h, ok := strings.CutPrefix(s, "#")
	if !ok || len(h) != 6 && len(h) != 8 {
		return color.NRGBA{}, false
	}
	n, err := strconv.ParseUint(h, 16, 32)
	if err != nil {
		return color.NRGBA{}, false
	}
	if len(h) == 6 {
		n = n<<8 | 0xff
	}
	return color.NRGBA{R: uint8(n >> 24), G: uint8(n >> 16), B: uint8(n >> 8), A: uint8(n)}, true
}

// FormatColor writes c as #rrggbb, or #rrggbbaa if it is not opaque.
func FormatColor(c color.NRGBA) string {
	if c.A == 0xff {
		return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	}
	return fmt.Sprintf("#%02x%02x%02x%02x", c.R, c.G, c.B, c.A)
}

// Parse reads a theme file (JSONC). err is set if it cannot be used at
// all (no JSON object, an unknown base); problems are the entries left out
// (unknown fields and tokens, colors that are none), whose colors stay
// those of the base.
func Parse(data []byte) (f File, problems []string, err error) {
	var doc map[string]json.RawMessage
	if err := config.Decode(data, &doc, fileMigrations); err != nil {
		return File{}, nil, err
	}
	f.Base = Dark
	if raw, ok := doc["base"]; ok {
		if json.Unmarshal(raw, &f.Base) != nil || !slices.Contains(Names(), f.Base) {
			return File{}, nil, fmt.Errorf("base: %s is not one of %q", raw, Names())
		}
	}
	f.Colors = Named(f.Base)
	if raw, ok := doc["name"]; ok && json.Unmarshal(raw, &f.Name) != nil {
		//i18n:skip the reason, in English as in the log
		problems = append(problems, fmt.Sprintf("name: %s is not a text", raw))
	}
	var colors map[string]json.RawMessage
	if raw, ok := doc["colors"]; ok && json.Unmarshal(raw, &colors) != nil {
		//i18n:skip the reason, in English as in the log
		problems = append(problems, fmt.Sprintf("colors: %s is not an object", raw))
	}
	keys := make([]string, 0, len(colors))
	for k := range colors {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		var s string
		if json.Unmarshal(colors[k], &s) != nil {
			//i18n:skip the reason, in English as in the log
			problems = append(problems, fmt.Sprintf("colors.%s: %s is not a color such as \"#1e1e1e\"", k, colors[k]))
			continue
		}
		c, ok := ParseColor(s)
		if !ok {
			//i18n:skip the reason, in English as in the log
			problems = append(problems, fmt.Sprintf(`colors.%s: "%s" is not a color such as "#1e1e1e" or "#00000080"`, k, s))
			continue
		}
		if !setToken(&f.Colors, k, c) {
			//i18n:skip the reason, in English as in the log
			problems = append(problems, fmt.Sprintf("colors.%s: there is no such color", k))
		}
	}
	var icons map[string]json.RawMessage
	if raw, ok := doc["icons"]; ok && json.Unmarshal(raw, &icons) != nil {
		//i18n:skip the reason, in English as in the log
		problems = append(problems, fmt.Sprintf("icons: %s is not an object", raw))
	}
	ids := make([]string, 0, len(icons))
	for id := range icons {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		var v string
		if json.Unmarshal(icons[id], &v) != nil {
			//i18n:skip the reason, in English as in the log
			problems = append(problems, fmt.Sprintf("icons.%s: %s is not a file name or tabler:<name>", id, icons[id]))
			continue
		}
		if p := iconProblem(id, v); p != "" {
			problems = append(problems, p)
			continue
		}
		if f.Icons == nil {
			f.Icons = map[string]string{}
		}
		f.Icons[id] = path.Clean(v)
	}
	var unknown []string
	for k := range doc {
		switch k {
		case "$schema", "version", "name", "base", "colors", "icons":
		default:
			//i18n:skip the reason, in English as in the log
			unknown = append(unknown, fmt.Sprintf("%s: unknown field", k))
		}
	}
	slices.Sort(unknown)
	return f, append(problems, unknown...), nil
}

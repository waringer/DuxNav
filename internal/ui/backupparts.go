package ui

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/i18n"
)

// backupPart is a part of a backup that can be restored without the others.
type backupPart struct {
	name  string   // for ONLY of Backup RESTORE, and for the next start
	label i18n.Msg // of its check box in the question
	key   key.Name // toggles the check box with Alt
	file  string   // its file, or the folder of the own themes or translations
}

// backupParts are the parts of a backup, in the order of the question: every
// configuration file (configWatches), the own themes and translations and
// the session.
//
//i18n:skip the names are typed
var backupParts = []backupPart{
	{"settings", "Settings", "S", app.SettingsFile},
	{"keymap", "Keys and mouse", "K", keymapFile},
	{"toolbars", "Toolbars", "O", toolbarsFile},
	{"contextmenu", "Context menu", "M", contextMenuFile},
	{"presets", "Presets", "P", presetsFile},
	{"rename-presets", "Rename presets", "R", renamePresetsFile},
	{"filters", "Filters", "F", filterPresetsFile},
	{"favorites", "Favorites", "V", app.FavoritesFile},
	{"tabgroups", "Tab groups", "G", tabGroupsFile},
	{"themes", "Own themes", "H", themesDir},
	{"languages", "Language files", "L", langDir},
	{"session", "Tabs and window layout", "T", sessionFile},
}

// has reports whether the file name (with /) of a backup belongs to p.
func (p backupPart) has(name string) bool {
	return name == p.file || strings.HasPrefix(name, p.file+"/")
}

// partLabel is the label of the part the file name belongs to.
func partLabel(name string) string {
	if i := slices.IndexFunc(backupParts, func(p backupPart) bool { return p.has(name) }); i >= 0 {
		return i18n.T(backupParts[i].label)
	}
	return name
}

// partLabels are the labels of parts.
func partLabels(parts []backupPart) []string {
	var ls []string
	for _, p := range parts {
		ls = append(ls, i18n.T(p.label))
	}
	return ls
}

// partList names parts in the text of an error, in the log in English.
type partList []backupPart

func (l partList) ErrText() string { return strings.Join(partLabels(l), ", ") }

func (l partList) Error() string {
	var ls []string
	for _, p := range l {
		ls = append(ls, english(p.label))
	}
	return strings.Join(ls, ", ")
}

// partNames are the names of parts.
func partNames(parts []backupPart) []string {
	var ns []string
	for _, p := range parts {
		ns = append(ns, p.name)
	}
	return ns
}

// namedLabels are the labels of the parts called names; a name of another
// version of DuxNav stays as it is.
func namedLabels(names []string) []string {
	var ls []string
	for _, n := range names {
		if i := slices.IndexFunc(backupParts, func(p backupPart) bool { return p.name == n }); i >= 0 {
			n = i18n.T(backupParts[i].label)
		}
		ls = append(ls, n)
	}
	return ls
}

// parseParts reads the value of ONLY: names of parts, separated by commas.
func parseParts(s string) ([]backupPart, error) {
	var names []string
	for _, p := range backupParts {
		names = append(names, p.name)
	}
	known := strings.Join(names, ", ")
	var parts []backupPart
	for _, n := range strings.Split(s, ",") {
		n = strings.TrimSpace(n)
		if n == "" {
			continue
		}
		i := slices.IndexFunc(backupParts, func(p backupPart) bool { return strings.EqualFold(p.name, n) })
		if i < 0 {
			return nil, fmt.Errorf("ONLY: there is no part %q; the parts are %s", n, known)
		}
		if !slices.Contains(parts, backupParts[i]) {
			parts = append(parts, backupParts[i])
		}
	}
	if len(parts) == 0 {
		return nil, errors.New("ONLY: name at least one of " + known)
	}
	return parts, nil
}

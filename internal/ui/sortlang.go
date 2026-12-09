package ui

import (
	"slices"
	"strings"
	"sync"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
	"golang.org/x/text/language/display"

	"github.com/waringer/DuxNav/internal/app"
)

// Values of the setting lister.sortLanguage in the panel besides the tags:
// the language of the system (null in the file).
const sortLanguageSystem = ""

// sortLanguageVariants name the variants of the sort rules in the labels.
var sortLanguageVariants = map[string]string{
	"phonebk":  "phone book",
	"standard": "standard",
	"stroke":   "stroke order",
	"pinyin":   "pinyin",
	"phonetic": "phonetic",
}

// sortLanguageName returns the English name of t with the variant of its
// sort rules, such as "German, phone book".
func sortLanguageName(t language.Tag) string {
	if t == language.Und {
		return "Neutral (Unicode order)"
	}
	base, _ := t.Base()
	name := display.English.Tags().Name(t)
	if name == "" {
		name = display.English.Languages().Name(base)
	}
	if v := sortLanguageVariants[t.TypeForKey("co")]; v != "" {
		name += ", " + v
	}
	if t.TypeForKey("va") == "posix" {
		name += ", POSIX"
	}
	return name
}

// sortLanguageList are the languages with sort rules, by name: the
// neutral order first.
var sortLanguageList = sync.OnceValues(func() (values, labels []string) {
	type lang struct{ tag, label string }
	var ls []lang
	for _, t := range collate.Supported() {
		if t == language.Und {
			continue
		}
		ls = append(ls, lang{t.String(), sortLanguageName(t) + " (" + t.String() + ")"})
	}
	slices.SortFunc(ls, func(a, b lang) int { return strings.Compare(a.label, b.label) })
	values, labels = []string{"und"}, []string{sortLanguageName(language.Und) + " (und)"}
	for _, l := range ls {
		values, labels = append(values, l.tag), append(labels, l.label)
	}
	return values, labels
})

// sortLanguageOptions are the options of lister.sortLanguage: the language
// of the system, the languages with sort rules and a value of the file
// that is none of these.
func sortLanguageOptions(s *app.Settings) (values, labels []string) {
	sys := app.SystemSortLanguage()
	vs, ls := sortLanguageList()
	values = append([]string{sortLanguageSystem}, vs...)
	labels = append([]string{"System language (" + sortLanguageName(sys) + ", " + sys.String() + ")"}, ls...)
	if v := s.Lister.SortLanguage; !slices.Contains(values, v) {
		label := v + " (settings.json)"
		if _, err := app.ParseSortLanguage(v); err != nil {
			label = v + " (settings.json, unknown: the system language is used)"
		}
		values, labels = append(values, v), append(labels, label)
	}
	return values, labels
}

// applySortLanguage sorts the names by the language of the settings from
// now on: all listers list again (as F5, in the background; cursor,
// selection and filter stay), the tree orders its folders again.
func applySortLanguage(u *Window) {
	if app.SetSortLanguage(u.settings.Lister.SortLanguage) != nil {
		app.SetSortLanguage("") // an unknown value of the file
	}
	for _, p := range u.ws.Panes {
		for _, l := range p.Tabs {
			l.Refresh()
		}
	}
	u.tree.model.Resort()
}

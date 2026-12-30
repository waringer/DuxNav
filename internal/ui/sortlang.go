package ui

import (
	"slices"
	"strings"
	"sync"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
	"golang.org/x/text/language/display"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/i18n"
)

// Values of the setting lister.sortLanguage in the panel besides the tags:
// the language of the system (null in the file).
const sortLanguageSystem = ""

// sortLanguageVariants name the variants of the sort rules in the labels.
var sortLanguageVariants = map[string]i18n.Msg{
	"phonebk":  "phone book",
	"standard": "standard",
	"stroke":   "stroke order",
	"pinyin":   "pinyin",
	"phonetic": "phonetic",
}

// sortLanguageName returns the name of t with the variant of its sort rules,
// such as "German, phone book", in English or else the language of the
// interface. What has no name there has the English one.
func sortLanguageName(t language.Tag, inEnglish bool) string {
	text, in := i18n.T, language.Make(i18n.Tag())
	if inEnglish {
		text, in = english, language.English
	}
	if t == language.Und {
		return text("Neutral (Unicode order)")
	}
	base, _ := t.Base()
	name := ""
	if n := display.Tags(in); n != nil {
		name = n.Name(t)
	}
	if n := display.Languages(in); name == "" && n != nil {
		name = n.Name(base)
	}
	if name == "" {
		name = display.English.Tags().Name(t)
	}
	if name == "" {
		name = display.English.Languages().Name(base)
	}
	if v := sortLanguageVariants[t.TypeForKey("co")]; v != "" {
		name += ", " + text(v)
	}
	if t.TypeForKey("va") == "posix" {
		//i18n:skip a name
		name += ", POSIX"
	}
	return name
}

// sortLanguages are the languages with sort rules, the neutral order first,
// then by name.
type sortLanguages struct {
	values, labels []string
	names          map[string]string // the labels by value
}

// sortLanguageLists are the lists by the language of their names, made when
// first needed; the schema needs one off the UI goroutine.
var sortLanguageLists struct {
	sync.Mutex
	by map[string]*sortLanguages
}

// sortLanguageList returns the languages with sort rules with their names in
// the language tag, that of the interface or English.
func sortLanguageList(tag string) *sortLanguages {
	c := &sortLanguageLists
	c.Lock()
	defer c.Unlock()
	if l := c.by[tag]; l != nil {
		return l
	}
	inEnglish := tag == i18n.English
	type lang struct{ tag, label string }
	label := func(t language.Tag) lang {
		return lang{t.String(), sortLanguageName(t, inEnglish) + " (" + t.String() + ")"}
	}
	var ls []lang
	for _, t := range collate.Supported() {
		if t != language.Und {
			ls = append(ls, label(t))
		}
	}
	compare := labelOrder(tag)
	slices.SortFunc(ls, func(a, b lang) int { return compare(a.label, b.label) })
	l := &sortLanguages{names: map[string]string{}}
	for _, x := range slices.Insert(ls, 0, label(language.Und)) {
		l.values, l.labels = append(l.values, x.tag), append(l.labels, x.label)
		l.names[x.tag] = x.label
	}
	if c.by == nil {
		c.by = map[string]*sortLanguages{}
	}
	c.by[tag] = l
	return l
}

// sortLanguageEnglish is the English name of the option v of
// lister.sortLanguage, "" if it has none.
func sortLanguageEnglish(v string) string { return sortLanguageList(i18n.English).names[v] }

// sortLanguageOptions are the options of lister.sortLanguage: the language
// of the system, the languages with sort rules and a value of the file
// that is none of these.
func sortLanguageOptions(s *app.Settings) (values, labels []string) {
	sys := app.SystemSortLanguage()
	l := sortLanguageList(i18n.Tag())
	values = append([]string{sortLanguageSystem}, l.values...)
	labels = append([]string{i18n.Tf("System language (%s, %s)", sortLanguageName(sys, i18n.Tag() == i18n.English), sys)}, l.labels...)
	if v := s.Lister.SortLanguage; !slices.Contains(values, v) {
		label := inFile(v)
		if _, err := app.ParseSortLanguage(v); err != nil {
			label = i18n.Tf("%s (%s, unknown: the system language is used)", v, app.SettingsFile)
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

// labelOrder compares labels in the language tag of the interface: Ä beside
// A; English by the letters as ever.
func labelOrder(tag string) func(a, b string) int {
	if tag == i18n.English {
		return strings.Compare
	}
	return collate.New(language.Make(tag)).CompareString
}

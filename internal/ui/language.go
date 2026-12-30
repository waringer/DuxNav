package ui

import (
	"fmt"
	"slices"
	"sync"

	"golang.org/x/text/language"
	"golang.org/x/text/language/display"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform"
)

func init() { i18n.SetSystemText(platform.ErrorText) }

// languageSystem is the value of appearance.language in the panel for the
// language of the system (null in the file).
const languageSystem = ""

// systemLanguages returns the display languages of the system, the preferred
// one first, as they were when first asked for; replaced in tests.
var systemLanguages = sync.OnceValue(platform.UILanguages)

// languageValue returns the language chosen in s as the panel shows it:
// languageSystem, a built-in or own one, else the value of the file.
func languageValue(s *app.Settings) string {
	v := s.Appearance.Language
	if v == languageSystem {
		return v
	}
	if t, err := language.Parse(v); err == nil {
		if _, own := ownLanguages[t.String()]; own || slices.Contains(i18n.Languages(), t.String()) {
			return t.String() // "DE" is "de"
		}
	}
	return v
}

// languageTag returns the language of the settings s, given the own
// translations own: the system's if none is chosen.
func languageTag(s *app.Settings, own i18n.Files) string {
	if tag := languageValue(s); tag != languageSystem {
		return tag
	}
	return i18n.Match(systemLanguages(), own)
}

// languageOptions are the options of appearance.language: the language of
// the system, the built-in languages, each by its own name, those of own
// files, and a value of the file that is none of these.
func languageOptions(s *app.Settings) (values, labels []string) {
	name := func(tag string) string {
		if n := display.Self.Name(language.Make(tag)); n != "" {
			return n
		}
		return tag // its own name is not known
	}
	values = []string{languageSystem}
	labels = []string{i18n.Tf("System language (%s)", name(i18n.Match(systemLanguages(), ownLanguages)))}
	for _, tag := range i18n.Languages() {
		values = append(values, tag)
		labels = append(labels, name(tag))
	}
	for _, tag := range ownLanguages.Tags() {
		if !slices.Contains(values, tag) {
			values = append(values, tag)
			labels = append(labels, name(tag)+" ("+langDir+"/"+ownLanguages[tag].Name+")")
		}
	}
	if v := languageValue(s); !slices.Contains(values, v) {
		values = append(values, v)
		labels = append(labels, v+" ("+app.SettingsFile+")")
	}
	return values, labels
}

// languageIssue is the key of the dialog about the language chosen in
// settings.json (showConfigError).
const languageIssue = app.SettingsFile + ": appearance.language"

// languageProblem is what there is to report about the chosen language: that
// there is none, or mistakes in its own files. kind tells problems apart
// that are reported each on its own (showConfigError); "" for none.
type languageProblem struct {
	kind string
	err  error
}

// setLanguage makes the language of the settings that of the interface. A
// language without translations is English. The files are built in or read
// before (ownLanguages), so it reads no disk.
func (u *Window) setLanguage() languageProblem {
	tag := languageTag(&u.settings, ownLanguages)
	c, problems, err := i18n.Load(tag, ownLanguages)
	i18n.Use(c)
	u.languageChanged()
	if err != nil {
		dlog.Errorf("settings: %s: %v", languageIssue, err)
		// Not translated: there is no language but English then.
		//lint:ignore ST1005 sentences for a dialog
		return languageProblem{configErrRead + " " + tag, fmt.Errorf("%s: appearance.language: %v.\nThe interface is in English.", app.SettingsFile, err)}
	}
	if len(problems) == 0 {
		return languageProblem{}
	}
	// readLangFiles has them in the log.
	return languageProblem{configErrEntries + " " + tag, translationMistakes(problems)}
}

// applyLanguage gives the windows the language of the settings, at once. A
// dialog tells of one that is unknown.
func applyLanguage(u *Window) {
	if p := u.setLanguage(); p.err != nil {
		u.showConfigError(languageIssue, p.kind, i18n.T("Language"), i18n.ErrText(p.err))
	} else {
		u.closeConfigError(languageIssue)
	}
}

// languageChanged builds anew what keeps texts of the language before: an
// open menu closes, groups and the tree get their names, the panels of the
// tabs their sizes and reasons, the status bar its jobs, the windows are
// drawn again.
func (u *Window) languageChanged() {
	u.menu.Close()
	for _, p := range u.ws.Panes {
		for _, l := range p.Tabs {
			l.LanguageChanged()
			tv := u.view(l)
			tv.adv.languageChanged(l)
			tv.search.languageChanged()
		}
	}
	u.tree.model.LanguageChanged()
	u.keyPageLanguage()
	u.menuPageLanguage()
	u.renamePanel.setTitles()
	u.setPanel.backups.setTitles()
	u.labelExplorer()
	u.jobs.summary = summarize(u.jobSnapshot())
	u.jw.invalidate()
	u.invalidate()
}

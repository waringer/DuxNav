package ui

import (
	"slices"

	"github.com/go-text/typesetting/fontscan"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/fontlist"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform"
)

// Reading the installed fonts; tests replace them, so that they do not
// depend on the machine.
var (
	systemFontIndex = fontlist.Footprints
	fontFamilies    = fontlist.Families
)

// fontKeys are the normalized families of the installed fonts (fontlist.Key),
// read at start; nil if the index cannot be read, then any font is taken.
// installedFonts are their names for the panel, nil until read (after the
// start, in a goroutine). Both only on the UI goroutine.
var (
	fontKeys       map[string]bool
	installedFonts []string
)

// builtinFont is the bundled font, always there.
//
//i18n:skip the name of the font
const builtinFont = "Go"

// systemFont returns the font family of the system for the UI; the
// bundled font if the system names none.
func systemFont() string {
	if f := platform.UIFont(); f != "" {
		return f
	}
	return builtinFont
}

// fontKnown reports whether the font family name can be used.
func fontKnown(name string) bool {
	k := fontlist.Key(name)
	return fontKeys == nil || fontKeys[k] || k == fontlist.Key(builtinFont)
}

// fontFace returns the font family of s to use: the font of the system if
// s names none or one that is not installed.
func fontFace(s *app.Settings) string {
	if f := s.Appearance.Font; f != "" && fontKnown(f) {
		return f
	}
	return systemFont()
}

// fontIssue is the key of the dialog about a font of settings.json that is
// not installed (showConfigError).
const fontIssue = app.SettingsFile + ": appearance.font"

// fontProblem returns why the font of s cannot be used, nil if it can.
func fontProblem(s *app.Settings) error {
	f := s.Appearance.Font
	if f == "" || fontKnown(f) {
		return nil
	}
	return i18n.Errorf("%s: appearance.font: \"%s\" is not installed.\nThe text uses %s.", app.SettingsFile, f, systemFont())
}

// applyFont gives the windows the font of the settings: this one at once,
// the job windows on their next frame (jobFace). A font that is not
// installed is the font of the system, with a dialog.
func applyFont(u *Window) {
	u.setFont()
	if p := fontProblem(&u.settings); p != nil {
		u.showConfigError(fontIssue, configErrEntries, i18n.T("Settings"), i18n.ErrText(p))
	} else {
		u.closeConfigError(fontIssue)
	}
}

// setFont is applyFont without the dialog.
func (u *Window) setFont() {
	f := fontFace(&u.settings)
	u.th.SetFace(f)
	u.fontFace.Store(&f)
	u.jw.invalidate()
	u.invalidate()
}

// jobFace returns the font family for the job windows, set by applyFont;
// the font of the system before.
func (u *Window) jobFace() string {
	if f := u.fontFace.Load(); f != nil {
		return *f
	}
	return systemFont()
}

// readFonts reads the index of the installed fonts into fontKeys (at start:
// it may read the disk) and their names in a goroutine, posted into
// installedFonts.
func (u *Window) readFonts() {
	fps, err := systemFontIndex()
	if err != nil {
		dlog.Errorf("fonts: %v", err)
		fontKeys = nil
		return
	}
	fontKeys = fontlist.Keys(fps)
	go func(fps []fontscan.Footprint) {
		names := fontFamilies(fps)
		u.post(func() { installedFonts = names }) // post draws anew
	}(fps)
}

// fontOptions are the options of appearance.font: the font of the system
// (saved as null), the bundled font, the installed fonts, and a font of
// the file that is not among them.
func fontOptions(s *app.Settings) (values, labels []string) {
	values = append([]string{"", builtinFont}, installedFonts...)
	labels = append([]string{i18n.Tf("System default (%s)", systemFont()), i18n.Tf("%s (built-in)", builtinFont)}, installedFonts...)
	if v := fontValue(s); !slices.Contains(values, v) {
		label := v
		if !fontKnown(v) {
			label = i18n.Tf("%s (not installed)", v)
		}
		values = append(values, v)
		labels = append(labels, label)
	}
	return values, labels
}

// fontValue returns the value of appearance.font in s as an option: the
// name of the installed font with the same key, so that case and spaces
// of the file do not matter.
func fontValue(s *app.Settings) string {
	f := s.Appearance.Font
	if f == "" {
		return ""
	}
	k := fontlist.Key(f)
	if k == fontlist.Key(builtinFont) {
		return builtinFont
	}
	for _, n := range installedFonts {
		if fontlist.Key(n) == k {
			return n
		}
	}
	return f
}

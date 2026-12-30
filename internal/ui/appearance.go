package ui

import (
	"context"
	"strings"

	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/ui/theme"
)

// Reading and watching the light/dark choice of the system; tests replace
// them, so that they do not depend on the machine.
var (
	systemDarkMode      = platform.SystemDarkMode
	watchSystemDarkMode = platform.WatchSystemDarkMode
)

// readSystemDark reports whether the system asks for dark colors; dark if
// it does not say. Reads the registry: not on the UI goroutine, except at
// start.
func readSystemDark() bool {
	dark, ok := systemDarkMode()
	return dark || !ok
}

// themeName returns the theme chosen in s as the panel shows it: a
// built-in one, ThemeSystem for none, else the folder of an own theme
// (themes/<id>), which may be missing.
func themeName(s *app.Settings) string {
	switch t := s.Appearance.Theme; t {
	case "", app.ThemeSystem:
		return app.ThemeSystem
	default:
		return t
	}
}

// systemColors returns the colors of ThemeSystem: the dark theme's if
// systemDark, else the light one's.
func systemColors(systemDark bool) theme.Colors {
	if systemDark {
		return theme.DarkColors()
	}
	return theme.LightColors()
}

// themeIssue is what there is to report about the chosen theme: in which
// file (themeFile), of which kind (configErrRead, configErrEntries) and
// why; err is nil if there is nothing.
type themeIssue struct {
	file, kind string
	err        error
}

// themeFile is the file of own theme id, relative to the configuration
// directory.
func themeFile(id string) string { return themesDir + "/" + id + "/" + theme.FileName }

// themeColors returns the colors of the theme chosen in s, with themes the
// own themes. ok is false if that is an own theme that is missing or
// cannot be used; issue says why, or names the entries of the file left
// out.
func themeColors(s *app.Settings, systemDark bool, themes []customTheme) (c theme.Colors, ok bool, issue themeIssue) {
	name := themeName(s)
	switch name {
	case app.ThemeSystem:
		return systemColors(systemDark), true, themeIssue{}
	case app.ThemeDark, app.ThemeLight:
		return theme.Named(name), true, themeIssue{}
	}
	issue.file = themeFile(name)
	t, found := findTheme(themes, name)
	switch {
	case !found:
		issue.kind = configErrRead
		issue.err = i18n.Errorf(`The theme "%s" chosen in %s has no file %s.`, name, app.SettingsFile, issue.file)
		return theme.Colors{}, false, issue
	case t.err != nil:
		issue.kind = configErrRead
		issue.err = i18n.Errorf("%s cannot be used:\n%v", issue.file, t.err)
		return theme.Colors{}, false, issue
	case len(t.problems) > 0:
		issue.kind = configErrEntries
		issue.err = i18n.Errorf("%s: these entries are left out, the colors of the base theme \"%s\" and the built-in icons are used instead:\n\n%s", issue.file, t.base, strings.Join(t.problems, "\n"))
	}
	return t.colors, true, issue
}

// applyTheme gives the windows the colors of the chosen theme: this one at
// once, the job windows on their next frame (jobColors). An own theme that
// is missing or cannot be used keeps the colors there are (those of
// ThemeSystem at start); a dialog says why.
func applyTheme(u *Window) {
	u.reportTheme(u.setTheme())
}

// setTheme is applyTheme without the dialog: it returns what there is to
// report.
func (u *Window) setTheme() themeIssue {
	c, ok, issue := themeColors(&u.settings, u.systemDark, customThemes)
	if !ok {
		if u.colors.Load() != nil {
			issue.err = i18n.Errorf("%w\nThe colors stay as they were.", issue.err)
			return issue
		}
		// At start: there are no colors to keep.
		c = systemColors(u.systemDark)
		issue.err = i18n.Errorf("%w\nThe colors of the system's light or dark mode are used.", issue.err)
	}
	u.th.SetColors(c)
	u.colors.Store(&c)
	if o := themeIcons(&u.settings, customThemes); o != u.th.Icons.Overrides() {
		u.th.Icons = u.th.Icons.With(o)
		u.iconOverrides.Store(o)
	}
	u.setCaption()
	u.jw.invalidate()
	u.invalidate()
	return issue
}

// captionSetter is a windowHook that can color the title bar (nativeHook).
type captionSetter interface{ setCaption(theme.Colors) }

// setCaption gives the title bar of this window the colors of the theme.
func (u *Window) setCaption() {
	if s, ok := u.hook.(captionSetter); ok {
		s.setCaption(u.jobColors())
	}
}

// syncCaption gives the title bar of the window of hook h the colors c
// unless *shown already are those; *shown is then c. Nothing happens
// before the window is hooked.
func syncCaption(h windowHook, c theme.Colors, shown *theme.Colors) {
	s, ok := h.(captionSetter)
	if !ok || *shown == c {
		return
	}
	s.setCaption(c)
	*shown = c
}

// reportTheme shows the dialog of issue, or takes the one of the theme
// chosen before away.
func (u *Window) reportTheme(issue themeIssue) {
	if u.themeIssueFile != "" && (issue.err == nil || u.themeIssueFile != issue.file) {
		u.closeConfigError(u.themeIssueFile)
	}
	u.themeIssueFile = ""
	if issue.err != nil {
		u.themeIssueFile = issue.file
		u.showConfigError(issue.file, issue.kind, i18n.T("Theme"), i18n.ErrText(issue.err))
	}
}

// fontSizeIssue is the key of the dialog about a font size of settings.json
// that cannot be used (showConfigError).
const fontSizeIssue = app.SettingsFile + ": appearance.fontSize"

// badFontSize returns the font size in s if it cannot be used.
func badFontSize(s *app.Settings) (n int, bad bool) {
	if _, ok := s.Appearance.FontSizeOf(); ok {
		return 0, false
	}
	return *s.Appearance.FontSize, true
}

// fontSizeProblem returns why the font size in s cannot be used, nil if it
// can.
func fontSizeProblem(s *app.Settings) error {
	n, bad := badFontSize(s)
	if !bad {
		return nil
	}
	return i18n.Errorf("%s: appearance.fontSize: %d is not between %d and %d.\nThe text has the size %d.",
		app.SettingsFile, n, app.MinFontSize, app.MaxFontSize, app.DefaultFontSize)
}

// applyFontSize gives the windows the text size of the settings: this one
// at once, the job windows on their next frame (jobTextSize). A size
// outside the limits is the default, with a dialog.
func applyFontSize(u *Window) {
	u.setFontSize()
	if p := fontSizeProblem(&u.settings); p != nil {
		u.showConfigError(fontSizeIssue, configErrEntries, i18n.T("Settings"), i18n.ErrText(p))
	} else {
		u.closeConfigError(fontSizeIssue)
	}
}

// setFontSize is applyFontSize without the dialog.
func (u *Window) setFontSize() {
	n, _ := u.settings.Appearance.FontSizeOf()
	u.th.SetTextSize(unit.Sp(n))
	u.fontSize.Store(int32(n))
	u.jw.invalidate()
	u.invalidate()
}

// jobTextSize returns the text size for the job windows, set by
// applyFontSize; the default before.
func (u *Window) jobTextSize() unit.Sp {
	if n := u.fontSize.Load(); n > 0 {
		return unit.Sp(n)
	}
	return theme.DefaultTextSize
}

// jobColors returns the colors for the job windows, set by applyTheme; the
// default theme's before.
func (u *Window) jobColors() theme.Colors {
	if c := u.colors.Load(); c != nil {
		return *c
	}
	return theme.DarkColors()
}

// setSystemDark takes a new light/dark choice of the system; the windows
// follow it if the theme is ThemeSystem.
func (u *Window) setSystemDark(dark bool) {
	if dark == u.systemDark {
		return
	}
	u.systemDark = dark
	if themeName(&u.settings) == app.ThemeSystem {
		applyTheme(u)
	}
}

// watchSystemTheme follows the light/dark choice of the system until the
// returned stop is called. It is read on the watching goroutine; the UI
// goroutine only applies it.
func (u *Window) watchSystemTheme() (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		err := watchSystemDarkMode(ctx, func() {
			dark := readSystemDark()
			u.post(func() { u.setSystemDark(dark) })
		})
		if err != nil && ctx.Err() == nil {
			dlog.Errorf("theme: cannot watch the system's light/dark choice: %v", err)
		}
	}()
	return func() {
		cancel()
		<-done
	}
}

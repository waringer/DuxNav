//go:build windows

package platform

import "golang.org/x/sys/windows"

// UILanguages returns the display languages of the user as BCP 47 tags
// ("de-DE"), the preferred one first; nil if they cannot be read. The locale
// (UserLocale) is about formats and may differ.
func UILanguages() []string {
	tags, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	if err != nil {
		return nil
	}
	return tags
}

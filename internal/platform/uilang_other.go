//go:build !windows

package platform

import (
	"os"
	"strings"
)

// UILanguages returns the languages the user wants messages in as BCP 47
// tags ("de-DE"), the preferred one first. As in gettext, LANGUAGE is a list
// that goes before the locale (LC_ALL, LC_MESSAGES, LANG), but not if that is
// "C": then there is none.
func UILanguages() []string {
	locale := ""
	for _, v := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if locale = os.Getenv(v); locale != "" {
			break
		}
	}
	tag := posixLocaleTag(locale)
	if tag == "" {
		return nil
	}
	var tags []string
	for _, l := range strings.Split(os.Getenv("LANGUAGE"), ":") {
		if t := posixLocaleTag(l); t != "" {
			tags = append(tags, t)
		}
	}
	return append(tags, tag)
}

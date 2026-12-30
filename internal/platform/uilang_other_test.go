//go:build !windows

package platform

import (
	"slices"
	"testing"
)

func TestUILanguages(t *testing.T) {
	for _, c := range []struct {
		list, all, messages, lang string
		want                      []string
	}{
		{"", "", "", "", nil},
		{"", "", "", "de_DE.UTF-8", []string{"de-DE"}},
		{"", "", "fr_FR.UTF-8", "de_DE.UTF-8", []string{"fr-FR"}},
		{"", "sv_SE", "fr_FR.UTF-8", "de_DE.UTF-8", []string{"sv-SE"}},
		{"de:en", "", "", "fr_FR.UTF-8", []string{"de", "en", "fr-FR"}},
		{"de_AT::en", "", "", "en_US.UTF-8", []string{"de-AT", "en", "en-US"}},
		{"de", "C", "", "de_DE.UTF-8", nil},
		{"de", "", "", "", nil},
	} {
		t.Setenv("LANGUAGE", c.list)
		t.Setenv("LC_ALL", c.all)
		t.Setenv("LC_MESSAGES", c.messages)
		t.Setenv("LANG", c.lang)
		if got := UILanguages(); !slices.Equal(got, c.want) {
			t.Errorf("%+v: %q", c, got)
		}
	}
}

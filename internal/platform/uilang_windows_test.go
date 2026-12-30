//go:build windows

package platform

import (
	"testing"

	"golang.org/x/text/language"
)

func TestUILanguages(t *testing.T) {
	tags := UILanguages()
	if len(tags) == 0 {
		t.Fatal("no language")
	}
	for _, s := range tags {
		if l, err := language.Parse(s); err != nil || l.IsRoot() {
			t.Errorf("%q in %q: %v", s, tags, err)
		}
	}
}

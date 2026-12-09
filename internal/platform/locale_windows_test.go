//go:build windows

package platform

import (
	"testing"

	"golang.org/x/text/language"
)

func TestUserLocale(t *testing.T) {
	s := UserLocale()
	if _, err := language.Parse(s); s == "" || err != nil {
		t.Fatalf("UserLocale %q: %v", s, err)
	}
}

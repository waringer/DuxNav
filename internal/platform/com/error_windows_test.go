//go:build windows

package com

import (
	"errors"
	"io/fs"
	"testing"

	"github.com/waringer/DuxNav/internal/i18n"
)

func TestErrorUnwrap(t *testing.T) {
	if err := Check("Save", 0x80070005); !errors.Is(err, fs.ErrPermission) { // E_ACCESSDENIED
		t.Errorf("E_ACCESSDENIED = %v, want ErrPermission", err)
	}
	if err := Check("Save", 0x80004005); errors.Is(err, fs.ErrPermission) || errors.Unwrap(err) != nil { // E_FAIL
		t.Errorf("E_FAIL unwraps to %v", errors.Unwrap(err))
	}
}

// TestErrorText: in English a failed call has its name and code, in another
// language also what the system says about the code, if anything.
func TestErrorText(t *testing.T) {
	i18n.SetSystemText(func(code uint32, tag string) string {
		if code == 0x80070005 && tag == "de" {
			return "Zugriff verweigert"
		}
		return ""
	})
	c, _, err := i18n.Load("de", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		i18n.Use(nil)
		i18n.SetSystemText(func(uint32, string) string { return "" })
	})
	for _, r := range []struct {
		hr     uintptr
		en, de string
	}{
		{0x80070005, "Save: HRESULT 0x80070005", "Zugriff verweigert (Save: HRESULT 0x80070005)"},
		{0x80270000, "Save: HRESULT 0x80270000", "Save: HRESULT 0x80270000"},
	} {
		err := Check("Save", r.hr)
		i18n.Use(nil)
		if err.Error() != r.en || i18n.ErrText(err) != r.en {
			t.Errorf("%q, shown %q, want %q", err, i18n.ErrText(err), r.en)
		}
		i18n.Use(c)
		if got := i18n.ErrText(err); got != r.de || err.Error() != r.en {
			t.Errorf("German: %q (log: %q), want %q", got, err, r.de)
		}
	}
}

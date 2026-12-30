package vfs

import (
	"testing"

	"github.com/waringer/DuxNav/internal/i18n"
)

// TestReasonTexts: the errors of the package have a translation.
func TestReasonTexts(t *testing.T) {
	c, _, err := i18n.Load("de", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { i18n.Use(nil) })
	for _, r := range []struct {
		err    error
		en, de string
	}{
		{ErrChanged, "the file changed while it was read", "die Datei wurde beim Lesen geändert"},
		{ErrCrossVolume, "not on the same volume", "nicht auf demselben Laufwerk"},
		{ErrUnsupported, "not supported here", "hier nicht unterstützt"},
	} {
		i18n.Use(nil)
		if r.err.Error() != r.en || i18n.ErrText(r.err) != r.en {
			t.Errorf("%q, want %q", r.err, r.en)
		}
		i18n.Use(c)
		if got := i18n.ErrText(r.err); got != r.de {
			t.Errorf("German: %q, want %q", got, r.de)
		}
	}
}

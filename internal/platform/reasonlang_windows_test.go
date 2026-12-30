package platform

import (
	"context"
	"errors"
	"io/fs"
	"testing"

	"github.com/waringer/DuxNav/internal/i18n"
)

// TestReasonTexts: what the package says itself is the same in English as
// ever and has a translation, with that of the error in it.
func TestReasonTexts(t *testing.T) {
	_, empty := ReadLinkData(nil)
	_, panicked := patientLink(context.Background(), "x.lnk", func() ([]byte, error) { panic("boom") })
	c, _, err := i18n.Load("de", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { i18n.Use(nil) })
	for _, r := range []struct {
		err    error
		en, de string
	}{
		{ErrDeclined, "the elevation was declined", "Administratorrechte abgelehnt"},
		{ErrNotThere, "it is behind a link or no longer where it was; nothing was changed",
			"der Eintrag liegt hinter einem Link oder nicht mehr am selben Ort; es wurde nichts geändert"},
		{ErrNoPlace, "the system cannot tell where it really lies; nothing was changed",
			"das System kann nicht sagen, wo der Eintrag wirklich liegt; es wurde nichts geändert"},
		{&noPlaceError{fs.ErrPermission}, "the system cannot tell where it really lies; nothing was changed (permission denied)",
			"das System kann nicht sagen, wo der Eintrag wirklich liegt; es wurde nichts geändert (Zugriff verweigert)"},
		{ErrOtherEntry, "another entry took its place and is in the recycle bin now",
			"ein anderer Eintrag hat seinen Platz eingenommen und liegt jetzt im Papierkorb"},
		{empty, "the shortcut is empty", "die Verknüpfung ist leer"},
		{panicked, "internal error: boom", "interner Fehler: boom"},
	} {
		i18n.Use(nil)
		if r.err.Error() != r.en || i18n.ErrText(r.err) != r.en {
			t.Errorf("%q, shown %q, want %q", r.err, i18n.ErrText(r.err), r.en)
		}
		i18n.Use(c)
		if got := i18n.ErrText(r.err); got != r.de {
			t.Errorf("German: %q, want %q", got, r.de)
		}
		if r.err.Error() != r.en {
			t.Errorf("for the log: %q", r.err)
		}
	}
	if err := error(&noPlaceError{fs.ErrPermission}); !errors.Is(err, ErrNoPlace) || !errors.Is(err, fs.ErrPermission) {
		t.Errorf("%v lost what it is", err)
	}
	if _, args, ok := i18n.Parts(&noPlaceError{fs.ErrPermission}); !ok || len(args) != 2 {
		t.Errorf("the helper sends it without its parts: %v", args)
	}
	if err := error(&noPlaceError{fs.ErrNotExist}); !errors.Is(err, ErrNoPlace) || errors.Is(err, fs.ErrNotExist) {
		t.Errorf("%v makes the entry look gone", err)
	}
}

package widget

import (
	"testing"

	"github.com/waringer/DuxNav/internal/i18n"
)

// useGerman makes German the language of the interface until t ends.
func useGerman(t *testing.T) {
	t.Helper()
	c, _, err := i18n.Load("de", nil)
	if err != nil {
		t.Fatal(err)
	}
	i18n.Use(c)
	t.Cleanup(func() { i18n.Use(nil) })
}

// The messages of an empty menu and the hint of the path field follow the
// language.
func TestTextsGerman(t *testing.T) {
	useGerman(t)
	if got := (&Menu{Loading: true}).message(); got != "Wird geladen…" {
		t.Errorf("loading: %q", got)
	}
	if got := (&Menu{}).message(); got != "(leer)" {
		t.Errorf("empty: %q", got)
	}
	var b Breadcrumb
	b.StartEdit(`C:\`)
	if b.field.Hint != "Pfad" {
		t.Errorf("hint %q", b.field.Hint)
	}
}

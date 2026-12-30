package widget

import (
	"testing"

	"github.com/waringer/DuxNav/internal/i18n"
)

// TestHeadsTranslated: the header of a column is Head translated or Title as
// it is; the path bar starts with This PC translated.
func TestHeadsTranslated(t *testing.T) {
	useGerman(t)
	if a, b := (&Column{Head: "Size"}).title(), (&Column{Title: "Size"}).title(); a != "Größe" || b != "Size" {
		t.Errorf("headers %q, %q", a, b)
	}
	if s := segments(`C:\x`)[0].label; s != "Dieser PC" {
		t.Errorf("path bar starts with %q", s)
	}
	i18n.Use(nil)
	if s := segments("")[0].label; s != RootLabel {
		t.Errorf("path bar starts with %q in English", s)
	}
}

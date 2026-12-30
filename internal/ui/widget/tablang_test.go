package widget

import (
	"image"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/i18n"
)

// The tooltips of the buttons of the tab bar are translated.
func TestTabBarTipsTranslated(t *testing.T) {
	c, _, err := i18n.Load("de", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { i18n.Use(nil) })
	i18n.Use(c)
	d := newTabBarDriver(20)
	d.b.Restore(5, 5, 20)
	d.frame(600, 5)
	d.frame(600, 5)
	for _, c := range []struct {
		at   image.Rectangle
		want string
	}{
		{d.b.plus, "Neuer Tab (hinter dem letzten)"},
		{d.b.left, "Tabs nach links scrollen"},
		{d.b.right, "Tabs nach rechts scrollen"},
	} {
		d.moveTo(c.at.Min.Add(c.at.Size().Div(2)), 600, 5)
		d.frame(600, 5)
		d.skew += 5 * time.Second
		d.frame(600, 5)
		if got := d.b.TipShown(); got != c.want {
			t.Errorf("tooltip %q, want %q", got, c.want)
		}
	}
}

// The label of a filter field is translated, one of the caller stays.
func TestFilterLabelTranslated(t *testing.T) {
	c, _, err := i18n.Load(i18n.PseudoTag, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { i18n.Use(nil) })
	i18n.Use(c)
	if s := (&FilterField{}).label(); s == "Filter:" {
		t.Errorf("label %q", s)
	}
	if s := (&FilterField{Label: "x"}).label(); s != "x" {
		t.Errorf("own label %q", s)
	}
}

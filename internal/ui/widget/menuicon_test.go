package widget

import (
	"testing"

	"github.com/waringer/DuxNav/internal/ui/uiicons"
)

// The check column shows the check of a checked item, else its icon.
func TestMenuLeadIcon(t *testing.T) {
	img := func(int) Icon { return Icon{} }
	for _, c := range []struct {
		it      MenuItem
		id, sym string
	}{
		{MenuItem{Label: "plain"}, "", ""},
		{MenuItem{Label: "icon", Icon: uiicons.MenuCut}, uiicons.MenuCut, ""},
		{MenuItem{Label: "checked", Checked: true}, uiicons.MenuCheck, "✓"},
		{MenuItem{Label: "both", Checked: true, Icon: uiicons.MenuTabLock}, uiicons.MenuCheck, "✓"},
		// An image shows only without check and icon (leadIcon empty).
		{MenuItem{Label: "image", Image: img}, "", ""},
		{MenuItem{Label: "image+icon", Image: img, Icon: uiicons.MenuCut}, uiicons.MenuCut, ""},
		{MenuItem{Label: "image+check", Image: img, Checked: true}, uiicons.MenuCheck, "✓"},
	} {
		if id, sym := c.it.leadIcon(); id != c.id || sym != c.sym {
			t.Errorf("%s: %q %q; want %q %q", c.it.Label, id, sym, c.id, c.sym)
		}
	}
}

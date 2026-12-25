package app

import "testing"

func TestViewNames(t *testing.T) {
	for _, v := range []ViewMode{ViewDetails, ViewList, ViewIcons, ViewLargeIcons, ViewXLargeIcons, ViewHugeIcons, ViewPower} {
		if ViewOf(v.String()) != v {
			t.Errorf("%v does not round-trip", v)
		}
	}
	// The names in sessions stay as they are.
	for v, name := range map[ViewMode]string{ViewIcons: "icons", ViewLargeIcons: "largeIcons", ViewXLargeIcons: "xlargeIcons", ViewHugeIcons: "hugeIcons", ViewPower: "power"} {
		if v.String() != name {
			t.Errorf("%d is %q, want %q", v, v.String(), name)
		}
	}
	if ViewOf("") != ViewDetails || ViewOf("tiles") != ViewDetails {
		t.Error("unknown names are not Details")
	}
}

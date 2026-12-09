package app

import "testing"

func TestViewNames(t *testing.T) {
	for _, v := range []ViewMode{ViewDetails, ViewList, ViewIcons, ViewLargeIcons} {
		if ViewOf(v.String()) != v {
			t.Errorf("%v does not round-trip", v)
		}
	}
	if ViewOf("") != ViewDetails || ViewOf("tiles") != ViewDetails {
		t.Error("unknown names are not Details")
	}
}

package widget

import "testing"

// A menu without items says what it waits for.
func TestMenuMessage(t *testing.T) {
	items := []MenuItem{{Label: "a"}}
	for _, c := range []struct {
		m    Menu
		want string
	}{
		{Menu{Loading: true}, "Loading…"},
		{Menu{Loading: true, Wait: "Waiting…"}, "Waiting…"},
		{Menu{Wait: "Waiting…"}, "(empty)"},
		{Menu{Wait: "Waiting…", Items: items}, ""},
	} {
		if got := c.m.message(); got != c.want {
			t.Errorf("%+v: %q, want %q", c.m, got, c.want)
		}
	}
}

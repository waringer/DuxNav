package rename

import "testing"

// TestCheckOtherLetter: "ſ" and "s" can both be in a folder.
func TestCheckOtherLetter(t *testing.T) {
	if got := issues(check([]rn{{"a", "s"}, {"b", "S"}}, "a", "b", "\u017f")); got != "duplicate,duplicate" {
		t.Errorf("s, S: %s", got)
	}
	if got := issues(check([]rn{{"a", "s"}, {"b", "\u017f"}}, "a", "b")); got != "ok,ok" {
		t.Errorf("s, ſ: %s", got)
	}
	if got := issues(check([]rn{{"a", "s"}}, "a", "\u017f")); got != "ok" {
		t.Errorf("s next to ſ: %s", got)
	}
}

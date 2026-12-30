package rename

import "testing"

// TestDetailKeepsBackslash: the details show names as they are (a backslash
// is possible outside Windows), not escaped as in Go source.
func TestDetailKeepsBackslash(t *testing.T) {
	rows := []Row{{Old: `a\b`, New: "x"}, {Old: "c", New: "x"}}
	Check(rows, nil)
	if want := `"a\b" gets the same name`; rows[1].Detail.Error() != want {
		t.Errorf("%s, want %s", rows[1].Detail, want)
	}
}

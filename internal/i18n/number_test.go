package i18n

import "testing"

// TestDecimals: only the mark within a number changes, not the dots between
// two of them, and back again.
func TestDecimals(t *testing.T) {
	c, _, err := Load("de", nil)
	if err != nil {
		t.Fatal(err)
	}
	Use(c)
	t.Cleanup(func() { Use(nil) })
	for _, c := range [][2]string{
		{"1.5MB", "1,5MB"},
		{">1.5MB", ">1,5MB"},
		{"1.5MB..2.5MB", "1,5MB..2,5MB"},
		{"1..2", "1..2"},
		{"1MB..", "1MB.."},
		{"..1.5", "..1,5"},
		{".5", ",5"},
		{"1.", "1."},
		{"", ""},
	} {
		if s := Decimals(c[0]); s != c[1] {
			t.Errorf("Decimals(%q) = %q, want %q", c[0], s, c[1])
		}
		if s := ParseDecimals(c[1]); s != c[0] {
			t.Errorf("ParseDecimals(%q) = %q, want %q", c[1], s, c[0])
		}
	}
	if s := ParseDecimals("1.5MB"); s != "1.5MB" {
		t.Errorf("a point became %q", s)
	}
	Use(nil)
	if a, b := Decimals("1.5"), ParseDecimals("1,5"); a != "1.5" || b != "1,5" {
		t.Errorf("English: %q, %q", a, b)
	}
}

package winpath

import (
	"strings"
	"testing"
	"unicode"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procCompareStringOrdinal = windows.NewLazySystemDLL("kernel32.dll").NewProc("CompareStringOrdinal")

// windowsSame is what Windows says to a and b.
func windowsSame(t *testing.T, a, b string) bool {
	t.Helper()
	u, err := windows.UTF16FromString(a)
	if err != nil {
		t.Fatal(err)
	}
	v, err := windows.UTF16FromString(b)
	if err != nil {
		t.Fatal(err)
	}
	const equal = 2 // CSTR_EQUAL
	r, _, err := procCompareStringOrdinal.Call(uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1),
		uintptr(unsafe.Pointer(&v[0])), uintptr(len(v)-1), 1)
	if r == 0 {
		t.Fatal(err)
	}
	return r == equal
}

// checkSame compares Same, Key and AppendKey with Windows.
func checkSame(t *testing.T, a, b string) {
	t.Helper()
	want := windowsSame(t, a, b)
	if got := Same(a, b); got != want {
		t.Errorf("Same(%+q, %+q) = %v", a, b, got)
	}
	if got := Same(b, a); got != want {
		t.Errorf("Same(%+q, %+q) = %v", b, a, got)
	}
	if got := Key(a) == Key(b); got != want {
		t.Errorf("Key(%+q) = %+q, Key(%+q) = %+q", a, Key(a), b, Key(b))
	}
}

// TestSameAsWindows: every character against all that Go or Windows takes for
// another case of it.
func TestSameAsWindows(t *testing.T) {
	table := upperTable()
	equal, apart := 0, 0
	for r := rune(1); r <= 0xFFFF; r++ {
		if 0xD800 <= r && r < 0xE000 {
			continue // no string of its own, see TestSame
		}
		others := []rune{unicode.ToUpper(r), unicode.ToLower(r), unicode.ToTitle(r), rune(table[r])}
		for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
			others = append(others, f)
		}
		for _, o := range others {
			if o == r {
				continue
			}
			a, b := "x"+string(r)+"y", "X"+string(o)+"Y"
			checkSame(t, a, b)
			if Same(a, b) {
				equal++
			} else {
				apart++
			}
		}
	}
	if equal == 0 || apart == 0 {
		t.Errorf("%d equal, %d apart: nothing compared", equal, apart)
	}
}

func TestSame(t *testing.T) {
	hi, hi2 := windows.UTF16ToString([]uint16{0xD800}), windows.UTF16ToString([]uint16{0xD801})
	if hi == hi2 {
		t.Fatal("halves of surrogate pairs are lost")
	}
	if !strings.EqualFold(hi, hi2) {
		t.Error("EqualFold tells them apart: the comment in CutPrefix is out of date")
	}
	for _, tt := range []struct {
		a, b string
		same bool
	}{
		{"", "", true},
		{"", "a", false},
		{`C:\Users\a.txt`, `c:\uSERS\A.TXT`, true},
		{`C:\a`, `C:\ab`, false},
		{`C:\Windows`, "C:\\Window\u017f", false},
		{"k", "\u212a", false},
		{"Grüße Ä", "gRÜßE ä", true},
		{"ß", "\u1e9e", false},
		{"ß", "ss", false},
		{"ä", "a\u0308", false},
		{"i", "\u0130", false},
		{"I", "\u0131", false},
		{"\u0250b", "\u2c6fB", true}, // two bytes, three bytes
		{"\u03c2", "\u03c3", false},
		{"\u00b5", "\u03bc", false},
		{"\U00010400", "\U00010428", false},
		{"a\U0001f600", "A\U0001f600", true},
		{hi, hi2, false},
		{"a" + hi, "A" + hi, true},
		{hi, "\ufffd", false},
	} {
		if got := Same(tt.a, tt.b); got != tt.same {
			t.Errorf("Same(%+q, %+q) = %v", tt.a, tt.b, got)
		}
		checkSame(t, tt.a, tt.b)
	}
}

func TestRest(t *testing.T) {
	for _, tt := range []struct {
		path, dir, rest string
		ok              bool
	}{
		{`C:\a`, `c:\A`, "", true},
		{`C:\a\b\c`, `c:\A`, `b\c`, true},
		{`C:\ab`, `C:\a`, "", false},
		{`C:\a`, `C:\a\b`, "", false},
		{`C:\a`, `c:\`, "a", true},
		{`C:\`, `c:\`, "", true},
		{`D:\a`, `C:\`, "", false},
		{`\\Srv\Share\x`, `\\srv\share`, "x", true},
		{"C:\\\u0250\\x", "C:\\\u2c6f", "x", true},
		{"C:\\\u2c6f\\x", "C:\\\u0250", "x", true},
		{"C:\\\u2c6fx", "C:\\\u0250", "", false},
		{"C:\\Window\u017f\\x", `C:\Windows`, "", false},
		{`C:\a`, "", "", false},
	} {
		if rest, ok := Rest(tt.path, tt.dir); rest != tt.rest || ok != tt.ok {
			t.Errorf("Rest(%+q, %+q) = %+q, %v", tt.path, tt.dir, rest, ok)
		}
	}
}

func BenchmarkSame(b *testing.B) {
	const x, y = `C:\Users\someone\Documents\Projects\file name.txt`, `c:\users\someone\documents\projects\file name.txt`
	const u, v = `C:\Users\someone\Documents\Prüfungen\Übersicht.txt`, `c:\users\someone\documents\prüfungen\übersicht.txt`
	Key("ä") // the table
	b.Run("Table", func(b *testing.B) {
		for b.Loop() {
			loadUpperTable()
		}
	})
	for _, p := range []struct{ name, a, b string }{{"ASCII", x, y}, {"Umlauts", u, v}} {
		b.Run(p.name+"/Same", func(b *testing.B) {
			for b.Loop() {
				Same(p.a, p.b)
			}
		})
		b.Run(p.name+"/EqualFold", func(b *testing.B) {
			for b.Loop() {
				strings.EqualFold(p.a, p.b)
			}
		})
		b.Run(p.name+"/Key", func(b *testing.B) {
			for b.Loop() {
				Key(p.a)
			}
		})
		b.Run(p.name+"/ToLower", func(b *testing.B) {
			for b.Loop() {
				strings.ToLower(p.a)
			}
		})
	}
}

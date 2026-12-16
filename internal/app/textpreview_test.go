package app

import (
	"bytes"
	"slices"
	"strings"
	"testing"
)

func TestReadTextEncodings(t *testing.T) {
	for _, c := range []struct {
		name string
		data []byte
		enc  TextEncoding
		want []string
	}{
		{"utf-8", []byte("Grüße\nzwei"), TextUTF8, []string{"Grüße", "zwei"}},
		{"utf-8 bom", append([]byte{0xEF, 0xBB, 0xBF}, "Grüße\n"...), TextUTF8BOM, []string{"Grüße"}},
		{"utf-16 le", utf16Bytes("Grüße 😀\r\nzwei", false), TextUTF16LE, []string{"Grüße 😀", "zwei"}},
		{"utf-16 be", utf16Bytes("Grüße", true), TextUTF16BE, []string{"Grüße"}},
		{"1252", []byte("Gr\xfc\xdfe \x80"), TextWindows1252, []string{"Grüße €"}},
		{"binary", []byte("MZ\x00\x01text"), TextBinary, nil},
		{"empty", nil, TextUTF8, nil},
	} {
		p, err := ReadText(bytes.NewReader(c.data), 1<<10, false)
		if err != nil || p.Encoding != c.enc || p.Truncated || !slices.Equal(p.Lines, c.want) {
			t.Errorf("%s: %v, %v, truncated %v, lines %q", c.name, err, p.Encoding, p.Truncated, p.Lines)
		}
	}
}

func TestReadTextLimit(t *testing.T) {
	for _, c := range []struct {
		name  string
		data  []byte
		limit int
		want  []string
	}{
		{"short", []byte("abcdef"), 6, []string{"abcdef"}},
		{"cut", []byte("abcdef"), 4, []string{"abcd"}},
		{"utf-8 rune", []byte("abü"), 3, []string{"ab"}}, // ü is 2 bytes
		{"utf-16 odd", utf16Bytes("abc", false), 7, []string{"ab"}},
		{"utf-16 pair", utf16Bytes("a😀", false), 6, []string{"a"}},   // BOM, a, high surrogate
		{"utf-16 be pair", utf16Bytes("a😀", true), 6, []string{"a"}}, // BOM, a, high surrogate
		{"1252 not utf-8", []byte("ab\xfccd"), 4, []string{"abüc"}},  // invalid UTF-8 within the limit
	} {
		p, err := ReadText(bytes.NewReader(c.data), c.limit, false)
		truncated := len(c.data) > c.limit
		if err != nil || p.Truncated != truncated || !slices.Equal(p.Lines, c.want) {
			t.Errorf("%s: %v, truncated %v, lines %q, want %q", c.name, err, p.Truncated, p.Lines, c.want)
		}
	}
}

func TestReadTextLines(t *testing.T) {
	long := strings.Repeat("x", TextPiece+5)
	p, err := ReadText(strings.NewReader("a\r\nb\rc\n\nd\te\t\tf\n"+long+"\n\tg"), 1<<20, false)
	want := []string{"a", "b", "c", "", "d   e       f", strings.Repeat("x", TextPiece), "xxxxx", "    g"}
	if err != nil || !slices.Equal(p.Lines, want) {
		t.Fatalf("%v, lines %q", err, p.Lines)
	}
}

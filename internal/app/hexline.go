package app

import (
	"strconv"
	"strings"

	"golang.org/x/text/encoding/charmap"
)

// HexWidth is the number of bytes of a line of HexLine.
const HexWidth = 16

// HexDigits is the number of digits of the offsets in a file of size bytes:
// 8, or 16 for files over 4 GB.
func HexDigits(size int64) int {
	if size > 1<<32 {
		return 16
	}
	return 8
}

// HexLine formats at most HexWidth bytes b at offset off: the offset in
// digits hex digits, the bytes in two groups of 8, the characters in
// Windows-1252 with "." for those that do not show. A short line keeps
// the characters in their column.
func HexLine(b []byte, off int64, digits int) string {
	b = b[:min(len(b), HexWidth)]
	var s strings.Builder
	o := strings.ToUpper(strconv.FormatInt(off, 16))
	s.WriteString(strings.Repeat("0", max(digits-len(o), 0)))
	s.WriteString(o)
	s.WriteString("  ")
	const digit = "0123456789ABCDEF"
	for i := range HexWidth {
		if i == HexWidth/2 {
			s.WriteByte(' ')
		}
		if i < len(b) {
			s.WriteByte(digit[b[i]>>4])
			s.WriteByte(digit[b[i]&15])
		} else {
			s.WriteString("  ")
		}
		s.WriteByte(' ')
	}
	s.WriteByte(' ')
	for _, c := range b {
		s.WriteRune(hexChar(c))
	}
	return s.String()
}

// hexChar is the character of byte c in the hex view: Windows-1252, "."
// for control characters, the bytes 1252 leaves free, and the invisible
// no-break space and soft hyphen.
func hexChar(c byte) rune {
	switch {
	case c < 0x20, c == 0x7F, c == 0x81, c == 0x8D, c == 0x8F, c == 0x90, c == 0x9D, c == 0xA0, c == 0xAD:
		return '.'
	case c < 0x80:
		return rune(c)
	}
	return charmap.Windows1252.DecodeByte(c)
}

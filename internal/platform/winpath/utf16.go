package winpath

import (
	"unicode/utf16"
	"unicode/utf8"
)

// FromUTF16 returns the name u as text. Windows allows half a surrogate pair
// in a name; it is kept in the form the syscall package gives and takes on
// Windows (WTF-8), where utf16.Decode would replace it and so name another
// file.
func FromUTF16(u []uint16) string {
	b := make([]byte, 0, len(u))
	for i := 0; i < len(u); i++ {
		r := rune(u[i])
		if !utf16.IsSurrogate(r) {
			b = utf8.AppendRune(b, r)
			continue
		}
		if i+1 < len(u) {
			if p := utf16.DecodeRune(r, rune(u[i+1])); p != utf8.RuneError {
				b = utf8.AppendRune(b, p)
				i++
				continue
			}
		}
		b = append(b, 0xE0|byte(r>>12), 0x80|byte(r>>6)&0x3F, 0x80|byte(r)&0x3F)
	}
	return string(b)
}

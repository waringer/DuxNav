package winpath

import (
	"sync"

	"golang.org/x/sys/windows"
)

var procRtlUpcaseUnicodeChar = windows.NewLazySystemDLL("ntdll.dll").NewProc("RtlUpcaseUnicodeChar")

// upperTable has the upper case of every UTF-16 unit as Windows sees it.
var upperTable = sync.OnceValue(loadUpperTable)

func loadUpperTable() *[1 << 16]uint16 {
	t := new([1 << 16]uint16)
	for i := range t {
		c, _, _ := procRtlUpcaseUnicodeChar.Call(uintptr(i))
		t[i] = uint16(c)
	}
	return t
}

func upperASCII(c byte) byte {
	if 'a' <= c && c <= 'z' {
		c -= 'a' - 'A'
	}
	return c
}

// upper returns r in upper case. Letters beyond U+FFFF are two units, which
// have none.
func upper(r rune) rune {
	if r > 0xFFFF {
		return r
	}
	return rune(upperTable()[r])
}

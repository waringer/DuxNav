package dnd

import (
	"encoding/binary"
	"strings"
	"unicode/utf16"
)

// URL is a link dragged from a browser: its address and the title of the
// page, if the browser gives one.
type URL struct {
	URL, Title string
}

// utf16Bytes decodes little-endian UTF-16 up to the first NUL.
func utf16Bytes(b []byte) string {
	u := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		c := binary.LittleEndian.Uint16(b[i:])
		if c == 0 {
			break
		}
		u = append(u, c)
	}
	return string(utf16.Decode(u))
}

// ansiBytes is the text of b up to the first NUL ("UniformResourceLocator"
// in the code page; links are ASCII as a rule).
func ansiBytes(b []byte) string {
	if i := strings.IndexByte(string(b), 0); i >= 0 {
		b = b[:i]
	}
	return string(b)
}

// Layout of FILEGROUPDESCRIPTORW: UINT cItems, then FILEDESCRIPTORW items
// of 592 bytes, the name (WCHAR cFileName[260]) at offset 72 of each.
const (
	fgdHeader   = 4
	fdNameOff   = 72
	fdNameBytes = 2 * 260
)

// groupTitle is the title a browser gives a dragged link: the name of the
// first file of a FILEGROUPDESCRIPTORW ("Page title.url") without ".url".
func groupTitle(b []byte) string {
	if len(b) < fgdHeader || binary.LittleEndian.Uint32(b) == 0 {
		return ""
	}
	off := fgdHeader + fdNameOff
	if len(b) < off+2 {
		return ""
	}
	name := utf16Bytes(b[off:min(len(b), off+fdNameBytes)])
	if strings.HasSuffix(strings.ToLower(name), ".url") {
		name = name[:len(name)-4]
	}
	return strings.TrimSpace(name)
}

// mozURL splits "text/x-moz-url" (Firefox, UTF-16): the address, a line
// break, the title.
func mozURL(b []byte) URL {
	s := utf16Bytes(b)
	addr, title, _ := strings.Cut(s, "\n")
	return URL{URL: strings.TrimSpace(addr), Title: strings.TrimSpace(strings.SplitN(title, "\n", 2)[0])}
}

package dnd

import (
	"encoding/binary"
	"testing"
	"unicode/utf16"
)

// le16 is s as little-endian UTF-16 with a NUL.
func le16(s string) []byte {
	u := append(utf16.Encode([]rune(s)), 0)
	b := make([]byte, 2*len(u))
	for i, c := range u {
		binary.LittleEndian.PutUint16(b[2*i:], c)
	}
	return b
}

// groupDescriptor is a FILEGROUPDESCRIPTORW with files of the names.
func groupDescriptor(names ...string) []byte {
	const item = fdNameOff + fdNameBytes
	b := make([]byte, fgdHeader+item*len(names))
	binary.LittleEndian.PutUint32(b, uint32(len(names)))
	for i, n := range names {
		copy(b[fgdHeader+i*item+fdNameOff:], le16(n))
	}
	return b
}

func TestGroupTitle(t *testing.T) {
	for _, c := range []struct {
		b    []byte
		want string
	}{
		{groupDescriptor("Example Domain.url"), "Example Domain"},
		{groupDescriptor("Straße – Wikipedia.URL", "other.url"), "Straße – Wikipedia"},
		{groupDescriptor("notes.txt"), "notes.txt"},
		{groupDescriptor(), ""},
		{[]byte{1, 0}, ""},
		{groupDescriptor("x.url")[:fgdHeader+fdNameOff], ""},
	} {
		if got := groupTitle(c.b); got != c.want {
			t.Errorf("groupTitle: %q, want %q", got, c.want)
		}
	}
}

func TestMozURL(t *testing.T) {
	if got := mozURL(le16("https://example.com/\nExample Domain")); got != (URL{"https://example.com/", "Example Domain"}) {
		t.Errorf("mozURL: %+v", got)
	}
	if got := mozURL(le16("https://example.com/\r\nA\nB")); got != (URL{"https://example.com/", "A"}) {
		t.Errorf("mozURL with CRLF and more lines: %+v", got)
	}
	if got := mozURL(le16("https://example.com/")); got != (URL{URL: "https://example.com/"}) {
		t.Errorf("mozURL without title: %+v", got)
	}
	if got := ansiBytes([]byte("https://a/\x00junk")); got != "https://a/" {
		t.Errorf("ansiBytes: %q", got)
	}
}

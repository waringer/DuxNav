package app

import (
	"io"
	"strings"
	"testing"
)

func stringsReader(s string) io.Reader { return strings.NewReader(s) }

func TestHexLine(t *testing.T) {
	for _, c := range []struct {
		name   string
		b      []byte
		off    int64
		digits int
		want   string
	}{
		{"full", []byte("MZ\x90\x00\x03\x00\x00\x00\x04\x00\x00\x00\xff\xff\x00\x00"), 0, 8,
			"00000000  4D 5A 90 00 03 00 00 00  04 00 00 00 FF FF 00 00  MZ..........ÿÿ.."},
		{"short", []byte("ab\x80"), 0x1F0, 8,
			"000001F0  61 62 80                                          ab€"},
		{"16 digits", []byte{0x41}, 0x123456789, 16,
			"0000000123456789  41" + strings.Repeat(" ", 48) + "A"},
		{"free bytes", []byte{0x7F, 0x81, 0x8D, 0x8F, 0x90, 0x9D, 0xA0, 0xAD, 0xE4}, 0, 8,
			"00000000  7F 81 8D 8F 90 9D A0 AD  E4                       ........ä"},
	} {
		if got := HexLine(c.b, c.off, c.digits); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
	if HexDigits(1<<32) != 8 || HexDigits(1<<32+1) != 16 {
		t.Errorf("digits %d %d", HexDigits(1<<32), HexDigits(1<<32+1))
	}
}

func TestReadTextForce(t *testing.T) {
	p, err := ReadText(stringsReader("MZ\x00\x01ab"), 1<<10, true)
	if err != nil || p.Encoding != TextUTF8 || len(p.Lines) != 1 || p.Lines[0] != "MZ··ab" {
		t.Fatalf("%v, %v, %q", err, p.Encoding, p.Lines)
	}
	p, _ = ReadText(stringsReader("MZ\x00\xe4"), 1<<10, true)
	if p.Encoding != TextWindows1252 || p.Lines[0] != "MZ·ä" {
		t.Fatalf("1252: %v, %q", p.Encoding, p.Lines)
	}
	if p, _ = ReadText(stringsReader("MZ\x00"), 1<<10, false); p.Encoding != TextBinary {
		t.Fatalf("not forced: %v", p.Encoding)
	}
}

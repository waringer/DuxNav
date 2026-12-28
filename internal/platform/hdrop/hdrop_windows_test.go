package hdrop

import (
	"encoding/binary"
	"slices"
	"testing"

	"golang.org/x/sys/windows"
)

// hdrop is a CF_HDROP block with the paths at off and data after the header.
func hdrop(off uint32, wide bool, data []byte) []byte {
	b := make([]byte, dropFilesHeader)
	binary.LittleEndian.PutUint32(b, off)
	if wide {
		b[16] = 1
	}
	return append(b, data...)
}

// wideList are units as UTF-16; NULs are written out.
func wideList(units ...uint16) []byte {
	var b []byte
	for _, c := range units {
		b = binary.LittleEndian.AppendUint16(b, c)
	}
	return b
}

func wideText(s string) []byte {
	u, err := windows.UTF16FromString(s) // with its NUL
	if err != nil {
		panic(err)
	}
	return wideList(u...)
}

func TestDecode(t *testing.T) {
	const a, b = `C:\a b\Übersicht.txt`, `D:\😀`
	two := slices.Concat(wideText(a), wideText(b), []byte{0, 0})
	half := wideList('C', ':', '\\', 0xD83D, 'x', 0, 0) // half a surrogate pair
	for _, c := range []struct {
		name string
		b    []byte
		want []string
		ok   bool
	}{
		{"two", hdrop(20, true, two), []string{a, b}, true},
		{"gap after the header", hdrop(24, true, append(make([]byte, 4), two...)), []string{a, b}, true},
		{"last NUL missing", hdrop(20, true, two[:len(two)-2]), []string{a, b}, true},
		{"rest after the end", hdrop(20, true, append(slices.Clone(two), wideText(a)...)), []string{a, b}, true},
		{"half a surrogate pair", hdrop(20, true, half), []string{windows.UTF16ToString([]uint16{'C', ':', '\\', 0xD83D, 'x'})}, true},
		{"none", hdrop(20, true, []byte{0, 0}), nil, true},
		{"nothing after the header", hdrop(20, true, nil), nil, true},
		{"ANSI", hdrop(20, false, []byte("C:\\a\x00D:\\b\x00\x00")), []string{`C:\a`, `D:\b`}, true},

		{"empty", nil, nil, false},
		{"short header", hdrop(20, true, nil)[:19], nil, false},
		{"offset in the header", hdrop(8, true, two), nil, false},
		{"offset behind the block", hdrop(1000, true, two), nil, false},
		{"largest offset", hdrop(0xFFFFFFFF, true, two), nil, false},
		{"path without end", hdrop(20, true, two[:len(two)-6]), nil, false},
		{"half a character at the end", hdrop(20, true, two[:len(two)-3]), nil, false},
		{"ANSI path without end", hdrop(20, false, []byte("C:\\a\x00D:\\b")), nil, false},
	} {
		got, ok := Decode(c.b)
		if ok != c.ok || !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, %v; want %q, %v", c.name, got, ok, c.want, c.ok)
		}
	}
	half2, _ := Decode(hdrop(20, true, half))
	if u, err := windows.UTF16FromString(half2[0]); err != nil || u[3] != 0xD83D {
		t.Errorf("half a surrogate pair became %x, %v", u, err)
	}
}

// ANSI paths are read in the code page of the system.
func TestDecodeANSI(t *testing.T) {
	const want = `C:\Größe.txt`
	u, _ := windows.UTF16FromString(want)
	var ansi []byte
	for _, c := range u[:len(u)-1] {
		if c > 0xFF {
			t.Fatal("not Latin-1")
		}
		ansi = append(ansi, byte(c)) // Latin-1 is a part of code page 1252
	}
	if acp := windows.GetACP(); acp != 1252 {
		t.Skip("code page", acp)
	}
	if got, ok := Decode(hdrop(20, false, append(ansi, 0, 0))); !ok || !slices.Equal(got, []string{want}) {
		t.Errorf("%q, %v; want %q", got, ok, want)
	}
}

// Encode writes the units of the names as they are, also half a surrogate
// pair, and Decode reads the same names again.
func TestEncode(t *testing.T) {
	half := windows.UTF16ToString([]uint16{'C', ':', '\\', 0xD83D, 'x'})
	paths := []string{`C:\a b\Ümläut.txt`, `\\server\share\x`, `D:\😀`, half}
	b, err := Encode(paths)
	if err != nil {
		t.Fatal(err)
	}
	want := hdrop(20, true, slices.Concat(wideText(paths[0]), wideText(paths[1]), wideText(paths[2]),
		wideList('C', ':', '\\', 0xD83D, 'x', 0), []byte{0, 0}))
	if !slices.Equal(b, want) {
		t.Errorf("% x, want % x", b, want)
	}
	if got, ok := Decode(b); !ok || !slices.Equal(got, paths) {
		t.Errorf("%q, %v", got, ok)
	}
	if _, err := Encode([]string{"a\x00b"}); err == nil {
		t.Error("a path with a NUL has a block")
	}
}

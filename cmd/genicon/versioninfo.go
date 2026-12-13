package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"unicode/utf16"

	"github.com/waringer/DuxNav/internal/update"
	"github.com/waringer/DuxNav/internal/version"
)

// devVersion is the product version without a release tag.
const devVersion = "dev"

// versionInfo returns the VS_VERSIONINFO resource of duxnav.exe for the
// release tag (Alpha-2026-12-13.01; "": a build without one, version
// 0.0.0.0 and "dev"), shown by Explorer under Properties → Details.
func versionInfo(tag string) ([]byte, error) {
	var n [4]uint16
	pre, product := false, devVersion
	if tag != "" {
		var ok bool
		if n, pre, ok = update.FileVersion(tag); !ok {
			return nil, fmt.Errorf("%q is no release tag (Alpha-, Beta- or Release-YYYY-MM-DD.NN)", tag)
		}
		product = tag
	}
	file := fmt.Sprintf("%d.%d.%d.%d", n[0], n[1], n[2], n[3])

	const (
		vsFFPrerelease = 0x2
		vosNTWindows32 = 0x40004
		vftApp         = 1
	)
	flags := uint32(0)
	if pre {
		flags = vsFFPrerelease
	}
	ms, ls := uint32(n[0])<<16|uint32(n[1]), uint32(n[2])<<16|uint32(n[3])
	var fixed bytes.Buffer
	binary.Write(&fixed, binary.LittleEndian, [13]uint32{
		0xFEEF04BD, 0x00010000, // signature, structure version
		ms, ls, ms, ls, // file and product version
		0x3F, flags, // flags mask, flags
		vosNTWindows32, vftApp, 0, // OS, type, subtype
		0, 0, // date
	})

	var strs [][]byte
	for _, kv := range [][2]string{
		{"CompanyName", "Holger Wolff"},
		{"FileDescription", "DuxNav"},
		{"FileVersion", file},
		{"InternalName", "duxnav"},
		{"LegalCopyright", version.Copyright},
		{"OriginalFilename", "duxnav.exe"},
		{"ProductName", "DuxNav"},
		{"ProductVersion", product},
		{"Comments", version.Tagline + ", " + version.Repo},
	} {
		v := utf16z(kv[1])
		strs = append(strs, verNode(kv[0], 1, v, uint16(len(v)/2)))
	}
	table := verNode("040904B0", 1, nil, 0, strs...)
	strInfo := verNode("StringFileInfo", 1, nil, 0, table)
	trans := verNode("Translation", 0, []byte{0x09, 0x04, 0xB0, 0x04}, 4) // en-US, Unicode
	varInfo := verNode("VarFileInfo", 1, nil, 0, trans)
	return verNode("VS_VERSION_INFO", 0, fixed.Bytes(), uint16(fixed.Len()), strInfo, varInfo), nil
}

// verNode returns a node of a version resource: wLength, wValueLength
// (valueLen: bytes, for text in WCHARs), wType (1: text), the key, the
// value and the children, each starting at a multiple of 4.
func verNode(key string, typ uint16, value []byte, valueLen uint16, children ...[]byte) []byte {
	var b bytes.Buffer
	b.Write(make([]byte, 6)) // header, filled in below
	b.Write(utf16z(key))
	pad4(&b)
	b.Write(value)
	for _, c := range children {
		pad4(&b)
		b.Write(c)
	}
	out := b.Bytes()
	binary.LittleEndian.PutUint16(out[0:], uint16(len(out)))
	binary.LittleEndian.PutUint16(out[2:], valueLen)
	binary.LittleEndian.PutUint16(out[4:], typ)
	return out
}

// utf16z returns s as UTF-16LE with a terminating zero.
func utf16z(s string) []byte {
	var b bytes.Buffer
	for _, u := range utf16.Encode([]rune(s)) {
		binary.Write(&b, binary.LittleEndian, u)
	}
	b.Write([]byte{0, 0})
	return b.Bytes()
}

// pad4 pads b with zeros to a multiple of 4 bytes.
func pad4(b *bytes.Buffer) {
	for b.Len()%4 != 0 {
		b.WriteByte(0)
	}
}

// Package hdrop reads and writes CF_HDROP, the list of files on the clipboard
// and in a drag. Names keep half a surrogate pair, which Windows allows.
package hdrop

import (
	"bytes"
	"encoding/binary"

	"golang.org/x/sys/windows"
)

// dropFilesHeader is the size of DROPFILES: DWORD pFiles (the offset of the
// paths), POINT pt, BOOL fNC, BOOL fWide.
const dropFilesHeader = 20

const cpACP = 0 // the ANSI code page of the system

// Encode returns the CF_HDROP block of paths; an error if one has a NUL.
func Encode(paths []string) ([]byte, error) {
	b := make([]byte, dropFilesHeader)
	binary.LittleEndian.PutUint32(b, dropFilesHeader)
	binary.LittleEndian.PutUint32(b[16:], 1) // fWide
	for _, p := range paths {
		u, err := windows.UTF16FromString(p) // with its NUL
		if err != nil {
			return nil, err
		}
		for _, c := range u {
			b = binary.LittleEndian.AppendUint16(b, c)
		}
	}
	return append(b, 0, 0), nil
}

// Decode returns the paths of a CF_HDROP block: DROPFILES, then the paths,
// each with its NUL, and one more NUL. The block comes from a foreign
// process, so nothing outside b is read: false if the header, the
// offset or the end of a path does not lie in it. Only the last NUL may be
// missing.
func Decode(b []byte) (paths []string, ok bool) {
	if len(b) < dropFilesHeader {
		return nil, false
	}
	off := uint64(binary.LittleEndian.Uint32(b))
	if off < dropFilesHeader || off > uint64(len(b)) {
		return nil, false
	}
	wide := binary.LittleEndian.Uint32(b[16:]) != 0
	b = b[off:]
	if !wide {
		for len(b) > 0 && b[0] != 0 {
			i := bytes.IndexByte(b, 0)
			if i < 0 {
				return nil, false
			}
			p, ok := fromANSI(b[:i])
			if !ok {
				return nil, false
			}
			paths, b = append(paths, p), b[i+1:]
		}
		return paths, true
	}
	var cur []uint16
	for ; len(b) >= 2; b = b[2:] {
		if c := binary.LittleEndian.Uint16(b); c != 0 {
			cur = append(cur, c)
			continue
		}
		if len(cur) == 0 {
			return paths, true
		}
		// Not utf16.Decode: names may have half a surrogate pair.
		paths, cur = append(paths, windows.UTF16ToString(cur)), cur[:0]
	}
	if len(cur) > 0 {
		return nil, false
	}
	return paths, true
}

// fromANSI decodes b (not empty) in the code page of the system.
func fromANSI(b []byte) (string, bool) {
	u := make([]uint16, len(b)) // never more than the bytes
	n, err := windows.MultiByteToWideChar(cpACP, 0, &b[0], int32(len(b)), &u[0], int32(len(u)))
	if err != nil {
		return "", false
	}
	return windows.UTF16ToString(u[:n]), true
}

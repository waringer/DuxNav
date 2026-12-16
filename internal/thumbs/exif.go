package thumbs

import (
	"encoding/binary"
	"io"
)

// tagOrientation is the EXIF tag of the orientation (in IFD0).
const tagOrientation = 0x0112

// jpegOrientation returns the EXIF orientation of the JPEG file r (1..8),
// 1 if it has none. It reads the markers up to the start of the image data
// (SOS), at most the first 256 KB.
func jpegOrientation(r io.ReaderAt) int {
	const limit = 256 << 10
	var hdr [4]byte
	if _, err := r.ReadAt(hdr[:2], 0); err != nil || hdr[0] != 0xFF || hdr[1] != 0xD8 {
		return 1
	}
	off := int64(2)
	for off < limit {
		if _, err := r.ReadAt(hdr[:], off); err != nil || hdr[0] != 0xFF {
			return 1
		}
		marker := hdr[1]
		if marker == 0xFF { // fill byte
			off++
			continue
		}
		if marker == 0xDA || marker == 0xD9 { // start of scan, end of image
			return 1
		}
		n := int64(binary.BigEndian.Uint16(hdr[2:]))
		if n < 2 {
			return 1
		}
		if marker == 0xE1 && n >= 8 {
			var id [6]byte
			if _, err := r.ReadAt(id[:], off+4); err == nil && string(id[:]) == "Exif\x00\x00" {
				return tiffOrientation(r, off+10, off+2+n)
			}
		}
		off += 2 + n
	}
	return 1
}

// tiffOrientation returns the orientation tag of IFD0 of the TIFF
// structure at base in r (a TIFF file, or the EXIF block of a JPEG), 1 if
// it has none or is damaged; nothing beyond end is read.
func tiffOrientation(r io.ReaderAt, base, end int64) int {
	read := func(off int64, b []byte) bool {
		if off < base || off+int64(len(b)) > end {
			return false
		}
		_, err := r.ReadAt(b, off)
		return err == nil
	}
	var hdr [8]byte
	if !read(base, hdr[:]) {
		return 1
	}
	var bo binary.ByteOrder
	switch string(hdr[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return 1
	}
	if bo.Uint16(hdr[2:]) != 42 {
		return 1
	}
	ifd := base + int64(bo.Uint32(hdr[4:]))
	var cnt [2]byte
	if !read(ifd, cnt[:]) {
		return 1
	}
	n := int(bo.Uint16(cnt[:]))
	if n > 1000 {
		return 1
	}
	var e [12]byte
	for i := range n {
		if !read(ifd+2+int64(i)*12, e[:]) {
			return 1
		}
		if bo.Uint16(e[:]) != tagOrientation {
			continue
		}
		if bo.Uint16(e[2:]) != 3 { // SHORT
			return 1
		}
		if o := int(bo.Uint16(e[8:])); o >= 1 && o <= 8 {
			return o
		}
		return 1
	}
	return 1
}

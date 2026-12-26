package thumbs

import (
	"bytes"
	"encoding/binary"
	"io"
)

// Sizes of the headers of a BMP file.
const (
	bmpFileHeader = 14
	bmpInfoHeader = 40 // BITMAPINFOHEADER; V4 has 108 bytes, V5 124
)

// imageReader returns a reader of the size bytes of r, the content of an
// image file, for the decoders. The decoder of BMP takes a file only if its
// pixels follow the headers and the palette at once and the header says so.
// For a file with a gap before the pixels, or with a wrong offset of them in
// the header, the reader leaves the gap out and corrects the offset.
func imageReader(r io.ReaderAt, size int64) io.Reader {
	if head, pixels, ok := fixBMP(r, size); ok {
		return io.MultiReader(head, io.NewSectionReader(r, pixels, size-pixels))
	}
	return io.NewSectionReader(r, 0, size)
}

// fixBMP reports whether r is a BMP file whose offset of the pixels the
// decoder does not take although the place of the pixels is clear. It
// returns the headers and the palette with the offset the decoder expects,
// and where the pixels start in r. Errors reading are left to the decoder,
// which meets them again.
func fixBMP(r io.ReaderAt, size int64) (head io.Reader, pixels int64, ok bool) {
	var b [bmpFileHeader + bmpInfoHeader]byte
	if size < int64(len(b)) {
		return nil, 0, false
	}
	if n, _ := r.ReadAt(b[:], 0); n < len(b) || string(b[:2]) != "BM" {
		return nil, 0, false
	}
	le := binary.LittleEndian
	offset := int64(le.Uint32(b[10:]))
	info := int64(le.Uint32(b[14:]))
	w, h := int64(int32(le.Uint32(b[18:]))), int64(int32(le.Uint32(b[22:])))
	bpp := int64(le.Uint16(b[28:]))
	compression := le.Uint32(b[30:])
	colors := int64(le.Uint32(b[46:]))

	if info != bmpInfoHeader && info != 108 && info != 124 {
		return nil, 0, false
	}
	// 3 is "with color masks"; the decoder takes the usual ones of V4 and V5.
	if compression != 0 && (compression != 3 || info == bmpInfoHeader) {
		return nil, 0, false
	}
	h = max(h, -h)                           // negative: from top to bottom
	if w <= 0 || h == 0 || w > maxPixels/h { // also keeps need from overflowing
		return nil, 0, false
	}
	switch bpp {
	case 1, 2, 4, 8:
		if colors == 0 {
			colors = 1 << bpp
		}
		if colors > 1<<bpp {
			return nil, 0, false
		}
	case 24, 32:
		if colors > 256 {
			return nil, 0, false
		}
	default:
		return nil, 0, false
	}

	expected := bmpFileHeader + info + 4*colors
	need := (w*bpp + 31) / 32 * 4 * h // rows are filled up to 4 bytes
	switch {
	case offset == expected:
		return nil, 0, false
	case offset < bmpFileHeader+info: // inside the headers: wrong
		pixels = expected
	case offset < expected: // inside the palette: is that shorter or the offset wrong?
		return nil, 0, false
	case offset+need <= size:
		pixels = offset
	default: // no room for the pixels there: wrong
		pixels = expected
	}
	if pixels > size {
		return nil, 0, false
	}
	fixed := make([]byte, expected)
	if n, _ := r.ReadAt(fixed, 0); n < len(fixed) {
		return nil, 0, false
	}
	le.PutUint32(fixed[10:], uint32(expected))
	return bytes.NewReader(fixed), pixels, true
}

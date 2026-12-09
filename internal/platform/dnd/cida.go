package dnd

import "encoding/binary"

// maxCIDAItems bounds the item count of a CIDA we accept.
const maxCIDAItems = 1 << 16

// validCIDA reports whether b is a well-formed CIDA ("Shell IDList Array"):
// UINT cidl; UINT aoffset[cidl+1]; offset 0 is the parent folder, the rest
// are the items. The block comes from the drag source, a foreign process,
// so everything is checked against len(b) before the shell gets to see a
// pointer into it: the header and offset array fit, every offset lies
// behind the offset array, and every ID list (a chain of SHITEMIDs, each
// starting with its size in bytes) ends with its 0 terminator inside b.
func validCIDA(b []byte) bool {
	if len(b) < 4 {
		return false
	}
	count := uint64(binary.LittleEndian.Uint32(b))
	if count == 0 || count > maxCIDAItems {
		return false
	}
	hdr := 4 + (count+1)*4
	size := uint64(len(b))
	if hdr > size {
		return false
	}
	for i := uint64(0); i <= count; i++ {
		pos := uint64(binary.LittleEndian.Uint32(b[4+4*i:]))
		if pos < hdr {
			return false
		}
		for {
			if pos+2 > size {
				return false
			}
			cb := uint64(binary.LittleEndian.Uint16(b[pos:]))
			if cb == 0 {
				break // terminator
			}
			if cb < 2 {
				return false
			}
			pos += cb
		}
	}
	return true
}

// cidaOffsets returns the offsets of a block validCIDA accepted: the
// parent folder, then the items.
func cidaOffsets(b []byte) []uint32 {
	n := binary.LittleEndian.Uint32(b) + 1
	offs := make([]uint32, n)
	for i := range offs {
		offs[i] = binary.LittleEndian.Uint32(b[4+4*i:])
	}
	return offs
}

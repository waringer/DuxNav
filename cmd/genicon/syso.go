package main

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"slices"
)

// Resource types.
const (
	rtIcon      = 3
	rtGroupIcon = 14
	rtVersion   = 16
)

// langEnUS is the language of all resources.
const langEnUS = 0x0409

// resource is one resource of the .rsrc section.
type resource struct {
	typ, id uint16
	data    []byte
}

// iconResources returns the icon of pngs (one per size of sizes): one
// RT_ICON per size and the RT_GROUP_ICON 1 that Gio loads.
func iconResources(pngs [][]byte) []resource {
	le := binary.LittleEndian
	var res []resource
	// Group icon directory (GRPICONDIR + GRPICONDIRENTRY per size).
	var grp bytes.Buffer
	binary.Write(&grp, le, [3]uint16{0, 1, uint16(len(pngs))})
	for i, s := range sizes {
		dim := byte(s)
		if s >= 256 {
			dim = 0
		}
		grp.Write([]byte{dim, dim, 0, 0})
		binary.Write(&grp, le, uint16(1))
		binary.Write(&grp, le, uint16(32))
		binary.Write(&grp, le, uint32(len(pngs[i])))
		binary.Write(&grp, le, uint16(i+1)) // RT_ICON id
		res = append(res, resource{rtIcon, uint16(i + 1), pngs[i]})
	}
	return append(res, resource{rtGroupIcon, 1, grp.Bytes()})
}

// buildSyso creates a COFF object for machine with a .rsrc section holding
// res, each in English (US). Each data entry's RVA is fixed up by the
// linker through a relocation of type relType (ADDR32NB).
func buildSyso(res []resource, machine, relType uint16) []byte {
	le := binary.LittleEndian
	// The tree lists types and ids in ascending order.
	res = slices.Clone(res)
	slices.SortStableFunc(res, func(a, b resource) int {
		return cmp.Or(cmp.Compare(a.typ, b.typ), cmp.Compare(a.id, b.id))
	})
	var types []uint16
	for _, r := range res {
		if len(types) == 0 || types[len(types)-1] != r.typ {
			types = append(types, r.typ)
		}
	}
	n := len(res)

	// Layout: root, one directory per type, one language directory per
	// resource, the data entries, the data.
	const dirHdr, dirEnt, dataEnt = 16, 8, 16
	typeOff := make(map[uint16]int)
	cur := dirHdr + len(types)*dirEnt
	for _, t := range types {
		typeOff[t] = cur
		cur += dirHdr + dirEnt*countType(res, t)
	}
	langBase := cur
	langDirSize := dirHdr + dirEnt
	dataEntBase := langBase + n*langDirSize
	align4 := func(v int) int { return (v + 3) &^ 3 }
	blobOff := make([]int, n)
	cur = dataEntBase + n*dataEnt
	for i, r := range res {
		blobOff[i] = cur
		cur = align4(cur + len(r.data))
	}

	sec := make([]byte, cur)
	put16 := func(off int, v uint16) { le.PutUint16(sec[off:], v) }
	put32 := func(off int, v uint32) { le.PutUint32(sec[off:], v) }
	dirHeader := func(off, ids int) {
		put16(off+12, 0)           // named entries
		put16(off+14, uint16(ids)) // id entries
	}
	entry := func(off int, id uint32, target int, isDir bool) {
		put32(off, id)
		t := uint32(target)
		if isDir {
			t |= 0x80000000
		}
		put32(off+4, t)
	}

	dirHeader(0, len(types))
	for i, t := range types {
		entry(dirHdr+i*dirEnt, uint32(t), typeOff[t], true)
		dirHeader(typeOff[t], countType(res, t))
	}
	var relocs []uint32
	next := make(map[uint16]int) // next entry of each type directory
	for i, r := range res {
		langOff := langBase + i*langDirSize
		entry(typeOff[r.typ]+dirHdr+next[r.typ]*dirEnt, uint32(r.id), langOff, true)
		next[r.typ]++
		dirHeader(langOff, 1)
		deOff := dataEntBase + i*dataEnt
		entry(langOff+dirHdr, langEnUS, deOff, false)
		put32(deOff, uint32(blobOff[i])) // RVA, relocated by linker
		put32(deOff+4, uint32(len(r.data)))
		put32(deOff+8, 0) // code page
		relocs = append(relocs, uint32(deOff))
		copy(sec[blobOff[i]:], r.data)
	}

	// COFF file header, section header, raw data, relocations, symbols.
	const hdrSize, secHdrSize = 20, 40
	rawPtr := hdrSize + secHdrSize
	relocPtr := rawPtr + len(sec)
	symPtr := relocPtr + 10*len(relocs)

	var out bytes.Buffer
	binary.Write(&out, le, machine)
	binary.Write(&out, le, uint16(1)) // sections
	binary.Write(&out, le, uint32(0)) // timestamp
	binary.Write(&out, le, uint32(symPtr))
	binary.Write(&out, le, uint32(1)) // symbols
	binary.Write(&out, le, uint16(0)) // optional header
	binary.Write(&out, le, uint16(0)) // characteristics

	out.Write([]byte{'.', 'r', 's', 'r', 'c', 0, 0, 0})
	binary.Write(&out, le, uint32(0)) // virtual size
	binary.Write(&out, le, uint32(0)) // virtual address
	binary.Write(&out, le, uint32(len(sec)))
	binary.Write(&out, le, uint32(rawPtr))
	binary.Write(&out, le, uint32(relocPtr))
	binary.Write(&out, le, uint32(0)) // line numbers
	binary.Write(&out, le, uint16(len(relocs)))
	binary.Write(&out, le, uint16(0))
	binary.Write(&out, le, uint32(0xC0000040)) // initialized data, read, write

	out.Write(sec)
	for _, r := range relocs {
		binary.Write(&out, le, r)         // address within section
		binary.Write(&out, le, uint32(0)) // symbol index of .rsrc
		binary.Write(&out, le, relType)
	}

	out.Write([]byte{'.', 'r', 's', 'r', 'c', 0, 0, 0})
	binary.Write(&out, le, uint32(0)) // value
	binary.Write(&out, le, int16(1))  // section number
	binary.Write(&out, le, uint16(0)) // type
	out.WriteByte(3)                  // IMAGE_SYM_CLASS_STATIC
	out.WriteByte(0)                  // aux symbols
	binary.Write(&out, le, uint32(4)) // empty string table
	return out.Bytes()
}

// countType returns the number of resources of type t in res.
func countType(res []resource, t uint16) int {
	n := 0
	for _, r := range res {
		if r.typ == t {
			n++
		}
	}
	return n
}

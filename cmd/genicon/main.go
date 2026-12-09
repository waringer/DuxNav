// Command genicon renders the DuxNav application icon (a "D" made of two
// lister panes with a navigation chevron) and writes
//
//   - assets/icon/duxnav.ico         multi-size icon (PNG-compressed entries)
//   - assets/icon/duxnav-<size>.png  single PNGs for docs and packaging
//   - cmd/duxnav/duxnav_windows_<arch>.syso  Windows resource objects (amd64
//     and arm64) that the Go linker embeds; Gio loads icon group 1 for
//     window and taskbar.
//
// The geometry mirrors assets/icon/duxnav.svg (180x180 design grid). Run
// from the repository root: go run ./cmd/genicon
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

var sizes = []int{16, 24, 32, 48, 64, 128, 256}

// Design colours (non-premultiplied).
var (
	colBG      = color.NRGBA{0x6D, 0x28, 0xD9, 0xFF}
	colPane    = color.NRGBA{0xFF, 0xFF, 0xFF, 0xFF}
	colBowl    = color.NRGBA{0xFB, 0xBF, 0x24, 0xFF}
	colChevron = color.NRGBA{0x6D, 0x28, 0xD9, 0xFF}
)

func main() {
	outDir := flag.String("out", filepath.Join("assets", "icon"), "output directory for ico and png files")
	sysoDir := flag.String("sysodir", filepath.Join("cmd", "duxnav"), "output directory of the Windows resource objects")
	flag.Parse()

	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		fatal(err)
	}

	pngs := make([][]byte, len(sizes))
	for i, s := range sizes {
		var buf bytes.Buffer
		if err := png.Encode(&buf, render(s)); err != nil {
			fatal(err)
		}
		pngs[i] = buf.Bytes()
	}

	// Stand-alone PNGs: the largest ico size plus a 512 px preview.
	writeFile(filepath.Join(*outDir, "duxnav-256.png"), pngs[len(pngs)-1])
	var big bytes.Buffer
	if err := png.Encode(&big, render(512)); err != nil {
		fatal(err)
	}
	writeFile(filepath.Join(*outDir, "duxnav-512.png"), big.Bytes())

	writeFile(filepath.Join(*outDir, "duxnav.ico"), buildICO(pngs))
	for _, a := range sysoArchs {
		writeFile(filepath.Join(*sysoDir, "duxnav_windows_"+a.name+".syso"), buildSyso(pngs, a.machine, a.relType))
	}
	fmt.Println("icon written to", *outDir, "and", *sysoDir)
}

// sysoArchs are the architectures that get a resource object: the COFF
// machine type and the relocation type for an image-relative 32-bit address.
var sysoArchs = []struct {
	name             string
	machine, relType uint16
}{
	{"amd64", 0x8664, 3}, // IMAGE_FILE_MACHINE_AMD64, IMAGE_REL_AMD64_ADDR32NB
	{"arm64", 0xAA64, 2}, // IMAGE_FILE_MACHINE_ARM64, IMAGE_REL_ARM64_ADDR32NB
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "genicon:", err)
	os.Exit(1)
}

func writeFile(path string, data []byte) {
	if err := os.WriteFile(path, data, 0o644); err != nil {
		fatal(err)
	}
}

// --- rendering --------------------------------------------------------------

// shade returns the colour at design coordinates (x, y) in the 180x180 grid
// and whether the point is covered at all.
func shade(x, y float64) (color.NRGBA, bool) {
	if !inRoundRect(x, y, 0, 0, 180, 180, 40) {
		return color.NRGBA{}, false
	}
	c := colBG
	if inRoundRect(x, y, 40, 40, 44, 100, 9) {
		c = colPane
	}
	// Bowl of the D: a short straight part joined to a half disc.
	if (x >= 92 && x <= 98 && y >= 40 && y <= 140) || (x > 98 && math.Hypot(x-98, y-90) <= 50) {
		c = colBowl
	}
	// Navigation chevron inside the bowl.
	d := math.Min(distSeg(x, y, 108, 72, 130, 90), distSeg(x, y, 130, 90, 108, 108))
	if d <= 6 {
		c = colChevron
	}
	return c, true
}

func inRoundRect(x, y, rx, ry, w, h, r float64) bool {
	if x < rx || x > rx+w || y < ry || y > ry+h {
		return false
	}
	// Distance to the nearest corner circle centre.
	cx := math.Min(math.Max(x, rx+r), rx+w-r)
	cy := math.Min(math.Max(y, ry+r), ry+h-r)
	return math.Hypot(x-cx, y-cy) <= r
}

func distSeg(px, py, ax, ay, bx, by float64) float64 {
	dx, dy := bx-ax, by-ay
	t := ((px-ax)*dx + (py-ay)*dy) / (dx*dx + dy*dy)
	t = math.Max(0, math.Min(1, t))
	return math.Hypot(px-(ax+t*dx), py-(ay+t*dy))
}

// render rasterizes the icon at size x size using an 8x8 supersampling grid.
func render(size int) *image.NRGBA {
	const ss = 8
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	scale := 180 / float64(size)
	for py := 0; py < size; py++ {
		for px := 0; px < size; px++ {
			var r, g, b, a float64
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					x := (float64(px) + (float64(sx)+0.5)/ss) * scale
					y := (float64(py) + (float64(sy)+0.5)/ss) * scale
					if c, ok := shade(x, y); ok {
						r += float64(c.R)
						g += float64(c.G)
						b += float64(c.B)
						a += 255
					}
				}
			}
			n := float64(ss * ss)
			if a == 0 {
				continue
			}
			// Colours were summed only over covered samples, so r/g/b divided
			// by coverage count gives the straight (non-premultiplied) value.
			covered := a / 255
			img.SetNRGBA(px, py, color.NRGBA{
				R: uint8(math.Round(r / covered)),
				G: uint8(math.Round(g / covered)),
				B: uint8(math.Round(b / covered)),
				A: uint8(math.Round(a / n)),
			})
		}
	}
	return img
}

// --- .ico -------------------------------------------------------------------

func buildICO(pngs [][]byte) []byte {
	var b bytes.Buffer
	le := binary.LittleEndian
	binary.Write(&b, le, [3]uint16{0, 1, uint16(len(pngs))})
	offset := 6 + 16*len(pngs)
	for i, s := range sizes {
		dim := byte(s)
		if s >= 256 {
			dim = 0
		}
		b.Write([]byte{dim, dim, 0, 0})
		binary.Write(&b, le, uint16(1))  // planes
		binary.Write(&b, le, uint16(32)) // bit count
		binary.Write(&b, le, uint32(len(pngs[i])))
		binary.Write(&b, le, uint32(offset))
		offset += len(pngs[i])
	}
	for _, p := range pngs {
		b.Write(p)
	}
	return b.Bytes()
}

// --- .syso ------------------------------------------------------------------

const (
	rtIcon      = 3
	rtGroupIcon = 14
)

// buildSyso creates a COFF object for machine with a .rsrc section holding
// one RT_GROUP_ICON (id 1) and one RT_ICON per size. Each data entry's RVA
// is fixed up by the linker through a relocation of type relType (ADDR32NB).
func buildSyso(pngs [][]byte, machine, relType uint16) []byte {
	le := binary.LittleEndian
	n := len(pngs)

	// Group icon directory (GRPICONDIR + GRPICONDIRENTRY per size).
	var grp bytes.Buffer
	binary.Write(&grp, le, [3]uint16{0, 1, uint16(n)})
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
	}

	// Layout of the resource tree.
	const dirHdr, dirEnt, dataEnt = 16, 8, 16
	rootOff := 0
	iconTypeOff := rootOff + dirHdr + 2*dirEnt
	groupTypeOff := iconTypeOff + dirHdr + n*dirEnt
	langBase := groupTypeOff + dirHdr + dirEnt // n icon lang dirs + 1 group lang dir
	langDirSize := dirHdr + dirEnt
	dataEntBase := langBase + (n+1)*langDirSize
	blobBase := dataEntBase + (n+1)*dataEnt

	align4 := func(v int) int { return (v + 3) &^ 3 }

	// Blob offsets: icons first, then the group directory.
	blobs := make([][]byte, 0, n+1)
	blobs = append(blobs, pngs...)
	blobs = append(blobs, grp.Bytes())
	blobOff := make([]int, len(blobs))
	cur := blobBase
	for i, bl := range blobs {
		blobOff[i] = cur
		cur = align4(cur + len(bl))
	}
	total := cur

	sec := make([]byte, total)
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

	// Root: RT_ICON, RT_GROUP_ICON (ascending ids).
	dirHeader(rootOff, 2)
	entry(rootOff+dirHdr, rtIcon, iconTypeOff, true)
	entry(rootOff+dirHdr+dirEnt, rtGroupIcon, groupTypeOff, true)

	// Type directories and language directories.
	dirHeader(iconTypeOff, n)
	for i := 0; i < n; i++ {
		langOff := langBase + i*langDirSize
		entry(iconTypeOff+dirHdr+i*dirEnt, uint32(i+1), langOff, true)
	}
	dirHeader(groupTypeOff, 1)
	groupLangOff := langBase + n*langDirSize
	entry(groupTypeOff+dirHdr, 1, groupLangOff, true)

	var relocs []uint32
	for i := 0; i <= n; i++ {
		langOff := langBase + i*langDirSize
		dirHeader(langOff, 1)
		deOff := dataEntBase + i*dataEnt
		entry(langOff+dirHdr, 0x0409, deOff, false) // language: en-US
		put32(deOff, uint32(blobOff[i]))            // RVA, relocated by linker
		put32(deOff+4, uint32(len(blobs[i])))
		put32(deOff+8, 0) // code page
		relocs = append(relocs, uint32(deOff))
		copy(sec[blobOff[i]:], blobs[i])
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

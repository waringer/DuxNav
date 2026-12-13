// Command genicon renders the DuxNav application icon (a "D" made of two
// lister panes with a navigation chevron) and writes
//
//   - assets/icon/duxnav.ico         multi-size icon (PNG-compressed entries)
//   - assets/icon/duxnav-<size>.png  single PNGs for docs and packaging
//   - cmd/duxnav/duxnav_windows_<arch>.syso  Windows resource objects (amd64
//     and arm64) that the Go linker embeds; Gio loads icon group 1 for
//     window and taskbar. They also hold the version information that
//     Explorer shows under Properties → Details.
//
// The geometry mirrors assets/icon/duxnav.svg (180x180 design grid). Run
// from the repository root: go run ./cmd/genicon
//
// Flags:
//
//	-version Alpha-2026-12-13.01  version information of a release build
//	                              (without: product version dev, 0.0.0.0)
//	-sysoonly                     write only the resource objects
//
// A release build runs go run ./cmd/genicon -sysoonly -version <tag>
// before go build; the resource objects in Git stay without a version.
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
	tag := flag.String("version", "", "release tag for the version information (Alpha-2026-12-13.01); none: dev, 0.0.0.0")
	sysoOnly := flag.Bool("sysoonly", false, "write only the Windows resource objects, not the ico and png files")
	flag.Parse()

	pngs, err := iconPNGs()
	if err != nil {
		fatal(err)
	}
	sysos, err := buildSysos(pngs, *tag)
	if err != nil {
		fatal(err)
	}
	for name, b := range sysos {
		writeFile(filepath.Join(*sysoDir, name), b)
	}
	if *sysoOnly {
		fmt.Println("resource objects written to", *sysoDir)
		return
	}

	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		fatal(err)
	}
	// Stand-alone PNGs: the largest ico size plus a 512 px preview.
	writeFile(filepath.Join(*outDir, "duxnav-256.png"), pngs[len(pngs)-1])
	var big bytes.Buffer
	if err := png.Encode(&big, render(512)); err != nil {
		fatal(err)
	}
	writeFile(filepath.Join(*outDir, "duxnav-512.png"), big.Bytes())
	writeFile(filepath.Join(*outDir, "duxnav.ico"), buildICO(pngs))
	fmt.Println("icon written to", *outDir, "and", *sysoDir)
}

// iconPNGs returns the icon as PNG in each size of sizes.
func iconPNGs() ([][]byte, error) {
	pngs := make([][]byte, len(sizes))
	for i, s := range sizes {
		var buf bytes.Buffer
		if err := png.Encode(&buf, render(s)); err != nil {
			return nil, err
		}
		pngs[i] = buf.Bytes()
	}
	return pngs, nil
}

// buildSysos returns the resource objects by file name, one per entry of
// sysoArchs, with the icon of pngs and the version information of tag.
func buildSysos(pngs [][]byte, tag string) (map[string][]byte, error) {
	vi, err := versionInfo(tag)
	if err != nil {
		return nil, err
	}
	res := append(iconResources(pngs), resource{rtVersion, 1, vi})
	out := make(map[string][]byte)
	for _, a := range sysoArchs {
		out["duxnav_windows_"+a.name+".syso"] = buildSyso(res, a.machine, a.relType)
	}
	return out, nil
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

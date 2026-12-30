//go:build windows

package platform

import (
	"errors"
	"image"
	"image/draw"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/platform/com"
	"github.com/waringer/DuxNav/internal/platform/winpath"
)

var (
	shell32            = windows.NewLazySystemDLL("shell32.dll")
	procSHGetFileInfoW = shell32.NewProc("SHGetFileInfoW")
	procSHGetImageList = shell32.NewProc("SHGetImageList")

	procSHParseDisplayName = shell32.NewProc("SHParseDisplayName")

	user32          = windows.NewLazySystemDLL("user32.dll")
	procGetIconInfo = user32.NewProc("GetIconInfo")
	procDestroyIcon = user32.NewProc("DestroyIcon")
	procGetDC       = user32.NewProc("GetDC")
	procReleaseDC   = user32.NewProc("ReleaseDC")

	gdi32            = windows.NewLazySystemDLL("gdi32.dll")
	procGetDIBits    = gdi32.NewProc("GetDIBits")
	procGetObjectW   = gdi32.NewProc("GetObjectW")
	procDeleteObject = gdi32.NewProc("DeleteObject")

	iidIImageList = com.GUID{Data1: 0x46EB5926, Data2: 0x582E, Data3: 0x4017, Data4: [8]byte{0x9F, 0xDF, 0xE8, 0x99, 0x8D, 0xAA, 0x09, 0x50}}
)

const (
	shgfiIcon              = 0x000000100
	shgfiSysIconIndex      = 0x000004000
	shgfiSmallIcon         = 0x000000001
	shgfiUseFileAttributes = 0x000000010
	shgfiOverlayIndex      = 0x000000040
	shgfiPIDL              = 0x000000008

	fileAttributeDirectory = 0x10
	fileAttributeNormal    = 0x80

	ildTransparent = 0x1
)

// System image lists from small to large (SHIL_SMALL, SHIL_LARGE,
// SHIL_EXTRALARGE, SHIL_JUMBO). The jumbo list (256 px) is only taken for
// more than 48 px (the icon views); types without a 256 px icon get a
// small one centred in it there, as in Explorer.
var imageLists = [...]int{1, 0, 2, 4}

type shFileInfo struct {
	hIcon         uintptr
	iIcon         int32
	dwAttributes  uint32
	szDisplayName [260]uint16
	szTypeName    [80]uint16
}

// IconThread prepares the calling goroutine for IconIndex and IconImage: it
// locks it to its OS thread and makes that a COM apartment. Call the
// returned function when the goroutine is done with icons.
func IconThread() (func(), error) {
	runtime.LockOSThread()
	done, err := com.InitSTA()
	if err != nil {
		runtime.UnlockOSThread()
		return nil, err
	}
	// The first call sets up the system image list. Threads calling at the
	// same time failed then, and kept failing.
	iconInit.Do(func() { IconIndex("x", true, false) }) //i18n:skip a file name
	return func() {
		done()
		runtime.UnlockOSThread()
	}, nil
}

var iconInit sync.Once

// IconIndex returns the shell icon of path, without overlay. With real false
// only the name (its extension) and dir are used and the file system is not
// touched: the icon of the type. With real true the item itself is asked,
// for icons that differ per file (programs, shortcuts, folders with their
// own icon). A path starting with "::" names a shell object by CLSID
// (::{20D04FE0-3AEA-1069-A2D8-08002B30309D} is This PC); it is always asked
// as the item itself. The shell cannot ask an item like "foo.": it gets the
// icon of its type.
func IconIndex(path string, dir, real bool) (IconID, error) {
	if real && winpath.Inexact(path) {
		if !dir { // the caller does not know, or it is a file
			fi, err := winpath.Stat(path)
			if err != nil {
				return 0, err
			}
			dir = fi.IsDir()
		}
		path, real = "x"+strings.TrimRight(filepath.Base(path), ". "), false //i18n:skip a file name
	}
	flags := uintptr(shgfiSysIconIndex | shgfiSmallIcon)
	var attr uintptr
	if !real {
		flags |= shgfiUseFileAttributes
		attr = fileAttributeNormal
		if dir {
			attr = fileAttributeDirectory
		}
	}
	return fileInfoIcon(path, attr, flags)
}

// IconOverlay returns the shell icon of the item path as IconIndex does,
// with its overlay (the shortcut arrow, the marks of cloud storage). It asks
// the overlay handlers, other programs' code, which may take long or hang;
// IconIndex does not. For an item the shell cannot ask it returns 0.
func IconOverlay(path string) (IconID, error) {
	if winpath.Inexact(path) {
		return 0, nil
	}
	// The overlay index needs SHGFI_ICON as well.
	return fileInfoIcon(path, 0, shgfiSysIconIndex|shgfiSmallIcon|shgfiIcon|shgfiOverlayIndex)
}

// fileInfoIcon asks SHGetFileInfo for the icon index of path with flags.
func fileInfoIcon(path string, attr, flags uintptr) (IconID, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	var sfi shFileInfo
	item := uintptr(unsafe.Pointer(p))
	if strings.HasPrefix(path, "::") {
		// A shell object such as This PC: by its item ID list.
		var pidl unsafe.Pointer
		var sfgao uint32
		hr, _, _ := procSHParseDisplayName.Call(item, 0, uintptr(unsafe.Pointer(&pidl)), 0, uintptr(unsafe.Pointer(&sfgao)))
		if err := com.Check("SHParseDisplayName", hr); err != nil {
			return 0, err
		}
		defer com.Free(pidl)
		item = uintptr(pidl)
		flags |= shgfiPIDL
	}
	r, _, _ := procSHGetFileInfoW.Call(item, attr, uintptr(unsafe.Pointer(&sfi)), unsafe.Sizeof(sfi), flags)
	runtime.KeepAlive(p)
	if sfi.hIcon != 0 {
		procDestroyIcon.Call(sfi.hIcon)
	}
	if r == 0 {
		return 0, errors.New("SHGetFileInfo failed")
	}
	return IconID(uint32(sfi.iIcon)), nil
}

// IconImage draws icon id at the smallest size of the system image lists
// that is at least px (else the largest). The result may differ from px;
// the caller scales it.
func IconImage(id IconID, px int) (*image.NRGBA, error) {
	var list unsafe.Pointer
	for _, shil := range imageLists {
		var l unsafe.Pointer
		hr, _, _ := procSHGetImageList.Call(uintptr(shil), uintptr(unsafe.Pointer(&iidIImageList)), uintptr(unsafe.Pointer(&l)))
		if com.Check("SHGetImageList", hr) != nil || l == nil {
			continue
		}
		if list != nil {
			com.Release(list)
		}
		list = l
		var cx, cy int32
		// IImageList::GetIconSize(int *cx, int *cy)
		if com.Call(l, 16, uintptr(unsafe.Pointer(&cx)), uintptr(unsafe.Pointer(&cy))) == 0 && int(cx) >= px {
			break
		}
	}
	if list == nil {
		return nil, errors.New("no system image list")
	}
	defer com.Release(list)
	var hicon uintptr
	flags := uintptr(ildTransparent) | uintptr(id.Overlay())<<8 // INDEXTOOVERLAYMASK
	// IImageList::GetIcon(int i, UINT flags, HICON *picon)
	if err := com.Check("IImageList.GetIcon", com.Call(list, 10, uintptr(id.Index()), flags, uintptr(unsafe.Pointer(&hicon)))); err != nil {
		return nil, err
	}
	defer procDestroyIcon.Call(hicon)
	img, err := iconBitmap(hicon)
	if err != nil {
		return nil, err
	}
	return centreSmall(img, px), nil
}

// smallIconMax is the largest icon size that is not in the jumbo list by
// itself.
const smallIconMax = 48

// centreSmall fixes icons without a large version in the jumbo list:
// Windows puts them at their own size into its top left corner. Such an
// image comes back as px×px with the small icon centred at its own size,
// as Explorer shows it; any other image is returned as it is.
func centreSmall(img *image.NRGBA, px int) *image.NRGBA {
	b := img.Bounds()
	if b.Dx() <= smallIconMax || px <= smallIconMax || px > b.Dx() {
		return img
	}
	// The visible pixels must all lie in the top left corner.
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if (x-b.Min.X >= smallIconMax || y-b.Min.Y >= smallIconMax) && img.NRGBAAt(x, y).A != 0 {
				return img
			}
		}
	}
	out := image.NewNRGBA(image.Rect(0, 0, px, px))
	at := image.Pt((px-smallIconMax)/2, (px-smallIconMax)/2)
	draw.Draw(out, image.Rectangle{Min: at, Max: at.Add(image.Pt(smallIconMax, smallIconMax))}, img, b.Min, draw.Src)
	return out
}

type iconInfo struct {
	fIcon              int32
	xHotspot, yHotspot uint32
	hbmMask, hbmColor  uintptr
}

type bitmap struct {
	bmType, bmWidth, bmHeight, bmWidthBytes int32
	bmPlanes, bmBitsPixel                   uint16
	bmBits                                  uintptr
}

type bitmapInfo struct {
	biSize                     uint32
	biWidth, biHeight          int32
	biPlanes, biBitCount       uint16
	biCompression, biSizeImage uint32
	biXPelsPerMeter            int32
	biYPelsPerMeter            int32
	biClrUsed, biClrImportant  uint32
	colors                     [4]uint32 // room for a color table GetDIBits may write
}

// iconBitmap converts an icon to straight-alpha RGBA. Icons without alpha
// channel get their transparency from the mask.
func iconBitmap(hicon uintptr) (*image.NRGBA, error) {
	var ii iconInfo
	if r, _, err := procGetIconInfo.Call(hicon, uintptr(unsafe.Pointer(&ii))); r == 0 {
		return nil, err
	}
	defer procDeleteObject.Call(ii.hbmMask)
	if ii.hbmColor == 0 {
		return nil, errors.New("monochrome icon")
	}
	defer procDeleteObject.Call(ii.hbmColor)
	var bm bitmap
	if r, _, _ := procGetObjectW.Call(ii.hbmColor, unsafe.Sizeof(bm), uintptr(unsafe.Pointer(&bm))); r == 0 {
		return nil, errors.New("GetObject failed")
	}
	w, h := int(bm.bmWidth), int(bm.bmHeight)
	if w <= 0 || h <= 0 {
		return nil, errors.New("empty icon")
	}
	dc, _, _ := procGetDC.Call(0)
	if dc == 0 {
		return nil, errors.New("GetDC failed")
	}
	defer procReleaseDC.Call(0, dc)
	color, err := dibits(dc, ii.hbmColor, w, h)
	if err != nil {
		return nil, err
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	alpha := false
	for i := 3; i < len(color); i += 4 {
		if color[i] != 0 {
			alpha = true
			break
		}
	}
	var mask []byte
	if !alpha {
		if mask, err = dibits(dc, ii.hbmMask, w, h); err != nil {
			return nil, err
		}
	}
	for i := 0; i < len(color); i += 4 {
		a := color[i+3]
		if !alpha {
			a = 0xff
			if mask[i] != 0 { // white in the AND mask: transparent
				a = 0
			}
		}
		img.Pix[i+0] = color[i+2]
		img.Pix[i+1] = color[i+1]
		img.Pix[i+2] = color[i+0]
		img.Pix[i+3] = a
	}
	return img, nil
}

// dibits reads bitmap hbm as top-down 32 bpp BGRA.
func dibits(dc, hbm uintptr, w, h int) ([]byte, error) {
	bi := bitmapInfo{biWidth: int32(w), biHeight: -int32(h), biPlanes: 1, biBitCount: 32}
	bi.biSize = 40
	buf := make([]byte, w*h*4)
	const dibRGBColors = 0
	if r, _, _ := procGetDIBits.Call(dc, hbm, 0, uintptr(h), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&bi)), dibRGBColors); r == 0 {
		return nil, errors.New("GetDIBits failed")
	}
	return buf, nil
}

//go:build windows

package platform

import (
	"errors"
	"image"
	"unsafe"
)

// MenuBitmap copies the bitmap of a menu item (MENUITEMINFO.hbmpItem) into a
// premultiplied RGBA image, as Gio takes it. Menu bitmaps are usually
// premultiplied 32 bpp already; others are converted, and bitmaps without
// alpha channel count as opaque. The caller keeps the bitmap.
func MenuBitmap(hbm uintptr) (*image.RGBA, error) {
	var bm bitmap
	if r, _, _ := procGetObjectW.Call(hbm, unsafe.Sizeof(bm), uintptr(unsafe.Pointer(&bm))); r == 0 {
		return nil, errors.New("GetObject failed")
	}
	w, h := int(bm.bmWidth), int(bm.bmHeight)
	if h < 0 {
		h = -h
	}
	if w <= 0 || h <= 0 {
		return nil, errors.New("empty bitmap")
	}
	dc, _, _ := procGetDC.Call(0)
	if dc == 0 {
		return nil, errors.New("GetDC failed")
	}
	defer procReleaseDC.Call(0, dc)
	px, err := dibits(dc, hbm, w, h)
	if err != nil {
		return nil, err
	}
	return menuPixels(px, w, h), nil
}

// menuPixels turns top-down BGRA px into premultiplied RGBA.
func menuPixels(px []byte, w, h int) *image.RGBA {
	alpha, straight := false, false
	for i := 0; i < len(px); i += 4 {
		a := px[i+3]
		if a != 0 {
			alpha = true
		}
		if px[i] > a || px[i+1] > a || px[i+2] > a {
			straight = true // a color above its alpha: not premultiplied
		}
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(px); i += 4 {
		b, g, r, a := uint32(px[i]), uint32(px[i+1]), uint32(px[i+2]), uint32(px[i+3])
		switch {
		case !alpha:
			a = 0xff
		case straight:
			r, g, b = r*a/0xff, g*a/0xff, b*a/0xff
		}
		img.Pix[i+0], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = uint8(r), uint8(g), uint8(b), uint8(a)
	}
	return img
}

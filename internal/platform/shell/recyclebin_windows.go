//go:build windows

package shell

import (
	"context"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/platform/com"
)

// RecycleBinPath is the parsing name of the recycle bin.
const RecycleBinPath = "::{645FF040-5081-101B-9F08-00AA002F954E}"

var (
	shlwapi          = syscall.NewLazyDLL("shlwapi.dll")
	procStrRetToStrW = shlwapi.NewProc("StrRetToStrW")
)

// IShellFolder::EnumObjects flags and GetDisplayNameOf flags.
const (
	shcontfFolders       = 0x20
	shcontfNonFolders    = 0x40
	shcontfIncludeHidden = 0x80
	shgdnForParsing      = 0x8000
)

// strRet is STRRET: a type and a union of a wide string pointer, an offset
// and a 260 byte ANSI buffer.
type strRet struct {
	uType uint32
	_     uint32
	data  [264]byte
}

// binPatience is how long reading the recycle bin may go without an item and
// how soon its worker is free for the next once ctx ended. Reading changes
// nothing, so a call that hangs may be repeated.
var binPatience = patience{idle: 10 * time.Second, giveUp: 2 * time.Second}

// RecycleBin lists the items of the recycle bin of all drives: the path of
// each item in the bin (the `$R…` file or folder). It blocks until done, ctx
// ended, or the shell stopped responding (ErrNotResponding).
func (l *Lane) RecycleBin(ctx context.Context) ([]string, error) {
	return l.recycleBin(ctx, recycleBin)
}

func (l *Lane) recycleBin(ctx context.Context, read func(context.Context, func()) ([]string, error)) ([]string, error) {
	type result struct {
		paths []string
		err   error
	}
	ch := make(chan result, 1)
	if err := l.run(ctx, binPatience, func(ctx context.Context, progress func()) {
		p, err := read(ctx, progress)
		ch <- result{p, err}
	}); err != nil {
		return nil, err
	}
	r := <-ch
	return r.paths, r.err
}

// recycleBin reports each item to progress.
func recycleBin(ctx context.Context, progress func()) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	pidl, err := parse(RecycleBinPath)
	if err != nil {
		return nil, err
	}
	defer com.Free(pidl)
	var psf unsafe.Pointer
	hr, _, _ := procSHBindToObject.Call(0, uintptr(pidl), 0, uintptr(unsafe.Pointer(&com.IIDIShellFolder)), uintptr(unsafe.Pointer(&psf)))
	if err := com.Check("SHBindToObject", hr); err != nil {
		return nil, err
	}
	defer com.Release(psf)
	// IShellFolder::EnumObjects(hwnd, grfFlags, ppenumIDList); S_FALSE and
	// no enumerator for an empty folder.
	var enum unsafe.Pointer
	hr = com.Call(psf, 4, 0, shcontfFolders|shcontfNonFolders|shcontfIncludeHidden, uintptr(unsafe.Pointer(&enum)))
	if err := com.Check("EnumObjects", hr); err != nil {
		return nil, err
	}
	if enum == nil {
		return nil, nil
	}
	defer com.Release(enum)
	var out []string
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		// IEnumIDList::Next(celt, rgelt, pceltFetched)
		var child unsafe.Pointer
		var n uint32
		hr := com.Call(enum, 3, 1, uintptr(unsafe.Pointer(&child)), uintptr(unsafe.Pointer(&n)))
		if err := com.Check("IEnumIDList.Next", hr); err != nil {
			return nil, err
		}
		if hr != 0 || n == 0 {
			return out, nil
		}
		p, err := displayName(psf, child, shgdnForParsing)
		com.Free(child)
		if err != nil {
			return nil, err
		}
		if filepath.IsAbs(p) { // the bin of a drive; skip anything else
			out = append(out, p)
		}
		progress()
	}
}

// displayName is IShellFolder::GetDisplayNameOf for the child pidl.
func displayName(psf, child unsafe.Pointer, flags uintptr) (string, error) {
	var sr strRet
	hr := com.Call(psf, 11, uintptr(child), flags, uintptr(unsafe.Pointer(&sr)))
	if err := com.Check("GetDisplayNameOf", hr); err != nil {
		return "", err
	}
	var s *uint16
	hr, _, _ = procStrRetToStrW.Call(uintptr(unsafe.Pointer(&sr)), uintptr(child), uintptr(unsafe.Pointer(&s)))
	if err := com.Check("StrRetToStr", hr); err != nil {
		return "", err
	}
	defer com.Free(unsafe.Pointer(s))
	return windows.UTF16PtrToString(s), nil
}

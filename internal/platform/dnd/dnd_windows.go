//go:build windows

package dnd

import (
	"encoding/binary"
	"fmt"
	"image"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform/com"
	"github.com/waringer/DuxNav/internal/platform/hdrop"
)

var (
	ole32                = syscall.NewLazyDLL("ole32.dll")
	procOleInitialize    = ole32.NewProc("OleInitialize")
	procRegisterDragDrop = ole32.NewProc("RegisterDragDrop")
	procReleaseStgMedium = ole32.NewProc("ReleaseStgMedium")

	shell32                 = syscall.NewLazyDLL("shell32.dll")
	procILCombine           = shell32.NewProc("ILCombine")
	procILFree              = shell32.NewProc("ILFree")
	procSHGetNameFromIDList = shell32.NewProc("SHGetNameFromIDList")

	user32                      = syscall.NewLazyDLL("user32.dll")
	procScreenToClient          = user32.NewProc("ScreenToClient")
	procGetMessage              = user32.NewProc("GetMessageW")
	procRegisterClipboardFormat = user32.NewProc("RegisterClipboardFormatW")
	procGetClipboardFormatName  = user32.NewProc("GetClipboardFormatNameW")

	kernel32         = syscall.NewLazyDLL("kernel32.dll")
	procGlobalAlloc  = kernel32.NewProc("GlobalAlloc")
	procGlobalLock   = kernel32.NewProc("GlobalLock")
	procGlobalUnlock = kernel32.NewProc("GlobalUnlock")
	procGlobalFree   = kernel32.NewProc("GlobalFree")
	procGlobalSize   = kernel32.NewProc("GlobalSize")
)

var (
	iidIDropTarget       = com.GUID{Data1: 0x00000122, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	clsidDragDropHelper  = com.GUID{Data1: 0x4657278A, Data2: 0x411B, Data3: 0x11D2, Data4: [8]byte{0x83, 0x9A, 0x00, 0xC0, 0x4F, 0xD9, 0x18, 0xD0}}
	iidIDropTargetHelper = com.GUID{Data1: 0x4657278B, Data2: 0x411B, Data3: 0x11D2, Data4: [8]byte{0x83, 0x9A, 0x00, 0xC0, 0x4F, 0xD9, 0x18, 0xD0}}
)

const (
	cfHDROP         = 15
	dvaspectContent = 1
	tymedHGlobal    = 1
	gmemMoveable    = 0x2
	eNoInterface    = 0x80004002

	sigdnDesktopAbsoluteParsing = 0x80028000

	mkRButton = 0x02
	mkShift   = 0x04
	mkControl = 0x08
	mkAlt     = 0x20
)

type formatEtc struct {
	cfFormat uint16
	ptd      uintptr
	dwAspect uint32
	lindex   int32
	tymed    uint32
}

type stgMedium struct {
	tymed          uint32
	handle         uintptr
	pUnkForRelease uintptr
}

type point struct{ X, Y int32 }

// dropTarget is an IDropTarget implemented in Go, one per window.
type dropTarget struct {
	vtbl   *[7]uintptr // must stay the first field: the COM object pointer
	hwnd   uintptr
	t      Target
	helper unsafe.Pointer // IDropTargetHelper (the drag image); may be nil

	// Only used on the drop thread.
	paths    []string
	linkOnly bool // paths are servers without a file system path: link only
	url      URL  // without paths: a link from a browser (URL.URL empty if none)
	right    bool
	data     unsafe.Pointer // the data object of the drag (AddRef'ed), for the description
	desc     dropDesc       // last description set
	io       *callIO
}

// callIO holds what COM calls get pointers to, on the heap with the
// target (com.Call keeps pointers to locals valid too, see there).
type callIO struct {
	pt  point
	fe  formatEtc
	stg stgMedium
}

var (
	targetVtbl     [7]uintptr
	targetVtblOnce sync.Once
	targetsMu      sync.Mutex
	targets        = map[uintptr]*dropTarget{} // keeps them alive while OLE holds them
)

// Register makes the window hwnd a drop target for t. The target lives on
// a thread of its own (an apartment that only pumps messages), not on the
// window's: a drop blocks while the source renders its data (an archiver
// extracts its files) and while Target.Drop works, and the window keeps
// drawing meanwhile. t's methods run on that thread.
//
// There is no unregistering: the registration lives as long as the process
// (DuxNav registers its one window once and exits with it), so the thread,
// the apartment and the target are never torn down. That thread also keeps
// OLE initialized for the process while the threads of drags and shell
// menus initialize and uninitialize it (the tests hold it likewise).
func Register(hwnd uintptr, t Target) error {
	errc := make(chan error, 1)
	go func() {
		// The thread ends with the goroutine (no UnlockOSThread): OLE's
		// state on it goes with it.
		runtime.LockOSThread()
		if err := com.Check("OleInitialize", callProc(procOleInitialize, 0)); err != nil {
			errc <- err
			return
		}
		d := newTarget(hwnd, t)
		d.helper, _ = com.CreateInstance(&clsidDragDropHelper, &iidIDropTargetHelper)
		if err := com.Check("RegisterDragDrop", callProc(procRegisterDragDrop, hwnd, d.ptr())); err != nil {
			// On success the registration lives as long as the process
			// (see above); on failure nothing may stay behind.
			targetsMu.Lock()
			delete(targets, d.ptr())
			targetsMu.Unlock()
			if d.helper != nil {
				com.Release(d.helper)
			}
			procOleUninitialize.Call()
			errc <- err
			return
		}
		errc <- nil
		var msg [48]byte // MSG; OLE's calls into this apartment arrive as messages
		for {
			r, _, e := procGetMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
			switch int32(r) {
			case 0: // WM_QUIT; nobody posts one to this thread
				dlog.Errorf("dnd: drop target's message loop got WM_QUIT; drops into DuxNav no longer work")
				return
			case -1: // stopping: retrying a lasting error would spin
				dlog.Errorf("dnd: drop target's message loop failed (%v); drops into DuxNav no longer work", e)
				return
			}
			procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
			procDispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
		}
	}()
	return <-errc
}

//go:uintptrescapes
func callProc(p *syscall.LazyProc, args ...uintptr) uintptr {
	r, _, _ := p.Call(args...)
	return r
}

func newTarget(hwnd uintptr, t Target) *dropTarget {
	targetVtblOnce.Do(func() {
		targetVtbl = [7]uintptr{
			syscall.NewCallback(dtQueryInterface),
			syscall.NewCallback(func(this uintptr) uintptr { return 1 }), // AddRef: kept alive by targets
			syscall.NewCallback(func(this uintptr) uintptr { return 1 }), // Release
			syscall.NewCallback(dtDragEnter),
			syscall.NewCallback(dtDragOver),
			syscall.NewCallback(dtDragLeave),
			syscall.NewCallback(dtDrop),
		}
	})
	d := &dropTarget{vtbl: &targetVtbl, hwnd: hwnd, t: t, io: new(callIO)}
	targetsMu.Lock()
	targets[d.ptr()] = d
	targetsMu.Unlock()
	return d
}

func (d *dropTarget) ptr() uintptr { return uintptr(unsafe.Pointer(d)) }

func targetOf(this uintptr) *dropTarget {
	targetsMu.Lock()
	defer targetsMu.Unlock()
	return targets[this]
}

// comPtr turns a pointer COM passed to a callback back into one; the memory
// belongs to COM, not to Go.
func comPtr(u uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&u)) }

func dtQueryInterface(this, riid, out uintptr) uintptr {
	iid := (*com.GUID)(comPtr(riid))
	if *iid != com.IIDIUnknown && *iid != iidIDropTarget {
		*(*uintptr)(comPtr(out)) = 0
		return eNoInterface
	}
	*(*uintptr)(comPtr(out)) = this
	return 0
}

// rightDrag tells a drag with the right button from the key state, or
// from our own drag, whose key state lacks it (see dropSource).
func rightDrag(state uintptr) bool {
	return state&mkRButton != 0 || dragging.active.Load() && dragging.right.Load()
}

// keysOf translates the MK_ key state; right is the remembered button.
func keysOf(state uintptr, right bool) Keys {
	var k Keys
	if state&mkShift != 0 {
		k |= Shift
	}
	if state&mkControl != 0 {
		k |= Ctrl
	}
	if state&mkAlt != 0 {
		k |= Alt
	}
	if right {
		k |= Right
	}
	return k
}

// screenPt unpacks a POINTL passed by value.
func screenPt(pt uintptr) point { return point{X: int32(uint32(pt)), Y: int32(uint32(pt >> 32))} }

func (d *dropTarget) client(p point) image.Point {
	d.io.pt = p
	procScreenToClient.Call(d.hwnd, uintptr(unsafe.Pointer(&d.io.pt)))
	return image.Pt(int(d.io.pt.X), int(d.io.pt.Y))
}

// effect asks the target and keeps it within what the source allows; it
// also returns the target folder's name.
func (d *dropTarget) effect(state uintptr, p point, allowed uint32) (Effect, Label) {
	if len(d.paths) == 0 {
		if d.url.URL == "" {
			return None, Label{}
		}
		e, l := d.t.OverURL(d.url, keysOf(state, d.right), d.client(p))
		return urlEffect(e, Effect(allowed)), l
	}
	if d.linkOnly {
		allowed &= uint32(Link)
	}
	e, l := d.t.Over(d.paths, keysOf(state, d.right), d.client(p))
	return allowedEffect(e, Effect(allowed)), l
}

// allowedEffect keeps the target's effect e within what the source allows:
// a source that allows linking only (a drive) gets a link, as from
// Explorer; anything else not allowed is None.
func allowedEffect(e, allowed Effect) Effect {
	switch {
	case e == None, e&allowed != 0:
		return e & allowed
	case allowed&Link != 0:
		return Link
	}
	return None
}

// urlEffect keeps the effect e of a dropped link within what the browser
// allows: the shortcut is made either way, so a link becomes a copy (or
// the other way round) where only that is allowed.
func urlEffect(e, allowed Effect) Effect {
	switch {
	case e == None, e&allowed != 0:
		return e & allowed
	case allowed&Link != 0:
		return Link
	}
	return allowed & Copy
}

// dropDesc is a drop description: what the drag image says under the
// cursor, as Explorer's targets set it ("Copy to Documents").
type dropDesc struct {
	kind   int32 // DROPIMAGETYPE
	msg    string
	insert string // replaces %1 in msg
}

const (
	dropImageInvalid = -1 // no description: the source's default
	dropImageNone    = 0
	dropImageCopy    = 1
	dropImageMove    = 2
	dropImageLink    = 4
)

// describe is the description of a drop with effect e and label l.
func describe(e Effect, l Label) dropDesc {
	kind := int32(dropImageLink)
	msg := i18n.T("Create link in %1")
	switch e {
	case None:
		// A text of its own tells why not (or how), as "Hold Alt to …".
		return dropDesc{kind: dropImageNone, msg: l.Text}
	case Copy:
		kind, msg = dropImageCopy, i18n.T("Copy to %1")
	case Move:
		kind, msg = dropImageMove, i18n.T("Move to %1")
	}
	switch {
	case l.Text != "":
		return dropDesc{kind, l.Text, ""}
	case l.Name == "":
		return dropDesc{kind: dropImageInvalid}
	}
	return dropDesc{kind, msg, l.Name}
}

// setDesc stores the description in the drag's data object, if it changed.
// Sources that allow it (DSH_ALLOWDROPDESCRIPTIONTEXT: Explorer, Opus,
// DuxNav) show it with the drag image.
func (d *dropTarget) setDesc(desc dropDesc) {
	if d.data == nil || desc == d.desc {
		return
	}
	d.desc = desc
	// DROPDESCRIPTION: DROPIMAGETYPE, WCHAR szMessage[MAX_PATH], WCHAR szInsert[MAX_PATH].
	const maxPath = 260
	buf := make([]byte, 4+4*maxPath)
	*(*int32)(unsafe.Pointer(&buf[0])) = desc.kind
	put := func(off int, s string) {
		u, err := syscall.UTF16FromString(s)
		if err != nil {
			return
		}
		if len(u) > maxPath {
			u = append(u[:maxPath-1], 0)
		}
		for i, c := range u {
			buf[off+2*i], buf[off+2*i+1] = byte(c), byte(c>>8)
		}
	}
	put(4, desc.msg)
	put(4+2*maxPath, desc.insert)
	hr := d.setHGlobal(d.data, "DropDescription", buf)
	// The drag image window does not always see the change by itself (after
	// another target, Explorer, had set its own, it kept that): tell it, as
	// drag sources do (DDWM_UPDATEWINDOW to the "DragWindow" of the data).
	w, ok := d.getDWORD(d.data, "DragWindow")
	if ok && w != 0 {
		procPostMessage.Call(uintptr(w), ddwmUpdateWindow, 0, 0)
	}
	diag("target desc %d %q %q hr=%#x window=%#x", desc.kind, desc.msg, desc.insert, hr, w)
}

// ddwmUpdateWindow makes the drag image window redraw (WM_USER+3).
const ddwmUpdateWindow = 0x0400 + 3

// getDWORD reads a DWORD in the registered format name of a data object.
func (d *dropTarget) getDWORD(dataObj unsafe.Pointer, name string) (uint32, bool) {
	b, ok := d.getHGlobal(dataObj, name)
	if !ok || len(b) < 4 {
		return 0, false
	}
	return binary.LittleEndian.Uint32(b), true
}

// keepData holds on to the data object of a drag that entered.
func (d *dropTarget) keepData(dataObj uintptr) {
	d.dropData()
	d.data = comPtr(dataObj)
	com.Call(d.data, 1) // AddRef
}

// dropData clears the description and lets go of the data object.
func (d *dropTarget) dropData() {
	if d.data == nil {
		return
	}
	d.setDesc(dropDesc{kind: dropImageInvalid})
	com.Release(d.data)
	d.data, d.desc = nil, dropDesc{}
}

func dtDragEnter(this, dataObj, state, pt, effect uintptr) uintptr {
	d := targetOf(this)
	if d == nil {
		return 0
	}
	d.paths, d.linkOnly = d.readPaths(comPtr(dataObj))
	d.url = URL{}
	if len(d.paths) == 0 {
		d.url = d.readURL(comPtr(dataObj))
	}
	d.right = rightDrag(state)
	d.keepData(dataObj)
	d.desc = dropDesc{kind: dropImageInvalid} // what a fresh drag has
	diag("target enter state=%#x right=%v paths=%d url=%q title=%q", state, d.right, len(d.paths), d.url.URL, d.url.Title)
	if len(d.paths) == 0 && dlog.Enabled(dlog.Debug) {
		diag("target formats %s", d.formats(comPtr(dataObj)))
	}
	p := screenPt(pt)
	e, l := d.effect(state, p, *(*uint32)(comPtr(effect)))
	*(*uint32)(comPtr(effect)) = uint32(e)
	d.setDesc(describe(e, l))
	if d.helper != nil { // IDropTargetHelper: 3 DragEnter
		d.io.pt = p
		com.Call(d.helper, 3, d.hwnd, dataObj, uintptr(unsafe.Pointer(&d.io.pt)), uintptr(e))
	}
	return 0
}

func dtDragOver(this, state, pt, effect uintptr) uintptr {
	d := targetOf(this)
	if d == nil {
		return 0
	}
	if rightDrag(state) {
		d.right = true
	}
	diag("target over state=%#x right=%v paths=%d", state, d.right, len(d.paths))
	p := screenPt(pt)
	e, l := d.effect(state, p, *(*uint32)(comPtr(effect)))
	*(*uint32)(comPtr(effect)) = uint32(e)
	d.setDesc(describe(e, l))
	if d.helper != nil { // 5 DragOver
		d.io.pt = p
		com.Call(d.helper, 5, uintptr(unsafe.Pointer(&d.io.pt)), uintptr(e))
	}
	return 0
}

func dtDragLeave(this uintptr) uintptr {
	d := targetOf(this)
	if d == nil {
		return 0
	}
	diag("target leave")
	d.dropData()
	d.paths, d.right, d.linkOnly, d.url = nil, false, false, URL{}
	if d.helper != nil { // 4 DragLeave
		com.Call(d.helper, 4)
	}
	d.t.Leave()
	return 0
}

func dtDrop(this, dataObj, state, pt, effect uintptr) uintptr {
	d := targetOf(this)
	if d == nil {
		return 0
	}
	diag("target drop state=%#x right=%v", state, d.right)
	paths, linkOnly := d.readPaths(comPtr(dataObj))
	if len(paths) > 0 {
		d.paths, d.linkOnly, d.url = paths, linkOnly, URL{}
	} else if u := d.readURL(comPtr(dataObj)); u.URL != "" {
		d.url = u
	}
	paths, link := d.paths, d.url
	p := screenPt(pt)
	allowed := Effect(*(*uint32)(comPtr(effect)))
	if d.linkOnly {
		allowed &= Link
	}
	e, _ := d.effect(state, p, uint32(allowed))
	d.dropData()
	if d.helper != nil { // 6 Drop
		d.io.pt = p
		com.Call(d.helper, 6, dataObj, uintptr(unsafe.Pointer(&d.io.pt)), uintptr(e))
	}
	// DuxNav runs the operation itself, later, as a job. The source must not
	// delete anything: a move is reported as done by the target ("optimized
	// move"), and so is everything chosen from the menu of a right drag.
	ret := e
	if e == Move || (d.right && e != None) {
		ret = None
		if e == Move {
			d.setDWORD(comPtr(dataObj), "Performed DropEffect", uint32(None))
			d.setDWORD(comPtr(dataObj), "Logical Performed DropEffect", uint32(Move))
		}
	}
	*(*uint32)(comPtr(effect)) = uint32(ret)
	k := keysOf(state, d.right)
	d.paths, d.right, d.linkOnly, d.url = nil, false, false, URL{}
	d.t.Leave()
	switch {
	case e == None:
	case len(paths) > 0:
		d.t.Drop(paths, k, d.client(p), e, allowed)
	case link.URL != "":
		d.t.DropURL(link, k, d.client(p), e)
	}
	return 0
}

// readURL reads a link dragged from a browser: the address from
// "UniformResourceLocatorW" (or the ANSI "UniformResourceLocator"), else
// from "text/x-moz-url"; the title from the file name a browser offers
// ("FileGroupDescriptorW", "Title.url"), else from "text/x-moz-url".
func (d *dropTarget) readURL(dataObj unsafe.Pointer) URL {
	var u URL
	if b, ok := d.getHGlobal(dataObj, "UniformResourceLocatorW"); ok {
		u.URL = strings.TrimSpace(utf16Bytes(b))
	} else if b, ok := d.getHGlobal(dataObj, "UniformResourceLocator"); ok {
		u.URL = strings.TrimSpace(ansiBytes(b))
	}
	var moz URL
	if b, ok := d.getHGlobal(dataObj, "text/x-moz-url"); ok {
		moz = mozURL(b)
	}
	if u.URL == "" {
		u.URL = moz.URL
	}
	if u.URL == "" {
		return URL{}
	}
	if b, ok := d.getHGlobal(dataObj, "FileGroupDescriptorW"); ok {
		u.Title = groupTitle(b)
	}
	if u.Title == "" && moz.URL == u.URL {
		u.Title = moz.Title
	}
	return u
}

// formats lists the clipboard formats a data object offers (for the log:
// what a source such as a browser gives).
func (d *dropTarget) formats(dataObj unsafe.Pointer) string {
	var enum unsafe.Pointer
	// IDataObject: 8 EnumFormatEtc(DATADIR_GET).
	if com.Call(dataObj, 8, 1, uintptr(unsafe.Pointer(&enum))) != 0 || enum == nil {
		return "?"
	}
	defer com.Release(enum)
	var names []string
	for range 64 {
		var fe formatEtc
		var n uint32
		// IEnumFORMATETC: 3 Next.
		if com.Call(enum, 3, 1, uintptr(unsafe.Pointer(&fe)), uintptr(unsafe.Pointer(&n))) != 0 || n == 0 {
			break
		}
		buf := make([]uint16, 128)
		l, _, _ := procGetClipboardFormatName.Call(uintptr(fe.cfFormat), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if l == 0 {
			names = append(names, fmt.Sprintf("#%d", fe.cfFormat))
			continue
		}
		names = append(names, syscall.UTF16ToString(buf[:l]))
	}
	return strings.Join(names, ", ")
}

// getHGlobal copies the HGLOBAL data in the registered format name of a
// data object.
func (d *dropTarget) getHGlobal(dataObj unsafe.Pointer, name string) ([]byte, bool) {
	n, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return nil, false
	}
	cf, _, _ := procRegisterClipboardFormat.Call(uintptr(unsafe.Pointer(n)))
	if cf == 0 {
		return nil, false
	}
	var out []byte
	ok := d.withHGlobal(dataObj, uint16(cf), 1<<20, func(_ uintptr, b []byte) { out = slices.Clone(b) })
	return out, ok
}

// maxPathsBlock bounds the blocks with the dragged entries we accept.
const maxPathsBlock = 1 << 30

// withHGlobal calls use with the HGLOBAL data in the format cf of a data
// object: its address and its bytes, valid only during the call. It reports
// false if there is none, or if the source gives another medium than asked for
// or more than limit bytes.
func (d *dropTarget) withHGlobal(dataObj unsafe.Pointer, cf uint16, limit uintptr, use func(p uintptr, b []byte)) bool {
	fe, stg := &d.io.fe, &d.io.stg
	*fe = formatEtc{cfFormat: cf, dwAspect: dvaspectContent, lindex: -1, tymed: tymedHGlobal}
	*stg = stgMedium{}
	// IDataObject: 3 GetData.
	if com.Call(dataObj, 3, uintptr(unsafe.Pointer(fe)), uintptr(unsafe.Pointer(stg))) != 0 {
		return false
	}
	defer procReleaseStgMedium.Call(uintptr(unsafe.Pointer(stg)))
	if stg.tymed != tymedHGlobal {
		dlog.Printf("drop: format %d ignored: medium %d", cf, stg.tymed)
		return false
	}
	size, _, _ := procGlobalSize.Call(stg.handle)
	if size > limit {
		dlog.Printf("drop: format %d ignored: %d bytes", cf, size)
		return false
	}
	p, _, _ := procGlobalLock.Call(stg.handle)
	if p == 0 {
		return false
	}
	defer procGlobalUnlock.Call(stg.handle)
	use(p, unsafe.Slice((*byte)(comPtr(p)), size))
	return true
}

// readPaths reads the paths of a drag: CF_HDROP, or else the network
// servers (\\srv) among its shell items, which have no file system path
// and so no CF_HDROP; those may only be linked (linkOnly).
func (d *dropTarget) readPaths(dataObj unsafe.Pointer) (paths []string, linkOnly bool) {
	if p := d.readHDROP(dataObj); len(p) > 0 {
		return p, false
	}
	p := d.readServers(dataObj)
	return p, len(p) > 0
}

// readServers reads the shell items of a data object ("Shell IDList
// Array", a CIDA) and returns their parsing names if all are network
// servers (\\srv), else nil.
func (d *dropTarget) readServers(dataObj unsafe.Pointer) (names []string) {
	n, err := syscall.UTF16PtrFromString("Shell IDList Array")
	if err != nil {
		return nil
	}
	cf, _, _ := procRegisterClipboardFormat.Call(uintptr(unsafe.Pointer(n)))
	if cf == 0 {
		return nil
	}
	d.withHGlobal(dataObj, uint16(cf), maxPathsBlock, func(p uintptr, b []byte) { names = serversOf(p, b) })
	return names
}

// serversOf returns the names of the servers in the CIDA blk, which lies at p.
func serversOf(p uintptr, blk []byte) []string {
	if !validCIDA(blk) {
		return nil
	}
	offs := cidaOffsets(blk)
	var names []string
	for _, off := range offs[1:] {
		abs, _, _ := procILCombine.Call(p+uintptr(offs[0]), p+uintptr(off))
		if abs == 0 {
			return nil
		}
		var s unsafe.Pointer
		hr := callProc(procSHGetNameFromIDList, abs, sigdnDesktopAbsoluteParsing, uintptr(unsafe.Pointer(&s)))
		procILFree.Call(abs)
		if hr != 0 || s == nil {
			return nil
		}
		name := windows.UTF16PtrToString((*uint16)(s))
		com.Free(s)
		if !isServer(name) {
			return nil
		}
		names = append(names, name)
	}
	return names
}

// isServer reports whether path names a network server: \\srv.
func isServer(path string) bool {
	rest, ok := strings.CutPrefix(path, `\\`)
	return ok && rest != "" && !strings.ContainsAny(rest, `\/`)
}

// readHDROP extracts the file paths (CF_HDROP) of a data object; none if the
// block is damaged. DragQueryFileW would not check it.
func (d *dropTarget) readHDROP(dataObj unsafe.Pointer) (files []string) {
	d.withHGlobal(dataObj, cfHDROP, maxPathsBlock, func(_ uintptr, b []byte) {
		var ok bool
		if files, ok = hdrop.Decode(b); !ok {
			dlog.Printf("drop: damaged list of files ignored (%d bytes)", len(b))
		}
	})
	return files
}

// setDWORD stores v in the registered format name of a data object.
func (d *dropTarget) setDWORD(dataObj unsafe.Pointer, name string, v uint32) {
	d.setHGlobal(dataObj, name, []byte{byte(v), byte(v >> 8), byte(v >> 16), byte(v >> 24)})
}

// setHGlobal stores b in the registered format name of a data object.
func (d *dropTarget) setHGlobal(dataObj unsafe.Pointer, name string, b []byte) uintptr {
	n, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return 1
	}
	cf, _, _ := procRegisterClipboardFormat.Call(uintptr(unsafe.Pointer(n)))
	if cf == 0 {
		return 1
	}
	h, _, _ := procGlobalAlloc.Call(gmemMoveable, uintptr(len(b)))
	if h == 0 {
		return 1
	}
	p, _, _ := procGlobalLock.Call(h)
	if p == 0 {
		procGlobalFree.Call(h)
		return 1
	}
	copy(unsafe.Slice((*byte)(comPtr(p)), len(b)), b)
	procGlobalUnlock.Call(h)
	fe, stg := &d.io.fe, &d.io.stg
	*fe = formatEtc{cfFormat: uint16(cf), dwAspect: dvaspectContent, lindex: -1, tymed: tymedHGlobal}
	*stg = stgMedium{tymed: tymedHGlobal, handle: h}
	// IDataObject: 7 SetData; with fRelease the object owns h on success.
	hr := com.Call(dataObj, 7, uintptr(unsafe.Pointer(fe)), uintptr(unsafe.Pointer(stg)), 1)
	if hr != 0 {
		procGlobalFree.Call(h)
	}
	return hr
}

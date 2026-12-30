//go:build windows

package shell

import (
	"context"
	"errors"
	"image"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/com"
)

var (
	shell32                   = syscall.NewLazyDLL("shell32.dll")
	procSHBindToObject        = shell32.NewProc("SHBindToObject")
	procSHMultiFileProperties = shell32.NewProc("SHMultiFileProperties")

	user32                 = syscall.NewLazyDLL("user32.dll")
	procCreatePopupMenu    = user32.NewProc("CreatePopupMenu")
	procDestroyMenu        = user32.NewProc("DestroyMenu")
	procGetMenuItemCount   = user32.NewProc("GetMenuItemCount")
	procGetMenuItemInfo    = user32.NewProc("GetMenuItemInfoW")
	procGetMessage         = user32.NewProc("GetMessageW")
	procPeekMessage        = user32.NewProc("PeekMessageW")
	procTranslateMessage   = user32.NewProc("TranslateMessage")
	procDispatchMessage    = user32.NewProc("DispatchMessageW")
	procPostThreadMessage  = user32.NewProc("PostThreadMessageW")
	procClientToScreen     = user32.NewProc("ClientToScreen")
	kernel32               = syscall.NewLazyDLL("kernel32.dll")
	procGetCurrentThreadID = kernel32.NewProc("GetCurrentThreadId")
)

var (
	iidIDataObject   = com.GUID{Data1: 0x0000010E, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidIContextMenu  = com.GUID{Data1: 0x000214E4, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidIContextMenu2 = com.GUID{Data1: 0x000214F4, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidIContextMenu3 = com.GUID{Data1: 0xBCFCE0A0, Data2: 0xEC17, Data3: 0x11D0, Data4: [8]byte{0x8D, 0x10, 0x00, 0xA0, 0xC9, 0x0F, 0x27, 0x19}}
)

const (
	wmInitMenuPopup = 0x0117
	wmApp           = 0x8000
	wmJob           = wmApp + 0x201

	idFirst = 1
	idLast  = 0x7FFF

	cmfNormal        = 0x0
	cmfExtendedVerbs = 0x100
	cmfCanRename     = 0x10

	miimState      = 0x1
	miimCheckmarks = 0x8
	miimID         = 0x2
	miimSubmenu    = 0x4
	miimString     = 0x40
	miimBitmap     = 0x80
	miimFType      = 0x100

	mftSeparator = 0x800
	mftOwnerDraw = 0x100
	mfsDisabled  = 0x3
	mfsChecked   = 0x8
	mfsDefault   = 0x1000

	hbmmenuLast = 11 // HBMMENU_* system bitmaps are 1..11; -1 is HBMMENU_CALLBACK

	gcsVerbW     = 0x4
	gcsHelpTextW = 0x5

	cmicMaskUnicode     = 0x00004000
	cmicMaskPtInvoke    = 0x20000000
	cmicMaskShiftDown   = 0x10000000
	cmicMaskControlDown = 0x40000000

	swShowNormal = 1
)

// ThisPCPath is the parsing name of "This PC" (the background of the drive
// list).
const ThisPCPath = "::{20D04FE0-3AEA-1069-A2D8-08002B30309D}"

type point struct{ X, Y int32 }

type msg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
	private uint32
}

type menuItemInfo struct {
	cbSize        uint32
	fMask         uint32
	fType         uint32
	fState        uint32
	wID           uint32
	hSubMenu      uintptr
	hbmpChecked   uintptr
	hbmpUnchecked uintptr
	dwItemData    uintptr
	dwTypeData    *uint16
	cch           uint32
	hbmpItem      uintptr
}

type invokeCommandInfoEx struct {
	cbSize        uint32
	fMask         uint32
	hwnd          uintptr
	lpVerb        uintptr
	lpParameters  uintptr
	lpDirectory   *byte
	nShow         int32
	dwHotKey      uint32
	hIcon         uintptr
	lpTitle       uintptr
	lpVerbW       uintptr
	lpParametersW uintptr
	lpDirectoryW  *uint16
	lpTitleW      uintptr
	ptInvoke      point
}

// Worker runs shell context menus on its own single-threaded apartment with
// a message loop, so slow shell extensions never block the UI. All
// callbacks are called on the worker thread.
type Worker struct {
	mu     sync.Mutex
	jobs   []func()
	closed bool // Close was called: no job is taken any more
	woken  bool // a wake-up is posted and drain has not emptied jobs since
	tid    uintptr
	done   chan struct{}
	quit   bool // the job of Stop ran: the loop ends (worker thread)

	asking   atomic.Pointer[asking] // what it asks the extensions now, nil if nothing
	invoking atomic.Bool            // a command of a menu is running
	props    *Worker                // property sheets (worker thread), nil before the first
}

// asking is a call into the extensions for a menu: building and reading it,
// filling a submenu, releasing it. A command (Invoke) is none: it may take
// long.
type asking struct {
	start time.Time
	gone  func() bool // nobody waits for the answer any more
}

// hangs reports whether w is in a call that nobody waits for any more, and
// for how long it has been.
func (w *Worker) hangs() (time.Duration, bool) {
	a := w.asking.Load()
	if a == nil || !a.gone() {
		return 0, false
	}
	return time.Since(a.start), true
}

// ask runs f, a call into the extensions (worker thread).
func (w *Worker) ask(gone func() bool, f func()) {
	w.asking.Store(&asking{start: time.Now(), gone: gone})
	defer w.asking.Store(nil)
	f()
}

// Invoking reports whether the worker is running a command of a menu now: a
// menu asked for meanwhile waits for it.
func (w *Worker) Invoking() bool { return w.invoking.Load() }

// ErrClosed is returned for work asked of a worker that was closed.
var ErrClosed = i18n.Errorf("the shell worker is closed")

// closeWait is how long Close waits for the worker thread to end. A job the
// shell is busy with (a large move, a question it waits for) can keep it
// longer; the thread then ends with the process.
const closeWait = 3 * time.Second

// NewWorker starts the worker thread.
func NewWorker() (*Worker, error) {
	w := &Worker{done: make(chan struct{})}
	ready := make(chan error)
	go w.run(ready)
	if err := <-ready; err != nil {
		return nil, err
	}
	return w, nil
}

func (w *Worker) run(ready chan<- error) {
	runtime.LockOSThread() // never unlocked: the thread keeps COM state
	defer close(w.done)
	uninit, err := com.InitOLE()
	if err != nil {
		ready <- err
		return
	}
	defer uninit()
	defer com.FlushClipboard()
	w.tid, _, _ = procGetCurrentThreadID.Call()
	var m msg
	procPeekMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, 0) // create the queue
	ready <- nil
	for {
		r, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		switch {
		case int32(r) < 0:
			dlog.Errorf("shell worker: GetMessage failed, the worker ends")
			w.mu.Lock()
			w.closed = true
			w.mu.Unlock()
			return
		case r == 0: // an extension's WM_QUIT; only Stop ends the worker
			dlog.Errorf("shell worker: ignored a WM_QUIT")
			continue
		case m.hwnd == 0 && m.message == wmJob:
			w.drain()
			if w.quit {
				return
			}
			continue
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}

// drain runs all queued jobs. Wake-ups posted while a job runs a modal loop
// may be lost (thread messages are dropped there); the loop picks up those
// jobs when the job returns. Only an empty queue clears woken, so a lost
// wake-up never strands a job.
func (w *Worker) drain() {
	for {
		w.mu.Lock()
		if len(w.jobs) == 0 {
			w.woken = false
			w.mu.Unlock()
			return
		}
		f := w.jobs[0]
		w.jobs = w.jobs[1:]
		w.mu.Unlock()
		f()
	}
}

// do queues f for the worker thread; false if the worker is closed (f does
// not run then).
func (w *Worker) do(f func()) bool {
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return false
	}
	w.jobs = append(w.jobs, f)
	w.wakeLocked()
	return true
}

// wakeLocked posts a wake-up unless one is pending, and unlocks w.mu. At most
// one wake-up per worker stands in its message queue, however many jobs wait:
// a worker that hangs does not fill the queue. A failed post is logged; the
// next job tries again.
func (w *Worker) wakeLocked() {
	if w.woken {
		w.mu.Unlock()
		return
	}
	w.woken = true
	w.mu.Unlock()
	if err := postWake(w.tid); err != nil {
		dlog.Errorf("shell worker: wake-up: %v", err)
		w.mu.Lock()
		w.woken = false
		w.mu.Unlock()
	}
}

// postWake posts the wake-up to the thread tid; replaced in tests.
var postWake = func(tid uintptr) error {
	if r, _, err := procPostThreadMessage.Call(tid, wmJob, 0, 0); r == 0 {
		return err
	}
	return nil
}

// Close stops the worker after the queued jobs and takes no more. It waits
// for the thread to end for at most closeWait, so a job the shell is stuck in
// cannot keep the program from ending; calling it again is harmless.
func (w *Worker) Close() {
	w.Stop()
	w.Wait(closeWait)
}

// Stop is Close without the waiting.
func (w *Worker) Stop() {
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return
	}
	w.closed = true
	w.jobs = append(w.jobs, func() {
		if w.props != nil {
			w.props.Stop() // a sheet ends with the process
		}
		w.quit = true
	})
	w.wakeLocked()
}

// Wait waits for the thread to end after Stop, for at most d.
func (w *Worker) Wait(d time.Duration) {
	select {
	case <-w.done:
	case <-time.After(d):
	}
}

// Item is one entry of a shell menu.
type Item struct {
	Label     string // plain text, without the "&" access keys of Windows
	Shortcut  string // text after a tab in the label
	Verb      string // canonical verb ("open", "copy", ...), may be empty
	Cmd       int    // command for Invoke; -1 for separators and submenus
	Sub       uintptr
	Disabled  bool
	Checked   bool
	Default   bool
	Separator bool
	Icon      *image.RGBA // the item's bitmap (premultiplied), nil if none
}

// Request describes the objects of a context menu. Either Paths (entries
// with a common parent folder) or Folder (the background of that folder;
// ThisPCPath for the drive list) is set.
type Request struct {
	Paths    []string
	Folder   string
	Extended bool    // Shift held: show extended verbs
	Rename   bool    // offer "Rename" (the caller renames itself on verb "rename")
	Owner    uintptr // window for dialogs (may be 0)
}

// Menu is an open shell context menu. Close it when the menu is gone.
type Menu struct {
	w      *Worker
	owner  uintptr
	dir    string
	spread []string // the items when they lie in several folders
	cm     unsafe.Pointer
	cm2    unsafe.Pointer
	cm3    unsafe.Pointer
	hmenu  uintptr
	ext    bool           // the menu of a single extension
	data   unsafe.Pointer // its selection (nil: the background of a folder)
	folder unsafe.Pointer // its folder, an ID list
	closed bool           // released (worker thread)
	gone   atomic.Bool    // Close was called: submenus are not read any more
}

// Query builds the context menu for r and calls done with its top-level
// items. A cancelled ctx skips what is left of it: a query behind a hanging
// extension whose menu is gone does not ask the shell any more.
func (w *Worker) Query(ctx context.Context, r Request, done func(*Menu, []Item, error)) {
	if !w.do(func() {
		m, err := w.query(ctx, r)
		if err != nil {
			done(nil, nil, err)
			return
		}
		if err := ctx.Err(); err != nil { // went away during the query
			m.release()
			done(nil, nil, err)
			return
		}
		done(m, m.read(m.hmenu), nil)
	}) {
		go done(nil, nil, ErrClosed)
	}
}

func parse(path string) (unsafe.Pointer, error) { return com.ParseName(path) }

func (w *Worker) query(ctx context.Context, r Request) (*Menu, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var cm unsafe.Pointer
	switch {
	case len(r.Paths) > 0:
		obj, err := com.UIObjectOf(r.Owner, r.Paths, &iidIContextMenu)
		if err != nil {
			return nil, err
		}
		cm = obj
	case r.Folder != "":
		pidl, err := parse(r.Folder)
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
		// IShellFolder::CreateViewObject(hwnd, riid, ppv)
		hr = com.Call(psf, 8, r.Owner, uintptr(unsafe.Pointer(&iidIContextMenu)), uintptr(unsafe.Pointer(&cm)))
		if err := com.Check("CreateViewObject", hr); err != nil {
			return nil, err
		}
	default:
		return nil, errors.New("shell menu: no objects")
	}

	m := &Menu{w: w, owner: r.Owner, dir: r.dir(), cm: cm}
	if len(r.Paths) > 0 && !com.OneFolder(r.Paths) {
		m.spread = r.Paths
	}
	if err := m.fill(r); err != nil {
		m.release()
		return nil, err
	}
	return m, nil
}

// dir is the working directory of the commands, empty if there is none.
func (r Request) dir() string {
	if r.Folder != "" && r.Folder != ThisPCPath {
		return r.Folder
	}
	if len(r.Paths) > 0 {
		if i := strings.LastIndexByte(strings.TrimRight(r.Paths[0], `\`), '\\'); i > 0 {
			return r.Paths[0][:i+1]
		}
	}
	return ""
}

// fill asks m.cm for its entries.
func (m *Menu) fill(r Request) error {
	m.cm2 = com.QueryInterface(m.cm, &iidIContextMenu2)
	m.cm3 = com.QueryInterface(m.cm, &iidIContextMenu3)
	m.hmenu, _, _ = procCreatePopupMenu.Call()
	flags := uintptr(cmfNormal)
	if r.Extended {
		flags |= cmfExtendedVerbs
	}
	if r.Rename {
		flags |= cmfCanRename
	}
	// IContextMenu::QueryContextMenu(hmenu, indexMenu, idCmdFirst, idCmdLast, uFlags)
	return com.Check("QueryContextMenu", com.Call(m.cm, 3, m.hmenu, 0, idFirst, idLast, flags))
}

// read translates the items of hmenu.
func (m *Menu) read(hmenu uintptr) []Item {
	n, _, _ := procGetMenuItemCount.Call(hmenu)
	var out []Item
	for i := 0; i < int(int32(n)); i++ {
		mii := menuItemInfo{fMask: miimFType | miimState | miimID | miimSubmenu | miimString | miimBitmap | miimCheckmarks}
		mii.cbSize = uint32(unsafe.Sizeof(mii))
		if r, _, _ := procGetMenuItemInfo.Call(hmenu, uintptr(i), 1, uintptr(unsafe.Pointer(&mii))); r == 0 {
			continue
		}
		if mii.fType&mftSeparator != 0 {
			out = append(out, Item{Separator: true, Cmd: -1})
			continue
		}
		sub := mii.hSubMenu
		var text string
		if mii.cch > 0 && mii.fType&mftOwnerDraw == 0 {
			buf := make([]uint16, mii.cch+1)
			mii.dwTypeData, mii.cch = &buf[0], uint32(len(buf))
			mii.fMask = miimString
			procGetMenuItemInfo.Call(hmenu, uintptr(i), 1, uintptr(unsafe.Pointer(&mii)))
			text = syscall.UTF16ToString(buf)
		}
		it := Item{
			Cmd:      -1,
			Sub:      sub,
			Disabled: mii.fState&mfsDisabled != 0,
			Checked:  mii.fState&mfsChecked != 0,
			Default:  mii.fState&mfsDefault != 0,
		}
		if sub == 0 && mii.wID >= idFirst && mii.wID <= idLast {
			it.Cmd = int(mii.wID) - idFirst
			it.Verb = m.commandString(it.Cmd, gcsVerbW)
		}
		if text == "" && it.Cmd >= 0 { // owner-drawn: fall back to the help text
			text = m.commandString(it.Cmd, gcsHelpTextW)
		}
		if text == "" {
			continue
		}
		it.Label, it.Shortcut, _ = strings.Cut(text, "\t")
		it.Label = plainLabel(it.Label)
		// The item bitmap, else the check mark bitmap of the unchecked state:
		// older extensions set their icon with SetMenuItemBitmaps, and
		// Explorer shows it like an item bitmap. Both belong to the menu:
		// copy now. Without them the item just has no icon.
		b := mii.hbmpItem
		if b <= hbmmenuLast || b == ^uintptr(0) {
			b = mii.hbmpUnchecked
		}
		if b > hbmmenuLast && b != ^uintptr(0) {
			it.Icon, _ = platform.MenuBitmap(b)
		}
		out = append(out, it)
	}
	return tidySeparators(out)
}

func (m *Menu) commandString(cmd int, kind uintptr) string {
	var buf [260]uint16
	// IContextMenu::GetCommandString(idCmd, uType, pReserved, pszName, cchMax)
	hr := com.Call(m.cm, 5, uintptr(cmd), kind, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if hr != 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:])
}

// tidySeparators removes leading, trailing and repeated separators.
func tidySeparators(items []Item) []Item {
	out := items[:0]
	for _, it := range items {
		if it.Separator && (len(out) == 0 || out[len(out)-1].Separator) {
			continue
		}
		out = append(out, it)
	}
	if n := len(out); n > 0 && out[n-1].Separator {
		out = out[:n-1]
	}
	return out
}

// Expand fills the submenu sub (Item.Sub) and calls done with its items.
// Some submenus (Send to, Open with, New) are only filled now; a menu that
// was closed meanwhile asks for nothing.
func (m *Menu) Expand(sub uintptr, done func([]Item)) {
	if !m.w.do(func() {
		if m.closed || m.gone.Load() {
			done(nil)
			return
		}
		var items []Item
		m.w.ask(m.gone.Load, func() {
			switch {
			case m.cm3 != nil:
				var res uintptr
				com.Call(m.cm3, 7, wmInitMenuPopup, sub, 0, uintptr(unsafe.Pointer(&res)))
			case m.cm2 != nil:
				com.Call(m.cm2, 6, wmInitMenuPopup, sub, 0)
			}
			items = m.read(sub)
		})
		done(items)
	}) {
		go done(nil)
	}
}

// InvokeOptions describe how a command is invoked.
type InvokeOptions struct {
	X, Y        int // position in client coordinates of the owner window
	Ctrl, Shift bool
}

// Invoke runs command cmd (Item.Cmd) and calls done (may be nil) when it
// returns. Dialogs are owned by the request's owner window.
func (m *Menu) Invoke(cmd int, o InvokeOptions, done func(error)) {
	if done == nil {
		done = func(error) {}
	}
	if !m.w.do(func() {
		if m.closed {
			done(i18n.Errorf("shell menu closed"))
			return
		}
		m.w.invoking.Store(true)
		// The desktop menu of items of several folders opens no sheet for
		// "properties" (InvokeCommand reports success); open it directly.
		sheet := m.spread != nil && m.commandString(cmd, gcsVerbW) == "properties"
		var err error
		if !sheet {
			err = m.invoke(cmd, o)
		}
		m.w.invoking.Store(false)
		if sheet {
			m.w.properties(m.owner, m.spread, done)
			return
		}
		done(err)
	}) {
		go done(ErrClosed)
	}
}

func (m *Menu) invoke(cmd int, o InvokeOptions) error {
	ici := invokeCommandInfoEx{
		fMask:   cmicMaskUnicode,
		hwnd:    m.owner,
		lpVerb:  uintptr(cmd),
		lpVerbW: uintptr(cmd),
		nShow:   swShowNormal,
	}
	ici.cbSize = uint32(unsafe.Sizeof(ici))
	if m.dir != "" {
		ici.lpDirectoryW, _ = syscall.UTF16PtrFromString(m.dir)
		if m.ext {
			ici.lpDirectory = ansi(m.dir) // extensions may know only this one
		}
	}
	if m.owner != 0 {
		p := point{int32(o.X), int32(o.Y)}
		procClientToScreen.Call(m.owner, uintptr(unsafe.Pointer(&p)))
		ici.ptInvoke = p
		ici.fMask |= cmicMaskPtInvoke
	}
	if o.Ctrl {
		ici.fMask |= cmicMaskControlDown
	}
	if o.Shift {
		ici.fMask |= cmicMaskShiftDown
	}
	// IContextMenu::InvokeCommand(pici)
	return com.Check("InvokeCommand", com.Call(m.cm, 4, uintptr(unsafe.Pointer(&ici))))
}

// Close releases the menu after the queued commands ran. On a worker that
// was closed it releases nothing: the objects belong to its thread, which
// ends with its apartment.
func (m *Menu) Close() {
	m.gone.Store(true)
	if !m.w.do(func() { m.w.ask(m.gone.Load, m.release) }) {
		dlog.Debugf("shell menu: worker closed, menu not released")
	}
}

func (m *Menu) release() {
	if m.closed {
		return
	}
	m.closed = true
	if m.hmenu != 0 {
		procDestroyMenu.Call(m.hmenu)
	}
	com.Release(m.cm3)
	com.Release(m.cm2)
	com.Release(m.cm)
	com.Release(m.data)
	com.Free(m.folder)
}

// properties opens the property sheet of items of several folders on a worker
// of its own: its message loop keeps the sheet alive, and the pages of
// extensions are refused on a worker that refuses their classes (Set). It
// runs on the worker thread; done is called on the other one.
func (w *Worker) properties(owner uintptr, paths []string, done func(error)) {
	if w.props == nil {
		p, err := NewWorker()
		if err != nil {
			done(err)
			return
		}
		w.props = p
	}
	w.props.do(func() { done(showProperties(owner, paths)) })
}

// showProperties is openProperties; replaced in tests.
var showProperties = openProperties

// openProperties opens the property sheet of items of several folders.
func openProperties(owner uintptr, paths []string) error {
	data, err := com.UIObjectOf(owner, paths, &iidIDataObject)
	if err != nil {
		return err
	}
	defer com.Release(data)
	hr, _, _ := procSHMultiFileProperties.Call(uintptr(data), 0)
	return com.Check("SHMultiFileProperties", hr)
}

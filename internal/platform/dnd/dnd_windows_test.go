//go:build windows

package dnd

import (
	"image"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"unsafe"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform/com"
)

var (
	procSHCreateDataObject = shell32.NewProc("SHCreateDataObject")
	procILFindLastID       = shell32.NewProc("ILFindLastID")
)

// shellData is the shell's data object for paths in the folder dir, as
// Explorer drags them.
func shellData(t *testing.T, dir string, paths []string) unsafe.Pointer {
	t.Helper()
	var pidls []uintptr
	t.Cleanup(func() {
		for _, p := range pidls {
			com.Free(comPtr(p))
		}
	})
	parse := func(p string) uintptr {
		pidl, err := com.ParseName(p)
		if err != nil {
			t.Fatal(err)
		}
		pidls = append(pidls, uintptr(pidl))
		return uintptr(pidl)
	}
	folder := parse(dir)
	var children []uintptr
	for _, p := range paths {
		last, _, _ := procILFindLastID.Call(parse(p))
		children = append(children, last)
	}
	var obj unsafe.Pointer
	hr, _, _ := procSHCreateDataObject.Call(folder, uintptr(len(children)), uintptr(unsafe.Pointer(&children[0])), 0,
		uintptr(unsafe.Pointer(&iidIDataObject)), uintptr(unsafe.Pointer(&obj)))
	if err := com.Check("SHCreateDataObject", hr); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { com.Release(obj) })
	return obj
}

// fakeTarget records the calls; over is the effect it answers.
type fakeTarget struct {
	over    Effect
	paths   []string
	keys    Keys
	pt      image.Point
	left    int
	drops   int
	effect  Effect
	allowed Effect
	// links: overURL answers OverURL; url is the last link seen, urlDrops
	// counts DropURL.
	overURL  Effect
	url      URL
	urlDrops int
}

func (f *fakeTarget) OverURL(u URL, k Keys, pt image.Point) (Effect, Label) {
	f.url, f.keys, f.pt = u, k, pt
	return f.overURL, Label{Name: "dest"}
}

func (f *fakeTarget) DropURL(u URL, k Keys, pt image.Point, e Effect) {
	f.url, f.keys, f.pt, f.effect = u, k, pt, e
	f.urlDrops++
}

func (f *fakeTarget) Over(paths []string, k Keys, pt image.Point) (Effect, Label) {
	f.paths, f.keys, f.pt = paths, k, pt
	return f.over, Label{Name: "dest"}
}

func (f *fakeTarget) Leave() { f.left++ }

func (f *fakeTarget) Drop(paths []string, k Keys, pt image.Point, e, allowed Effect) {
	f.paths, f.keys, f.pt, f.effect, f.allowed = paths, k, pt, e, allowed
	f.drops++
}

// samePaths compares ignoring case: the shell reports C:	emp for C:\Temp.
func samePaths(got []string, want ...string) bool {
	return slices.EqualFunc(got, want, strings.EqualFold)
}

// readDesc reads the drop description of a data object.
func readDesc(t *testing.T, data unsafe.Pointer) dropDesc {
	t.Helper()
	name, _ := syscall.UTF16PtrFromString("DropDescription")
	cf, _, _ := procRegisterClipboardFormat.Call(uintptr(unsafe.Pointer(name)))
	fe := formatEtc{cfFormat: uint16(cf), dwAspect: dvaspectContent, lindex: -1, tymed: tymedHGlobal}
	var stg stgMedium
	if hr := com.Call(data, 3, uintptr(unsafe.Pointer(&fe)), uintptr(unsafe.Pointer(&stg))); hr != 0 { // GetData
		t.Fatalf("GetData(DropDescription): %#x", hr)
	}
	defer procReleaseStgMedium.Call(uintptr(unsafe.Pointer(&stg)))
	p, _, _ := procGlobalLock.Call(stg.handle)
	defer procGlobalUnlock.Call(stg.handle)
	b := unsafe.Slice((*uint16)(comPtr(p)), 2+2*260)
	return dropDesc{
		kind:   *(*int32)(comPtr(p)),
		msg:    syscall.UTF16ToString(b[2 : 2+260]),
		insert: syscall.UTF16ToString(b[2+260:]),
	}
}

func TestDescribe(t *testing.T) {
	for _, c := range []struct {
		e    Effect
		l    Label
		want dropDesc
	}{
		{Copy, Label{Name: "Docs"}, dropDesc{dropImageCopy, "Copy to %1", "Docs"}},
		{Move, Label{Name: "Docs"}, dropDesc{dropImageMove, "Move to %1", "Docs"}},
		{Link, Label{Name: "Docs"}, dropDesc{dropImageLink, "Create link in %1", "Docs"}},
		{None, Label{Name: "Docs"}, dropDesc{kind: dropImageNone}},
		{Copy, Label{}, dropDesc{kind: dropImageInvalid}},
		{Link, Label{Text: "Use icons"}, dropDesc{dropImageLink, "Use icons", ""}},
		{None, Label{Text: "Hold Alt to add a button"}, dropDesc{dropImageNone, "Hold Alt to add a button", ""}},
	} {
		if got := describe(c.e, c.l); got != c.want {
			t.Errorf("describe(%v, %+v) = %+v, want %+v", c.e, c.l, got, c.want)
		}
	}
}

// testEffect is the DROPEFFECT in/out parameter of the calls.
var testEffect uint32

func pointl(x, y int32) uintptr { return uintptr(uint32(x)) | uintptr(uint32(y))<<32 }

func TestDropTarget(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer initOLE(t)()

	dir := t.TempDir()
	a, b := filepath.Join(dir, "Übersicht Größe.txt"), filepath.Join(dir, "sub")
	os.WriteFile(a, []byte("x"), 0o644)
	os.Mkdir(b, 0o755)
	data := shellData(t, dir, []string{a, b})

	f := &fakeTarget{over: Move}
	d := newTarget(0, f) // no window: points stay in screen pixels
	obj := unsafe.Pointer(d)
	call := func(i int, args ...uintptr) {
		t.Helper()
		if hr := com.Call(obj, i, args...); hr != 0 {
			t.Fatalf("method %d: 0x%x", i, hr)
		}
	}
	all := uint32(Copy | Move | Link)

	// DragEnter with the right button and Shift.
	// Not on the stack: call is no uintptrescapes function like com.Call, so
	// a uintptr to a local would go stale when the stack moves.
	eff := &testEffect
	*eff = all
	call(3, uintptr(data), mkRButton|mkShift, pointl(10, 20), uintptr(unsafe.Pointer(eff)))
	if !samePaths(f.paths, a, b) || f.keys != Shift|Right || f.pt != image.Pt(10, 20) || Effect(*eff) != Move {
		t.Fatalf("enter: %v %v %v effect %d", f.paths, f.keys, f.pt, *eff)
	}
	if got, want := readDesc(t, data), (dropDesc{dropImageMove, "Move to %1", "dest"}); got != want {
		t.Fatalf("enter: description %+v, want %+v", got, want)
	}
	// DragOver: the source allows only Copy, the target wants Move.
	*eff = uint32(Copy)
	call(4, mkControl, pointl(11, 21), uintptr(unsafe.Pointer(eff)))
	if Effect(*eff) != None || f.keys != Ctrl|Right {
		t.Fatalf("over: effect %d keys %v", *eff, f.keys)
	}
	if got := readDesc(t, data); got != (dropDesc{kind: dropImageNone}) {
		t.Fatalf("over: description %+v", got)
	}
	call(5) // DragLeave
	if f.left != 1 {
		t.Fatal("no leave")
	}
	if got := readDesc(t, data); got.kind != dropImageInvalid {
		t.Fatalf("leave: description %+v", got)
	}

	// A left drag dropped as a move: done by the target, not the source.
	call(3, uintptr(data), 0, pointl(1, 2), uintptr(unsafe.Pointer(eff)))
	*eff = all
	call(6, uintptr(data), 0, pointl(3, 4), uintptr(unsafe.Pointer(eff)))
	if f.drops != 1 || f.effect != Move || f.keys != 0 || Effect(*eff) != None || !samePaths(f.paths, a, b) {
		t.Fatalf("drop: %d %v %v effect %d", f.drops, f.effect, f.keys, *eff)
	}
	if f.left != 2 {
		t.Fatal("no leave after the drop")
	}

	// A copy is reported as such; a target answering None gets no Drop.
	f.over = Copy
	*eff = all
	call(6, uintptr(data), mkControl, pointl(3, 4), uintptr(unsafe.Pointer(eff)))
	if f.drops != 2 || Effect(*eff) != Copy {
		t.Fatalf("copy: %d effect %d", f.drops, *eff)
	}
	f.over = None
	*eff = all
	call(6, uintptr(data), 0, pointl(3, 4), uintptr(unsafe.Pointer(eff)))
	if f.drops != 2 || Effect(*eff) != None {
		t.Fatalf("none: %d effect %d", f.drops, *eff)
	}
}

// The data object of a drag holds the paths, as Explorer's does.
func TestDataObject(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer initOLE(t)()
	dir := t.TempDir()
	a, b := filepath.Join(dir, "Übersicht Größe.txt"), filepath.Join(dir, "sub")
	os.WriteFile(a, []byte("x"), 0o644)
	os.Mkdir(b, 0o755)
	data, free, err := dataObject(0, []string{a, b})
	if err != nil {
		t.Fatal(err)
	}
	defer free()
	d := newTarget(0, &fakeTarget{})
	if got := d.readHDROP(data); !samePaths(got, a, b) {
		t.Fatalf("paths %v", got)
	}
	// Items of several folders (search results): one data object for all.
	other := filepath.Join(t.TempDir(), "c.txt")
	os.WriteFile(other, nil, 0o644)
	mixed, freeMixed, err := dataObject(0, []string{a, other})
	if err != nil {
		t.Fatal(err)
	}
	defer freeMixed()
	if got := d.readHDROP(mixed); !samePaths(got, a, other) {
		t.Fatalf("paths of two folders %v", got)
	}
	if _, _, err := dataObject(0, []string{filepath.Join(dir, "missing")}); err == nil {
		t.Fatal("a missing path gave a data object")
	}
}

func TestDropSource(t *testing.T) {
	down := map[bool]bool{} // logical button (right?) -> pressed
	esc := false
	oldButton, oldEsc := buttonDown, escDown
	buttonDown = func(right bool) bool { return down[right] }
	escDown = func() bool { return esc }
	defer func() { buttonDown, escDown = oldButton, oldEsc; holdRightKeyState(false) }()

	for _, right := range []bool{false, true} {
		src := comPtr(newSource(right))
		ask := func(esc bool) uintptr {
			e := uintptr(0)
			if esc {
				e = 1
			}
			// The key state lacks the buttons, as under Gio: 0.
			return com.Call(src, 3, e, 0) // IDropSource::QueryContinueDrag
		}
		down = map[bool]bool{right: true}
		if hr := ask(false); hr != 0 {
			t.Errorf("right %v, held: %#x, want S_OK", right, hr)
		}
		if hr := ask(true); hr != dragdropSCancel {
			t.Errorf("right %v, esc: %#x", right, hr)
		}
		esc = true // Esc seen by the drop source itself
		if hr := ask(false); hr != dragdropSCancel {
			t.Errorf("right %v, esc down: %#x", right, hr)
		}
		esc = false
		down[!right] = true
		if hr := ask(false); hr != dragdropSCancel {
			t.Errorf("right %v, other button: %#x", right, hr)
		}
		down = map[bool]bool{}
		if hr := ask(false); hr != dragdropSDrop {
			t.Errorf("right %v, released: %#x", right, hr)
		}
		if hr := com.Call(src, 4, uintptr(Move)); hr != dragdropSUseDefaultCursors { // GiveFeedback
			t.Errorf("feedback %#x", hr)
		}
	}
}

// A drag that must stay in our window (DragFilesOwn) drops over it and is
// cancelled over another window; other drags drop anywhere.
func TestDropSourceOwn(t *testing.T) {
	oldButton, oldEsc, oldOver := buttonDown, escDown, overSelf
	buttonDown = func(bool) bool { return false } // let go
	escDown = func() bool { return false }
	self := true
	overSelf = func(uintptr) bool { return self }
	defer func() {
		buttonDown, escDown, overSelf = oldButton, oldEsc, oldOver
		dragging.own.Store(false)
	}()
	src := comPtr(newSource(false))
	for _, c := range []struct {
		own, self bool
		want      uintptr
	}{
		{false, false, dragdropSDrop},
		{true, true, dragdropSDrop},
		{true, false, dragdropSCancel},
	} {
		dragging.own.Store(c.own)
		self = c.self
		if hr := com.Call(src, 3, 0, 0); hr != c.want {
			t.Errorf("own %v over self %v: %#x, want %#x", c.own, c.self, hr, c.want)
		}
	}
}

func TestAllowedEffect(t *testing.T) {
	for _, c := range []struct{ e, allowed, want Effect }{
		{Move, Copy | Move | Link, Move},
		{Move, Copy, None},
		{Move, Link, Link},
		{Copy, Link, Link},
		{None, Link, None},
		{Link, Link, Link},
	} {
		if got := allowedEffect(c.e, c.allowed); got != c.want {
			t.Errorf("allowedEffect(%v, %v) = %v, want %v", c.e, c.allowed, got, c.want)
		}
	}
}

func TestDragCursorID(t *testing.T) {
	for e, want := range map[uint32]uintptr{
		uint32(None): 1, uint32(Move): 2, uint32(Copy): 3, uint32(Link): 4,
		uint32(Copy) | dropEffectScroll: 3, uint32(Copy | Move): 0,
	} {
		if got := dragCursorID(e); got != want {
			t.Errorf("dragCursorID(%#x) = %d, want %d", e, got, want)
		}
	}
}

func TestRightDrag(t *testing.T) {
	if rightDrag(0) || !rightDrag(mkRButton) {
		t.Fatal("key state")
	}
	dragging.active.Store(true)
	dragging.right.Store(true)
	defer func() { dragging.active.Store(false); dragging.right.Store(false) }()
	if !rightDrag(0) {
		t.Fatal("our own right drag")
	}
	dragging.right.Store(false)
	if rightDrag(0) {
		t.Fatal("our own left drag")
	}
}

// With the shell's drag image the source leaves the effect to the image
// only while the image is shown; over a target without IDropTargetHelper
// (image hidden) the default cursors must show it.
func TestGiveFeedbackHiddenImage(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer initOLE(t)()
	a := filepath.Join(t.TempDir(), "a.txt")
	os.WriteFile(a, []byte("x"), 0o644)
	data, free, err := dataObject(0, []string{a})
	if err != nil {
		t.Fatal(err)
	}
	defer free()
	sourceIO.setDWORD(data, "UsingDefaultDragImage", 1)
	dragDataObj.Store((*byte)(data))
	defer dragDataObj.Store(nil)
	src := comPtr(newSource(false))

	sourceIO.setDWORD(data, "IsShowingLayered", 0)
	if hr := com.Call(src, 4, uintptr(Copy)); hr != dragdropSUseDefaultCursors { // GiveFeedback
		t.Errorf("image hidden: %#x, want DRAGDROP_S_USEDEFAULTCURSORS", hr)
	}
	sourceIO.setDWORD(data, "IsShowingLayered", 1)
	if hr := com.Call(src, 4, uintptr(Copy)); hr != 0 {
		t.Errorf("image shown: %#x, want S_OK", hr)
	}
}

// TestDescribeTranslated: the texts at the pointer have the language of the
// interface, and each has the one %1 that Windows fills in, which genpo does
// not check.
func TestDescribeTranslated(t *testing.T) {
	t.Cleanup(func() { i18n.Use(nil) })
	want := map[string][]string{"de": {"Nach %1 kopieren", "Nach %1 verschieben", "Verknüpfung in %1 erstellen"}}
	for _, tag := range append(i18n.Languages(), i18n.PseudoTag) {
		c, _, err := i18n.Load(tag, nil)
		if err != nil {
			t.Fatal(err)
		}
		i18n.Use(c)
		var got []string
		for _, e := range []Effect{Copy, Move, Link} {
			got = append(got, describe(e, Label{Name: "Docs"}).msg)
		}
		for _, s := range got {
			if strings.Count(s, "%") != 1 || strings.Count(s, "%1") != 1 {
				t.Errorf("%s: %q", tag, s)
			}
		}
		if w := want[tag]; w != nil && !slices.Equal(got, w) {
			t.Errorf("%s: %q, want %q", tag, got, w)
		}
	}
}

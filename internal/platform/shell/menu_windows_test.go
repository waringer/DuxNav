//go:build windows

package shell

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

type result struct {
	m     *Menu
	items []Item
	err   error
}

func query(t *testing.T, w *Worker, r Request) (*Menu, []Item) {
	t.Helper()
	ch := make(chan result, 1)
	w.Query(context.Background(), r, func(m *Menu, items []Item, err error) { ch <- result{m, items, err} })
	select {
	case res := <-ch:
		if res.err != nil {
			t.Fatal(res.err)
		}
		t.Cleanup(res.m.Close)
		return res.m, res.items
	case <-time.After(20 * time.Second):
		t.Fatal("query timed out")
	}
	return nil, nil
}

// refuseOn leaves exts out of the menus of w.
func refuseOn(t *testing.T, w *Worker, exts []Extension) {
	t.Helper()
	done := make(chan error, 1)
	w.do(func() {
		var r refusal
		var errs []error
		for _, e := range exts {
			errs = append(errs, r.refuse(e.ID))
		}
		done <- errors.Join(errs...)
	})
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func verbs(items []Item) []string {
	var out []string
	for _, it := range items {
		if it.Verb != "" {
			out = append(out, strings.ToLower(it.Verb))
		}
	}
	return out
}

func dump(t *testing.T, items []Item) {
	for _, it := range items {
		switch {
		case it.Separator:
			t.Log("  ----")
		default:
			t.Logf("  %-40q verb=%q cmd=%d sub=%v dis=%v def=%v", it.Label, it.Verb, it.Cmd, it.Sub != 0, it.Disabled, it.Default)
		}
	}
}

// The menus of Windows, without the extensions of other programs: one that
// hangs would hold up the test.
func TestShellMenu(t *testing.T) {
	w, err := NewWorker()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	refuseOn(t, w, Extensions())

	dir := t.TempDir()
	file := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	m, items := query(t, w, Request{Paths: []string{file}})
	dump(t, items)
	vs := verbs(items)
	for _, want := range []string{"copy", "delete", "properties"} {
		if !slices.Contains(vs, want) {
			t.Errorf("verb %q missing in %v", want, vs)
		}
	}
	for i, it := range items {
		if it.Separator && (i == 0 || i == len(items)-1 || items[i-1].Separator) {
			t.Errorf("separator at %d not tidied", i)
		}
	}

	// Every submenu can be expanded (Send to is filled only on demand).
	expanded := 0
	for _, it := range items {
		if it.Sub == 0 {
			continue
		}
		ch := make(chan []Item, 1)
		m.Expand(it.Sub, func(sub []Item) { ch <- sub })
		sub := <-ch
		t.Logf("submenu %q: %d items", it.Label, len(sub))
		dump(t, sub)
		if len(sub) > 0 {
			expanded++
		}
	}
	if expanded == 0 {
		t.Error("no submenu with items (expected at least Send to)")
	}

	// Two entries of one folder share a menu.
	file2 := filepath.Join(dir, "b.txt")
	os.WriteFile(file2, nil, 0o644)
	_, items = query(t, w, Request{Paths: []string{file, file2}})
	if !slices.Contains(verbs(items), "delete") {
		t.Errorf("multi-selection: %v", verbs(items))
	}

	// Folder background and This PC.
	_, items = query(t, w, Request{Folder: dir})
	t.Log("background:")
	dump(t, items)
	if len(items) == 0 {
		t.Error("empty background menu")
	}
	// The access keys of Windows are gone ("&New" is "New"; a literal "&"
	// is "&&" in Windows and does not occur in these menus).
	for _, it := range items {
		if strings.Contains(it.Label, "&") {
			t.Errorf("label with access key: %q", it.Label)
		}
	}
	_, items = query(t, w, Request{Paths: []string{`C:\`}})
	if !slices.Contains(verbs(items), "properties") {
		t.Errorf("drive menu: %v", verbs(items))
	}
	_, items = query(t, w, Request{Folder: ThisPCPath})
	t.Log("This PC background:")
	dump(t, items)
	// The menu of the item This PC (as on the desktop) has its commands
	// (Map network drive, Manage); its background has not.
	_, items = query(t, w, Request{Paths: []string{ThisPCPath}})
	t.Log("This PC:")
	dump(t, items)
	if vs := verbs(items); !slices.Contains(vs, "connectnetworkdrive") || !slices.Contains(vs, "properties") {
		t.Errorf("This PC menu: %v", verbs(items))
	}
}

// Shell items carry their bitmaps: New > Folder in a folder background has
// the folder icon on every Windows install seen so far.
func TestShellMenuIcons(t *testing.T) {
	w, err := NewWorker()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	m, items := query(t, w, Request{Folder: t.TempDir()})
	for _, it := range items {
		if it.Sub == 0 || strings.ToLower(it.Label) != "new" {
			continue
		}
		ch := make(chan []Item, 1)
		m.Expand(it.Sub, func(sub []Item) { ch <- sub })
		for _, s := range <-ch {
			if strings.EqualFold(s.Verb, "NewFolder") {
				if s.Icon == nil || s.Icon.Rect.Empty() {
					t.Fatalf("%q: no icon", s.Label)
				}
				t.Logf("%q: icon %v", s.Label, s.Icon.Rect.Size())
				return
			}
		}
	}
	t.Skip("no New > Folder entry in this shell")
}

// Items with only check mark bitmaps (SetMenuItemBitmaps, as Agent Ransack
// sets its icon) get the unchecked one as icon; item bitmaps win.
func TestReadCheckmarkBitmap(t *testing.T) {
	gdi32 := syscall.NewLazyDLL("gdi32.dll")
	createDIB := gdi32.NewProc("CreateDIBSection")
	deleteObject := gdi32.NewProc("DeleteObject")
	appendMenu := user32.NewProc("AppendMenuW")
	setBitmaps := user32.NewProc("SetMenuItemBitmaps")
	setInfo := user32.NewProc("SetMenuItemInfoW")
	dib := func(px [4]byte) uintptr {
		bi := struct {
			size          uint32
			w, h          int32
			planes, bpp   uint16
			comp, imgSize uint32
			xppm, yppm    int32
			used, imp     uint32
		}{size: 40, w: 2, h: 2, planes: 1, bpp: 32}
		var bits unsafe.Pointer
		h, _, err := createDIB.Call(0, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
		if h == 0 {
			t.Fatal(err)
		}
		t.Cleanup(func() { deleteObject.Call(h) })
		buf := unsafe.Slice((*byte)(bits), 16)
		for i := 0; i < 16; i += 4 {
			copy(buf[i:], px[:])
		}
		return h
	}
	red, blue := dib([4]byte{0, 0, 255, 255}), dib([4]byte{255, 0, 0, 255}) // BGRA
	h, _, _ := procCreatePopupMenu.Call()
	defer procDestroyMenu.Call(h)
	for _, s := range []string{"check", "both", "none"} {
		p, _ := syscall.UTF16PtrFromString(s)
		appendMenu.Call(h, 0, 0, uintptr(unsafe.Pointer(p)))
	}
	setBitmaps.Call(h, 0, 0x400, red, red) // MF_BYPOSITION
	setBitmaps.Call(h, 1, 0x400, red, red)
	mii := menuItemInfo{fMask: miimBitmap, hbmpItem: blue}
	mii.cbSize = uint32(unsafe.Sizeof(mii))
	setInfo.Call(h, 1, 1, uintptr(unsafe.Pointer(&mii)))

	items := (&Menu{}).read(h)
	if len(items) != 3 {
		t.Fatalf("%d items", len(items))
	}
	for i, want := range [][]byte{{255, 0, 0, 255}, {0, 0, 255, 255}, nil} {
		ic := items[i].Icon
		switch {
		case want == nil && ic != nil:
			t.Errorf("%s: icon", items[i].Label)
		case want != nil && ic == nil:
			t.Errorf("%s: no icon", items[i].Label)
		case want != nil && string(ic.Pix[:4]) != string(want):
			t.Errorf("%s: pixel %v; want %v", items[i].Label, ic.Pix[:4], want)
		}
	}
}

// A closed worker takes no work: Query comes back with ErrClosed at once
// instead of waiting for a thread that is gone; Close can be repeated. (For
// Recycle see TestLaneRecycle.)
func TestWorkerClosed(t *testing.T) {
	w, err := NewWorker()
	if err != nil {
		t.Fatal(err)
	}
	w.Close()
	w.Close()
	res := make(chan error, 1)
	w.Query(context.Background(), Request{Folder: ThisPCPath}, func(_ *Menu, _ []Item, err error) { res <- err })
	select {
	case err := <-res:
		if !errors.Is(err, ErrClosed) {
			t.Errorf("after Close: %v, want ErrClosed", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("work for a closed worker blocks")
	}
}

// Close does not wait for ever for a job the thread is stuck in; the thread
// ends once the job does, and a job queued behind it still runs before.
func TestWorkerCloseTimeout(t *testing.T) {
	w, err := NewWorker()
	if err != nil {
		t.Fatal(err)
	}
	release := make(chan struct{})
	started := make(chan struct{})
	w.do(func() { close(started); <-release })
	<-started
	ran := make(chan struct{})
	w.do(func() { close(ran) })

	t0 := time.Now()
	w.Stop()
	if d := time.Since(t0); d > 100*time.Millisecond {
		t.Fatalf("Stop took %v with a stuck job", d)
	}
	w.Wait(150 * time.Millisecond)
	if d := time.Since(t0); d < 100*time.Millisecond || d > 2*time.Second {
		t.Fatalf("Close took %v with a stuck job", d)
	}
	select {
	case <-w.done:
		t.Fatal("the thread ended while its job still ran")
	default:
	}
	close(release)
	select {
	case <-w.done:
	case <-time.After(5 * time.Second):
		t.Fatal("the thread did not end after its job")
	}
	select {
	case <-ran:
	default:
		t.Error("a job queued before Close did not run")
	}
}

// What was asked for a menu that is gone is skipped once the worker gets to
// it: queries with a cancelled context and submenus of a closed menu. The
// request asks for no objects, so a query that is not skipped says so.
func TestSkipGone(t *testing.T) {
	w, err := NewWorker()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	release := make(chan struct{})
	w.do(func() { <-release })

	ctx, cancel := context.WithCancel(context.Background())
	res := make(chan error, 2)
	for _, c := range []context.Context{ctx, context.Background()} {
		w.Query(c, Request{}, func(_ *Menu, _ []Item, err error) { res <- err })
	}
	m := &Menu{w: w}
	m.hmenu, _, _ = procCreatePopupMenu.Call()
	p, _ := syscall.UTF16PtrFromString("Sub")
	user32.NewProc("AppendMenuW").Call(m.hmenu, 0, 0, uintptr(unsafe.Pointer(p)))
	sub := make(chan []Item, 2)
	m.Expand(m.hmenu, func(items []Item) { sub <- items })
	m.Close()
	cancel()
	close(release)
	if err := <-res; !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled query: %v", err)
	}
	if err := <-res; err == nil || errors.Is(err, context.Canceled) {
		t.Errorf("query behind it: %v", err)
	}
	if items := <-sub; items != nil {
		t.Errorf("submenu of a closed menu: %+v", items)
	}
}

// lateCancel is a context that is cancelled after its first Err.
type lateCancel struct {
	context.Context
	asked bool
}

func (c *lateCancel) Err() error {
	if c.asked {
		return context.Canceled
	}
	c.asked = true
	return nil
}

// A menu that went away during its query is released at once and not
// delivered.
func TestShellMenuGone(t *testing.T) {
	w, err := NewWorker()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	ch := make(chan result, 1)
	w.Query(&lateCancel{Context: context.Background()}, Request{Folder: t.TempDir()}, func(m *Menu, items []Item, err error) {
		ch <- result{m, items, err}
	})
	select {
	case res := <-ch:
		if res.m != nil || res.items != nil || !errors.Is(res.err, context.Canceled) {
			t.Fatalf("%+v", res)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("query timed out")
	}
}

// fakeContextMenu is a COM object with the methods of IContextMenu; invoke
// is its InvokeCommand, the others do nothing.
func fakeContextMenu(invoke func()) unsafe.Pointer {
	no := syscall.NewCallback(func() uintptr { return 0x80004001 })
	inv := syscall.NewCallback(func(_, _ uintptr) uintptr { invoke(); return 0 })
	vt := &[64]uintptr{no, no, no, no, inv, no}
	return unsafe.Pointer(&vt)
}

// Invoking is true while a command runs, not while it waits in the queue.
func TestInvoking(t *testing.T) {
	w, err := NewWorker()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	started, release := make(chan struct{}), make(chan struct{})
	m := &Menu{w: w, cm: fakeContextMenu(func() { close(started); <-release })}
	busy := make(chan struct{})
	w.do(func() { <-busy })
	done := make(chan error, 1)
	m.Invoke(0, InvokeOptions{}, func(err error) { done <- err })
	if w.Invoking() {
		t.Error("invoking while the command is queued")
	}
	close(busy)
	<-started
	if !w.Invoking() {
		t.Error("not invoking while the command runs")
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if w.Invoking() {
		t.Error("still invoking after the command")
	}
}

// Items of several folders (search results) get one menu, built at the
// desktop, with the verbs of files.
func TestMixedFolderMenu(t *testing.T) {
	w, err := NewWorker()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	a, b := filepath.Join(t.TempDir(), "a.txt"), filepath.Join(t.TempDir(), "b.txt")
	for _, p := range []string{a, b} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_, items := query(t, w, Request{Paths: []string{a, b}})
	dump(t, items)
	vs := verbs(items)
	for _, want := range []string{"copy", "cut", "delete", "properties"} {
		if !slices.Contains(vs, want) {
			t.Errorf("verb %q missing in %v", want, vs)
		}
	}
}

var (
	procEnumWindows              = user32.NewProc("EnumWindows")
	procGetWindowTextW           = user32.NewProc("GetWindowTextW")
	procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	procIsWindowVisible          = user32.NewProc("IsWindowVisible")
	procPostMessageW             = user32.NewProc("PostMessageW")
)

// closeOwnWindows closes the visible top-level windows of this process and
// returns their titles.
func closeOwnWindows() []string {
	pid := uint32(os.Getpid())
	var titles []string
	cb := syscall.NewCallback(func(h, _ uintptr) uintptr {
		var p uint32
		procGetWindowThreadProcessId.Call(h, uintptr(unsafe.Pointer(&p)))
		if v, _, _ := procIsWindowVisible.Call(h); p == pid && v != 0 {
			var buf [256]uint16
			procGetWindowTextW.Call(h, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
			titles = append(titles, syscall.UTF16ToString(buf[:]))
			procPostMessageW.Call(h, 0x0010, 0, 0) // WM_CLOSE
		}
		return 1
	})
	procEnumWindows.Call(cb, 0)
	return titles
}

// TestShellMenuProperties opens the property sheet of files of two folders
// (it shows briefly on screen, so the check chain skips it).
func TestShellMenuProperties(t *testing.T) {
	w, err := NewWorker()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	a, b := filepath.Join(t.TempDir(), "a.txt"), filepath.Join(t.TempDir(), "b.txt")
	for _, p := range []string{a, b} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	m, items := query(t, w, Request{Paths: []string{a, b}})
	cmd := -1
	for _, it := range items {
		if it.Verb == "properties" {
			cmd = it.Cmd
		}
	}
	if cmd < 0 {
		t.Fatal("no properties")
	}
	ch := make(chan error, 1)
	m.Invoke(cmd, InvokeOptions{}, func(err error) { ch <- err })
	if err := <-ch; err != nil {
		t.Fatal(err)
	}
	// The sheet of both files is titled with the first name and "..." for
	// the rest ("a.txt, ... Properties"; other languages put words before
	// it), without the extension if Explorer hides known ones (on the CI
	// runners: "a, ... Properties").
	isSheet := func(s string) bool { return strings.Contains(s, "a.txt") || strings.Contains(s, "a, ") }
	// The sheet can take well over 5 s on a busy CI runner; wait until it
	// shows (other own windows are closed on the way).
	var titles []string
	for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		titles = append(titles, closeOwnWindows()...)
		if slices.ContainsFunc(titles, isSheet) {
			break
		}
	}
	if !slices.ContainsFunc(titles, isSheet) {
		t.Errorf("no property sheet, windows %q", titles)
	}
}

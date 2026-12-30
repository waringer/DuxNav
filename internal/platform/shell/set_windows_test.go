//go:build windows

package shell

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/waringer/DuxNav/internal/platform/com"
)

const testWait = 5 * time.Second

func testID(n int) string { return fmt.Sprintf("{6D3C1B52-8E5F-4D0A-9A41-0D55E4E7A0%02X}", n) }

func appendItem(hmenu uintptr, id int, label string) {
	p, _ := syscall.UTF16PtrFromString(label)
	user32.NewProc("AppendMenuW").Call(hmenu, 0, uintptr(id), uintptr(unsafe.Pointer(p)))
}

// fakeExt is an extension with one entry that calls what is set.
type fakeExt struct {
	label   string
	hr      uintptr      // of QueryContextMenu
	initHR  uintptr      // of Initialize
	block   func()       // in QueryContextMenu
	invoke  func()       // in InvokeCommand
	queries atomic.Int32 // calls of QueryContextMenu
	refs    atomic.Int32
	folder  atomic.Uintptr // arguments of Initialize
	data    atomic.Uintptr

	initVt, menuVt *[64]uintptr
}

// object returns the IUnknown of the extension with one reference.
func (f *fakeExt) object() unsafe.Pointer {
	if f.menuVt == nil {
		qi := syscall.NewCallback(func(this, riid, out uintptr) uintptr {
			switch *(*com.GUID)(comPtr(riid)) {
			case com.IIDIUnknown, iidIContextMenu:
				*(*uintptr)(comPtr(out)) = uintptr(unsafe.Pointer(&f.menuVt))
			case iidIShellExtInit:
				*(*uintptr)(comPtr(out)) = uintptr(unsafe.Pointer(&f.initVt))
			default:
				*(*uintptr)(comPtr(out)) = 0
				return eNoInterface
			}
			f.refs.Add(1)
			return 0
		})
		add := syscall.NewCallback(func(uintptr) uintptr { return uintptr(f.refs.Add(1)) })
		rel := syscall.NewCallback(func(uintptr) uintptr { return uintptr(f.refs.Add(-1)) })
		f.initVt = &[64]uintptr{qi, add, rel, syscall.NewCallback(func(_, folder, data, _ uintptr) uintptr {
			f.folder.Store(folder)
			f.data.Store(data)
			return f.initHR
		})}
		f.menuVt = &[64]uintptr{
			qi, add, rel,
			syscall.NewCallback(func(_, hmenu, _, first, _, _ uintptr) uintptr {
				f.queries.Add(1)
				if f.block != nil {
					f.block()
				}
				if f.hr != 0 {
					return f.hr
				}
				if f.label != "" {
					appendItem(hmenu, int(first), f.label)
				}
				return 1
			}),
			syscall.NewCallback(func(_, _ uintptr) uintptr { f.invoke(); return 0 }),
			syscall.NewCallback(func(_, _, _, _, _, _ uintptr) uintptr { return 0x80004001 }),
		}
	}
	f.refs.Add(1)
	return unsafe.Pointer(&f.menuVt)
}

type part struct {
	ext   Extension
	m     *Menu
	items []Item
	err   error
}

// fakeSet is a set whose shell asks for exts in their order. The base menu
// has the entry "base".
func fakeSet(t *testing.T, exts ...*fakeExt) *Set {
	t.Helper()
	var list []Extension
	byID := map[string]*fakeExt{}
	for i, f := range exts {
		e := Extension{ID: testID(i), Name: fmt.Sprint("ext", i)}
		list = append(list, e)
		byID[e.ID] = f
	}
	s, err := newSet(func() []Extension { return list })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	<-s.listed
	s.query = func(b *baseWorker, ctx context.Context, r Request) (*Menu, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		for _, e := range list {
			b.refuse.asked = append(b.refuse.asked, e.ID)
		}
		m := &Menu{w: b.w, cm: fakeContextMenu(func() {})}
		m.hmenu, _, _ = procCreatePopupMenu.Call()
		appendItem(m.hmenu, idFirst, "base")
		return m, nil
	}
	s.create = func(e Extension) (unsafe.Pointer, error) {
		if f := byID[e.ID]; f != nil {
			return f.object(), nil
		}
		return nil, errors.New("no such extension")
	}
	return s
}

// ask queries s and returns the base menu and the channel of the parts.
func ask(t *testing.T, s *Set, ctx context.Context, r Request) (result, []Extension, chan part) {
	t.Helper()
	type base struct {
		result
		exts []Extension
	}
	ch, parts := make(chan base, 1), make(chan part, 100)
	s.Query(ctx, r, func(m *Menu, items []Item, exts []Extension, err error) {
		ch <- base{result{m, items, err}, exts}
	}, func(e Extension, m *Menu, items []Item, err error) {
		parts <- part{e, m, items, err}
	})
	select {
	case b := <-ch:
		if b.m != nil {
			t.Cleanup(b.m.Close)
		}
		return b.result, b.exts, parts
	case <-time.After(20 * time.Second):
		t.Fatal("no base menu")
	}
	return result{}, nil, nil
}

func next(t *testing.T, parts chan part) part {
	t.Helper()
	select {
	case p := <-parts:
		return p
	case <-time.After(20 * time.Second):
		t.Fatal("no part")
	}
	return part{}
}

func labels(items []Item) []string {
	var out []string
	for _, it := range items {
		if !it.Separator {
			out = append(out, it.Label)
		}
	}
	return out
}

// The base menu comes with the extensions in the order the shell asked for
// them; a hanging one keeps back neither the base menu nor the others, also
// not those of the next query.
func TestSetHang(t *testing.T) {
	release := make(chan struct{})
	hang := &fakeExt{label: "late", block: func() { <-release }}
	s := fakeSet(t, hang, &fakeExt{label: "B"}, &fakeExt{label: "C"})
	r := Request{Folder: t.TempDir()}
	var first chan part
	for i := range 3 {
		base, exts, parts := ask(t, s, context.Background(), r)
		if base.err != nil || !slices.Equal(labels(base.items), []string{"base"}) {
			t.Fatalf("base: %+v", base)
		}
		if len(exts) != 3 || exts[0].Name != "ext0" || exts[1].Name != "ext1" || exts[2].Name != "ext2" {
			t.Fatalf("extensions: %+v", exts)
		}
		got := map[string]string{}
		for range 2 {
			p := next(t, parts)
			if p.m == nil || p.err != nil {
				t.Fatalf("part: %+v", p)
			}
			p.m.Close()
			got[p.ext.Name] = strings.Join(labels(p.items), ",")
		}
		if got["ext1"] != "B" || got["ext2"] != "C" {
			t.Fatalf("parts: %v", got)
		}
		if i == 0 {
			first = parts
			waitFor(t, func() bool { return hang.queries.Load() == 1 })
		}
	}
	// Of the two queries behind the hanging one only the last is asked.
	close(release)
	if p := next(t, first); p.err != nil || !slices.Equal(labels(p.items), []string{"late"}) {
		t.Fatalf("late part: %+v", p)
	}
	waitFor(t, func() bool { return hang.queries.Load() >= 2 })
	done := make(chan struct{})
	s.exts[testID(0)].w.do(func() { close(done) })
	<-done
	if n := hang.queries.Load(); n != 2 {
		t.Errorf("the hanging extension was asked %d times, want 2", n)
	}
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(testWait); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("timed out")
		}
	}
}

// A query that waits behind a hanging extension ends as cancelled when a
// newer one takes its place.
func TestSetReplace(t *testing.T) {
	release := make(chan struct{})
	hang := &fakeExt{label: "X", block: func() { <-release }}
	s := fakeSet(t, hang)
	r := Request{Folder: t.TempDir()}
	_, _, a := ask(t, s, context.Background(), r)
	waitFor(t, func() bool { return hang.queries.Load() == 1 })
	_, _, b := ask(t, s, context.Background(), r)
	_, _, c := ask(t, s, context.Background(), r)
	if p := next(t, b); !errors.Is(p.err, context.Canceled) || p.m != nil {
		t.Errorf("replaced: %+v", p)
	}
	close(release)
	for _, ch := range []chan part{a, c} {
		p := next(t, ch)
		if p.err != nil || len(p.items) != 1 {
			t.Fatalf("%+v", p)
		}
		p.m.Close()
	}
}

// An extension that fails or has nothing to say has no entries; it holds no
// objects afterwards.
func TestSetNoEntries(t *testing.T) {
	const eFail = 0x80004005
	failed, refused, empty := &fakeExt{label: "X", hr: eFail}, &fakeExt{label: "X", initHR: eFail}, &fakeExt{}
	s := fakeSet(t, failed, refused, empty, nil)
	create := s.create
	s.create = func(e Extension) (unsafe.Pointer, error) {
		if e.ID == testID(3) {
			return nil, errors.New("no DLL")
		}
		return create(e)
	}
	_, exts, parts := ask(t, s, context.Background(), Request{Folder: t.TempDir()})
	if len(exts) != 4 {
		t.Fatalf("extensions: %+v", exts)
	}
	for range 4 {
		if p := next(t, parts); p.m != nil || p.items != nil || p.err != nil {
			t.Errorf("%+v", p)
		}
	}
	if n := refused.queries.Load(); n != 0 {
		t.Error("asked after Initialize failed")
	}
	for i, f := range []*fakeExt{failed, refused, empty} {
		if n := f.refs.Load(); n != 0 {
			t.Errorf("%d: %d references left", i, n)
		}
	}
}

// Initialize gets the folder for its background and the data object for
// items, not both; the menu lives until it is closed and then lets go.
func TestSetInitialize(t *testing.T) {
	f := &fakeExt{label: "X"}
	s := fakeSet(t, f)
	dir := t.TempDir()
	file := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, r := range []Request{{Folder: dir}, {Paths: []string{file}}, {Paths: []string{file}, Folder: dir}} {
		_, _, parts := ask(t, s, context.Background(), r)
		p := next(t, parts)
		if p.m == nil {
			t.Fatalf("%+v", p)
		}
		if items := len(r.Paths) > 0; (f.data.Load() != 0) != items || (f.folder.Load() != 0) == items {
			t.Errorf("%+v: folder %x, data %x", r, f.folder.Load(), f.data.Load())
		}
		if f.refs.Load() == 0 {
			t.Error("the menu holds no object")
		}
		p.m.Close()
		waitFor(t, func() bool { return f.refs.Load() == 0 })
	}
}

// A command of an extension that does not return keeps only its worker.
func TestSetInvoke(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	a := &fakeExt{label: "A", invoke: func() { close(started); <-release }}
	s := fakeSet(t, a, &fakeExt{label: "B"})
	r := Request{Folder: t.TempDir()}
	_, _, parts := ask(t, s, context.Background(), r)
	for range 2 {
		if p := next(t, parts); p.ext.Name == "ext0" {
			p.m.Invoke(p.items[0].Cmd, InvokeOptions{}, nil)
		}
	}
	<-started
	for id, want := range map[string]bool{"": false, testID(0): true, testID(1): false, testID(9): false} {
		if s.Invoking(id) != want {
			t.Errorf("invoking %q: %v", id, !want)
		}
	}
	_, _, parts = ask(t, s, context.Background(), r)
	if p := next(t, parts); p.ext.Name != "ext1" || len(p.items) != 1 {
		t.Errorf("%+v", p)
	}
	close(release)
	if p := next(t, parts); p.ext.Name != "ext0" || len(p.items) != 1 {
		t.Errorf("%+v", p)
	}
}

// A cancelled query asks no extension; one that is cancelled while an
// extension works delivers nothing and lets go of it.
func TestSetCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	started, release := make(chan struct{}), make(chan struct{})
	f := &fakeExt{label: "X", block: func() { close(started); <-release }}
	s := fakeSet(t, f)
	r := Request{Folder: t.TempDir()}
	_, _, parts := ask(t, s, ctx, r)
	<-started
	cancel()
	close(release)
	if p := next(t, parts); p.m != nil || !errors.Is(p.err, context.Canceled) {
		t.Errorf("%+v", p)
	}
	if n := f.refs.Load(); n != 0 {
		t.Errorf("%d references left", n)
	}
	if base, _, _ := ask(t, s, ctx, r); base.m != nil || !errors.Is(base.err, context.Canceled) {
		t.Errorf("%+v", base)
	}
	if n := f.queries.Load(); n != 1 {
		t.Errorf("%d queries", n)
	}
}

// A query cancelled before its turn on the extension's worker does not ask
// the extension.
func TestSetCancelWaiting(t *testing.T) {
	release := make(chan struct{})
	f := &fakeExt{label: "X", block: func() { <-release }}
	s := fakeSet(t, f)
	r := Request{Folder: t.TempDir()}
	ask(t, s, context.Background(), r)
	waitFor(t, func() bool { return f.queries.Load() == 1 })
	ctx, cancel := context.WithCancel(context.Background())
	_, _, parts := ask(t, s, ctx, r)
	cancel()
	close(release)
	if p := next(t, parts); !errors.Is(p.err, context.Canceled) {
		t.Errorf("%+v", p)
	}
	if n := f.queries.Load(); n != 1 {
		t.Errorf("%d queries", n)
	}
}

// Close does not wait long for hanging extensions, however many, and a
// closed set takes no queries.
func TestSetClose(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	var hang []*fakeExt
	for range 3 {
		hang = append(hang, &fakeExt{label: "X", block: func() { <-release }})
	}
	s := fakeSet(t, hang...)
	ask(t, s, context.Background(), Request{Folder: t.TempDir()})
	for _, f := range hang {
		waitFor(t, func() bool { return f.queries.Load() == 1 })
	}
	t0 := time.Now()
	s.Stop()
	if d := time.Since(t0); d > 500*time.Millisecond {
		t.Errorf("Stop took %v", d)
	}
	s.Close()
	if d := time.Since(t0); d > closeWait+time.Second {
		t.Errorf("Close took %v", d)
	}
	if base, _, _ := ask(t, s, context.Background(), Request{Folder: t.TempDir()}); !errors.Is(base.err, ErrClosed) {
		t.Errorf("%+v", base)
	}
	parts := make(chan error, 1)
	s.ask(Extension{ID: testID(9)}, &extQuery{ctx: context.Background(), done: func(_ *Menu, _ []Item, err error) { parts <- err }})
	select {
	case err := <-parts:
		if !errors.Is(err, ErrClosed) {
			t.Error(err)
		}
	case <-time.After(testWait):
		t.Fatal("no answer from a closed set")
	}
}

// Without the list the menu comes in one part; nothing waits for it.
func TestSetNoList(t *testing.T) {
	release := make(chan struct{})
	s, err := newSet(func() []Extension { <-release; return []Extension{{ID: testID(0)}} })
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.query = func(b *baseWorker, _ context.Context, _ Request) (*Menu, error) {
		return &Menu{w: b.w, cm: fakeContextMenu(func() {})}, nil
	}
	if base, exts, _ := ask(t, s, context.Background(), Request{}); base.err != nil || len(exts) != 0 {
		t.Errorf("%+v %v", base, exts)
	}
	if s.base.hidden {
		t.Error("hidden without a list")
	}
	close(release)
	<-s.listed
	ask(t, s, context.Background(), Request{})
	if !s.base.hidden {
		t.Error("not hidden with the list")
	}
}

// A refused class cannot be created in its apartment, and the attempt is
// noted once, in order. Other apartments do not see the refusal.
func TestRefuse(t *testing.T) {
	create := func(id string) error {
		g, _ := guidOf(id)
		p, err := com.CreateInstance(&g, &iidIContextMenu)
		com.Release(p)
		return err
	}
	run := func(f func()) {
		w, err := NewWorker()
		if err != nil {
			t.Fatal(err)
		}
		defer w.Close()
		done := make(chan struct{})
		w.do(func() { defer close(done); f() })
		<-done
	}
	var r refusal
	run(func() {
		for _, i := range []int{20, 21, 22} {
			if err := r.refuse(testID(i)); err != nil {
				t.Error(err)
			}
		}
		for _, i := range []int{22, 20, 22} {
			var e *com.Error
			if err := create(testID(i)); !errors.As(err, &e) || uint32(e.HR) != classUnavailable {
				t.Errorf("created: %v", err)
			}
		}
		if want := []string{testID(22), testID(20)}; !slices.Equal(r.asked, want) {
			t.Errorf("asked %v, want %v", r.asked, want)
		}
		run(func() { create(testID(21)) })
		if len(r.asked) != 2 {
			t.Errorf("asked from another apartment: %v", r.asked)
		}
	})
}

func TestExtensionFilter(t *testing.T) {
	for _, c := range []struct {
		dll, model string
		want       bool
	}{
		{`C:\Program Files\X\x.dll`, "Apartment", true},
		{`C:\Program Files\X\x.dll`, "both", true},
		{`C:\Program Files\X\x.dll`, "Free", false},
		{`C:\Program Files\X\x.dll`, "", false},
		{`c:\windows\system32\shell32.dll`, "Apartment", false},
		{`C:\Windows.old\x.dll`, "Apartment", true},
		{`mscoree.dll`, "Both", false},
		{``, "Both", false},
	} {
		if got := separable(c.dll, c.model, `C:\Windows`); got != c.want {
			t.Errorf("%q %q: %v", c.dll, c.model, got)
		}
	}
	id := testID(1)
	for _, c := range [][3]string{
		{"7-Zip", strings.ToLower(id), id},
		{" " + id + " ", "", id},
		{id, "not one", id},
		{"key", "value", ""},
	} {
		if got := handlerID(c[0], c[1]); got != c[2] {
			t.Errorf("%q: %q", c, got)
		}
	}
	for _, c := range [][4]string{
		{"7-Zip", "Title", `C:\x.dll`, "7-Zip"},
		{id, "Title", `C:\x.dll`, "Title"},
		{"", "", `C:\x.dll`, "x.dll"},
	} {
		if got := extensionName(c[0], c[1], c[2]); got != c[3] {
			t.Errorf("%q: %q", c, got)
		}
	}
}

// The property sheet of items of several folders runs on a worker of its own.
func TestPropertiesWorker(t *testing.T) {
	old := showProperties
	defer func() { showProperties = old }()
	tid := make(chan uintptr, 1)
	release := make(chan struct{})
	showProperties = func(uintptr, []string) error {
		id, _, _ := procGetCurrentThreadID.Call()
		tid <- id
		<-release
		return nil
	}
	w, err := NewWorker()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	vt := *(**[64]uintptr)(fakeContextMenu(func() { t.Error("invoked") }))
	vt[5] = syscall.NewCallback(func(_, _, _, _, buf, _ uintptr) uintptr {
		verb, _ := syscall.UTF16FromString("properties")
		copy((*[20]uint16)(comPtr(buf))[:], verb)
		return 0
	})
	m := &Menu{w: w, spread: []string{"a", "b"}, cm: unsafe.Pointer(&vt)}
	done := make(chan error, 1)
	m.Invoke(0, InvokeOptions{}, func(err error) { done <- err })
	if id := <-tid; id == w.tid {
		t.Error("on the menu worker")
	}
	free := make(chan struct{})
	w.do(func() { close(free) })
	select {
	case <-free:
	case <-time.After(testWait):
		t.Fatal("the menu worker waits for the sheet")
	}
	if w.Invoking() {
		t.Error("the menu worker is invoking")
	}
	close(release)
	if err := <-done; err != nil {
		t.Error(err)
	}
	w.Close()
	select {
	case <-w.props.done:
	case <-time.After(testWait):
		t.Error("the worker of the sheet stays")
	}
}

func TestANSI(t *testing.T) {
	p := ansi(`C:\dir\`)
	if got := string(unsafe.Slice(p, 8)); got != "C:\\dir\\\x00" {
		t.Errorf("%q", got)
	}
}

// stuck reports whether the worker of the extension id is held up in a call:
// a job behind it does not run.
func stuck(s *Set, id string) bool {
	s.mu.Lock()
	x := s.exts[id]
	s.mu.Unlock()
	if x == nil || x.w == nil {
		return false
	}
	free := make(chan struct{})
	x.w.do(func() { close(free) })
	select {
	case <-free:
		return false
	case <-time.After(time.Second):
		return true
	}
}

// The parts of a real menu have the entries of the menu of the shell. An
// extension of this machine that hangs is left out of both.
func TestShellMenuSplit(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	reqs := []Request{{Paths: []string{file}}, {Folder: dir}, {Paths: []string{dir}}}

	s, err := NewSet()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	select {
	case <-s.listed:
	case <-time.After(20 * time.Second):
		t.Fatal("no list of the extensions")
	}
	t.Logf("%d extensions", len(s.list))
	var hung []Extension
	hangs := func(e Extension) bool { return slices.Contains(hung, e) }
	giveUp := func(e Extension, what string) {
		if !stuck(s, e.ID) {
			t.Fatalf("%s: no %s, but its worker is free", e.Name, what)
		}
		t.Logf("%s (%s) hangs, left out", e.Name, e.DLL)
		hung = append(hung, e)
	}
	bases := make([][]string, len(reqs))
	exts := make([]map[Extension][]string, len(reqs)) // the entries of each
	for i, r := range reqs {
		base, asked, parts := ask(t, s, context.Background(), r)
		if base.err != nil {
			t.Fatal(base.err)
		}
		bases[i], exts[i] = labels(base.items), map[Extension][]string{}
		waiting := slices.DeleteFunc(slices.Clone(asked), hangs)
		deadline := time.After(testWait)
		for len(waiting) > 0 {
			var p part
			select {
			case p = <-parts:
			case <-deadline:
				for _, e := range waiting {
					giveUp(e, "part")
				}
				waiting = nil
				continue
			}
			if hangs(p.ext) { // came back after all
				continue
			}
			if p.err != nil {
				t.Fatal(p.err)
			}
			waiting = slices.DeleteFunc(waiting, func(e Extension) bool { return e == p.ext })
			t.Logf("%s: %q", p.ext.Name, labels(p.items))
			exts[i][p.ext] = labels(p.items)
			for _, it := range p.items {
				if it.Sub == 0 || hangs(p.ext) {
					continue
				}
				sub := make(chan []Item, 1)
				p.m.Expand(it.Sub, func(items []Item) { sub <- items })
				select {
				case items := <-sub:
					if len(items) == 0 {
						t.Errorf("%s: submenu %q is empty", p.ext.Name, it.Label)
					}
				case <-time.After(testWait):
					giveUp(p.ext, "submenu")
				}
			}
			if p.m != nil {
				p.m.Close()
			}
		}
	}
	s.Close()

	w, err := NewWorker()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	refuseOn(t, w, hung)
	for i, r := range reqs {
		m, items := query(t, w, r)
		want, got := labels(items), bases[i]
		m.Close()
		for e, l := range exts[i] {
			if !hangs(e) {
				got = append(got, l...)
			}
		}
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("request %d:\n got %q\nwant %q", i, got, want)
		}
	}
}

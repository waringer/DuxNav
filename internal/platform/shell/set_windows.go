//go:build windows

package shell

import (
	"context"
	"errors"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/platform/com"
)

var (
	iidIShellExtInit = com.GUID{Data1: 0x000214E8, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}

	procWideCharToMultiByte = kernel32.NewProc("WideCharToMultiByte")
)

// Set builds the context menus of the shell in parts: the base menu without
// the extensions of other programs on one worker, and every extension the
// shell would have asked on a worker of its own. An extension that hangs
// holds up only itself.
//
// The extensions are created from their DLLs, not through COM: an extension
// created through COM in another apartment makes the shell load it in the
// base menu again, past the refused class.
type Set struct {
	listed chan struct{} // closed once list is there
	list   []Extension

	// Replaced in tests.
	query  func(*baseWorker, context.Context, Request) (*Menu, error) // base thread
	create func(Extension) (unsafe.Pointer, error)                    // IUnknown, on the worker of it

	mu     sync.Mutex
	base   *baseWorker
	lost   map[*Worker]bool // base workers given up that still run
	exts   map[string]*extWorker
	closed bool
}

// baseWorker is a worker of base menus with the refusals of its apartment:
// they hold only there, so a new worker refuses the extensions anew.
type baseWorker struct {
	w      *Worker
	refuse refusal // its thread
	names  map[string]Extension
	hidden bool // names are refused (its thread)

	running *baseQuery // the query it runs now (Set.mu); nil between queries
}

// baseQuery is a query running on a base worker.
type baseQuery struct {
	ctx   context.Context
	start time.Time
}

// baseGiveUp is how long a query of a menu that is gone may hang on the base
// worker before the next menu gets a new worker. Variable for the tests.
var baseGiveUp = 10 * time.Second

// NewSet starts the worker of the base menu and, in the background, the list
// of the extensions. Until that is there menus come in one part, as the
// shell builds them.
func NewSet() (*Set, error) { return newSet(Extensions) }

func newSet(list func() []Extension) (*Set, error) {
	w, err := NewWorker()
	if err != nil {
		return nil, err
	}
	s := &Set{
		base:   &baseWorker{w: w},
		lost:   map[*Worker]bool{},
		query:  func(b *baseWorker, ctx context.Context, r Request) (*Menu, error) { return b.w.query(ctx, r) },
		create: createExtension,
		listed: make(chan struct{}),
		exts:   map[string]*extWorker{},
	}
	go func() {
		s.list = list()
		close(s.listed)
	}()
	return s, nil
}

// Invoking reports whether a command of the extension id, or of a base menu
// if id is empty, is running now.
func (s *Set) Invoking(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id == "" {
		return s.base.w.Invoking()
	}
	x := s.exts[id]
	return x != nil && x.w != nil && x.w.Invoking()
}

// Query builds the menu of r. base gets the base menu and the extensions the
// shell would have asked, in its order; after that part is called once for
// each of them, in any order: with its menu, without one if it has no
// entries for r (an extension that fails has none), or with an error if it
// was not asked (ctx cancelled, set closed). Without a base menu there are no
// parts. A cancelled ctx skips what is left.
func (s *Set) Query(ctx context.Context, r Request, base func(*Menu, []Item, []Extension, error), part func(Extension, *Menu, []Item, error)) {
	b, err := s.baseFor()
	if err != nil {
		go base(nil, nil, nil, err)
		return
	}
	if !b.w.do(func() {
		s.hide(b)
		b.refuse.asked = nil
		if ctx.Err() == nil {
			s.mu.Lock()
			b.running = &baseQuery{ctx: ctx, start: time.Now()}
			s.mu.Unlock()
		}
		m, err := s.query(b, ctx, r)
		s.mu.Lock()
		b.running = nil
		s.mu.Unlock()
		if err == nil && ctx.Err() != nil { // went away during the query
			m.release()
			err = ctx.Err()
		}
		if err != nil {
			base(nil, nil, nil, err)
			return
		}
		var exts []Extension
		for _, id := range b.refuse.asked {
			exts = append(exts, b.names[id])
		}
		base(m, m.read(m.hmenu), exts, nil)
		for _, e := range exts {
			s.ask(e, &extQuery{ctx: ctx, r: r, done: func(m *Menu, items []Item, err error) { part(e, m, items, err) }})
		}
	}) {
		go base(nil, nil, nil, ErrClosed)
	}
}

// baseFor returns the base worker for a new query. A worker whose query hangs
// for baseGiveUp after its menu went away is given up first (its thread ends
// once the query returns), unless maxLost of them hang already.
func (s *Set) baseFor() (*baseWorker, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, ErrClosed
	}
	q := s.base.running
	if q == nil || q.ctx.Err() == nil || time.Since(q.start) < baseGiveUp {
		return s.base, nil
	}
	if len(s.lost) >= maxLost {
		return nil, ErrNotResponding
	}
	w, err := NewWorker()
	if err != nil {
		return nil, err
	}
	old := s.base.w
	dlog.Errorf("shell menu: base worker hangs for %v, replaced", time.Since(q.start).Round(time.Second))
	old.Stop()
	s.lost[old] = true
	go func() {
		<-old.done
		s.mu.Lock()
		delete(s.lost, old)
		s.mu.Unlock()
	}()
	s.base = &baseWorker{w: w}
	return s.base, nil
}

// hide refuses the extensions in the apartment of b once their list is there
// (thread of b).
func (s *Set) hide(b *baseWorker) {
	if b.hidden {
		return
	}
	select {
	case <-s.listed:
	default:
		return
	}
	b.hidden = true
	b.names = map[string]Extension{}
	for _, e := range s.list {
		if err := b.refuse.refuse(e.ID); err != nil {
			dlog.Errorf("shell extension %s: %v", e.Name, err) // stays in the base menu
			continue
		}
		b.names[e.ID] = e
	}
}

// Close stops all workers and waits for them to end, for at most closeWait
// in all; a worker that hangs ends with the process.
func (s *Set) Close() {
	s.Stop()
	s.Wait(closeWait)
}

// Stop is Close without the waiting.
func (s *Set) Stop() {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	for _, w := range s.workers() {
		w.Stop()
	}
}

// Wait waits for the workers to end after Stop, for at most d in all.
func (s *Set) Wait(d time.Duration) {
	end := time.Now().Add(d)
	for _, w := range s.workers() {
		w.Wait(time.Until(end))
	}
}

// workers returns all workers running; none is added once closed is set.
func (s *Set) workers() []*Worker {
	s.mu.Lock()
	defer s.mu.Unlock()
	ws := []*Worker{s.base.w}
	for _, e := range s.exts {
		if e.w != nil {
			ws = append(ws, e.w)
		}
	}
	return ws
}

// extWorker asks one extension. One query waits at most: a newer one takes
// its place, so a hanging extension collects none.
type extWorker struct {
	e    Extension
	w    *Worker // nil before the first query (Set.mu)
	mu   sync.Mutex
	next *extQuery
}

type extQuery struct {
	ctx  context.Context
	r    Request
	done func(*Menu, []Item, error)
}

// ask queues q for the worker of e, starting it first if needed.
func (s *Set) ask(e Extension, q *extQuery) {
	s.mu.Lock()
	x := s.exts[e.ID]
	if x == nil {
		x = &extWorker{e: e}
		s.exts[e.ID] = x
	}
	s.mu.Unlock()
	x.mu.Lock()
	old := x.next
	x.next = q
	x.mu.Unlock()
	if old != nil {
		go old.done(nil, nil, context.Canceled)
		return // the job of old takes q
	}
	go func() {
		w, err := s.start(x)
		if err == nil && !w.do(func() { x.run(s) }) {
			err = ErrClosed
		}
		if err != nil {
			if q := x.take(); q != nil {
				q.done(nil, nil, err)
			}
		}
	}()
}

// start returns the worker of x, starting it first.
func (s *Set) start(x *extWorker) (*Worker, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, ErrClosed
	}
	if x.w == nil {
		w, err := NewWorker()
		if err != nil {
			return nil, err
		}
		x.w = w
	}
	return x.w, nil
}

func (x *extWorker) take() *extQuery {
	x.mu.Lock()
	defer x.mu.Unlock()
	q := x.next
	x.next = nil
	return q
}

// run answers the waiting query (thread of the worker).
func (x *extWorker) run(s *Set) {
	q := x.take()
	if q == nil {
		return
	}
	if err := q.ctx.Err(); err != nil {
		q.done(nil, nil, err)
		return
	}
	m, err := x.query(s, q.r)
	if cerr := q.ctx.Err(); cerr != nil {
		if m != nil {
			m.release()
		}
		q.done(nil, nil, cerr)
		return
	}
	if err != nil {
		q.done(nil, nil, nil) // no entries, as in the menu of the shell
		return
	}
	items := m.read(m.hmenu)
	if len(items) == 0 {
		m.release()
		m = nil
	}
	q.done(m, items, nil)
}

// query builds the menu of the extension for r.
func (x *extWorker) query(s *Set, r Request) (_ *Menu, err error) {
	m := &Menu{w: x.w, owner: r.Owner, dir: r.dir(), ext: true}
	defer func() {
		if err != nil {
			m.release()
		}
	}()
	if len(r.Paths) > 0 {
		m.data, err = com.UIObjectOf(r.Owner, r.Paths, &iidIDataObject)
	} else {
		m.folder, err = parse(r.Folder)
	}
	if err != nil {
		return nil, err
	}
	ext, err := s.create(x.e)
	if err != nil {
		return nil, err
	}
	defer com.Release(ext)
	if init := com.QueryInterface(ext, &iidIShellExtInit); init != nil {
		// IShellExtInit::Initialize(pidlFolder, pdtobj, hkeyProgID)
		hr := com.Call(init, 3, uintptr(m.folder), uintptr(m.data), 0)
		com.Release(init)
		if err := com.Check("Initialize", hr); err != nil {
			return nil, err
		}
	}
	if m.cm = com.QueryInterface(ext, &iidIContextMenu); m.cm == nil {
		return nil, errors.New("no IContextMenu")
	}
	if err := m.fill(r); err != nil {
		return nil, err
	}
	return m, nil
}

// createExtension creates e from its DLL, which stays loaded.
func createExtension(e Extension) (unsafe.Pointer, error) {
	g, err := guidOf(e.ID)
	if err != nil {
		return nil, err
	}
	h, err := windows.LoadLibraryEx(e.DLL, 0, windows.LOAD_WITH_ALTERED_SEARCH_PATH)
	if err != nil {
		return nil, err
	}
	p, err := windows.GetProcAddress(h, "DllGetClassObject")
	if err != nil {
		return nil, err
	}
	var f, ext unsafe.Pointer
	hr, _, _ := syscall.SyscallN(p, uintptr(unsafe.Pointer(&g)), uintptr(unsafe.Pointer(&iidIClassFactory)), uintptr(unsafe.Pointer(&f)))
	if err := com.Check("DllGetClassObject", hr); err != nil {
		return nil, err
	}
	defer com.Release(f)
	// IClassFactory::CreateInstance(pUnkOuter, riid, ppv)
	if err := com.Check("CreateInstance", com.Call(f, 3, 0, uintptr(unsafe.Pointer(&com.IIDIUnknown)), uintptr(unsafe.Pointer(&ext)))); err != nil {
		return nil, err
	}
	return ext, nil
}

// ansi is s in the ANSI code page, zero-terminated; nil if it has no such
// form.
func ansi(s string) *byte {
	w, err := syscall.UTF16FromString(s)
	if err != nil {
		return nil
	}
	buf := make([]byte, 3*len(w))
	n, _, _ := procWideCharToMultiByte.Call(0, 0, uintptr(unsafe.Pointer(&w[0])), uintptr(len(w)), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0, 0)
	if n == 0 {
		return nil
	}
	return &buf[0]
}

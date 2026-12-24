//go:build windows

package shell

import (
	"context"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/platform/com"
)

var iidIFileOperationProgressSink = com.GUID{Data1: 0x04b0f1a7, Data2: 0x9490, Data3: 0x44bc, Data4: [8]byte{0x96, 0xe1, 0x42, 0x96, 0xa3, 0x12, 0x52, 0xe2}}

// sigdnFileSysPath asks IShellItem::GetDisplayName for the file system path.
const sigdnFileSysPath = 0x80058000

// deleteSink is an IFileOperationProgressSink implemented in Go. It reports
// every deleted item with the item it became in the recycle bin, and stops
// the operation before the next item once ctx is cancelled.
type deleteSink struct {
	vtbl *[19]uintptr // must stay the first field: the COM object pointer
	refs int32
	ctx  context.Context
	done func(orig, bin string)
	// The first item the shell failed to delete (not a cancel by the user)
	// and its HRESULT: with FOF_NOERRORUI the shell reports it only here
	// and then calls the operation aborted.
	failed     uintptr
	failedPath string
	noBin      bool         // stopped before an item that cannot go to the recycle bin
	exact      *exactDelete // nil: the items are taken by their paths
}

var (
	sinkVtbl     [19]uintptr
	sinkVtblOnce sync.Once
	sinksMu      sync.Mutex
	sinks        = map[uintptr]*deleteSink{} // keeps them alive while COM holds them
)

func newDeleteSink(ctx context.Context, done func(orig, bin string)) *deleteSink {
	sinkVtblOnce.Do(initSinkVtbl)
	s := &deleteSink{vtbl: &sinkVtbl, refs: 1, ctx: ctx, done: done}
	sinksMu.Lock()
	sinks[uintptr(unsafe.Pointer(s))] = s
	sinksMu.Unlock()
	return s
}

// close forgets the sink; COM must not use it any more (after Unadvise).
func (s *deleteSink) close() {
	sinksMu.Lock()
	delete(sinks, uintptr(unsafe.Pointer(s)))
	sinksMu.Unlock()
}

func (s *deleteSink) ptr() uintptr { return uintptr(unsafe.Pointer(s)) }

func sinkOf(this uintptr) *deleteSink {
	sinksMu.Lock()
	defer sinksMu.Unlock()
	return sinks[this]
}

func initSinkVtbl() {
	ok0 := syscall.NewCallback(func(this uintptr) uintptr { return 0 })
	ok1 := syscall.NewCallback(func(this, a uintptr) uintptr { return 0 })
	ok2 := syscall.NewCallback(func(this, a, b uintptr) uintptr { return 0 })
	ok3 := syscall.NewCallback(func(this, a, b, c uintptr) uintptr { return 0 })
	ok4 := syscall.NewCallback(func(this, a, b, c, d uintptr) uintptr { return 0 })
	ok5 := syscall.NewCallback(func(this, a, b, c, d, e uintptr) uintptr { return 0 })
	ok6 := syscall.NewCallback(func(this, a, b, c, d, e, f uintptr) uintptr { return 0 })
	ok7 := syscall.NewCallback(func(this, a, b, c, d, e, f, g uintptr) uintptr { return 0 })
	sinkVtbl = [19]uintptr{
		syscall.NewCallback(sinkQueryInterface),
		syscall.NewCallback(sinkAddRef),
		syscall.NewCallback(sinkRelease),
		ok0, // StartOperations
		ok1, // FinishOperations
		ok3, // PreRenameItem
		ok5, // PostRenameItem
		ok4, // PreMoveItem
		ok6, // PostMoveItem
		ok4, // PreCopyItem
		ok6, // PostCopyItem
		syscall.NewCallback(sinkPreDeleteItem),
		syscall.NewCallback(sinkPostDeleteItem),
		ok3, // PreNewItem
		ok7, // PostNewItem
		ok2, // UpdateProgress
		ok0, // ResetTimer
		ok0, // PauseTimer
		ok0, // ResumeTimer
	}
}

func sinkQueryInterface(this, riid, out uintptr) uintptr {
	iid := (*com.GUID)(comPtr(riid))
	if *iid != com.IIDIUnknown && *iid != iidIFileOperationProgressSink {
		*(*uintptr)(comPtr(out)) = 0
		return eNoInterface
	}
	*(*uintptr)(comPtr(out)) = this
	sinkAddRef(this)
	return 0
}

func sinkAddRef(this uintptr) uintptr {
	s := sinkOf(this)
	if s == nil {
		return 1
	}
	sinksMu.Lock()
	s.refs++
	n := s.refs
	sinksMu.Unlock()
	return uintptr(n)
}

func sinkRelease(this uintptr) uintptr {
	s := sinkOf(this)
	if s == nil {
		return 0
	}
	sinksMu.Lock()
	s.refs--
	n := s.refs
	sinksMu.Unlock()
	return uintptr(n)
}

// copyEngineUserCancelled (COPYENGINE_E_USER_CANCELLED) from a Pre* method
// ends the whole operation, as if the user had cancelled it.
const copyEngineUserCancelled = 0x80270000

// tsfDeleteRecycleIfPossible (TSF_DELETE_RECYCLE_IF_POSSIBLE) is set for an
// item that goes to the recycle bin. Without it the shell deletes the item
// permanently, in some places (WSL) without the warning asked for
// (FOF_WANTNUKEWARNING).
const tsfDeleteRecycleIfPossible = 0x80

// sinkPreDeleteItem: (flags, psiItem). It stops the operation once the
// context is cancelled, and before an item is deleted permanently; without
// its sink nobody could tell, so it stops then too. So it does before an item
// that is not where it should be (exactDelete).
func sinkPreDeleteItem(this, flags, item uintptr) uintptr {
	s := sinkOf(this)
	if s == nil {
		return copyEngineUserCancelled
	}
	if s.ctx != nil && s.ctx.Err() != nil {
		return copyEngineUserCancelled
	}
	if flags&tsfDeleteRecycleIfPossible == 0 {
		s.noBin = true
		return copyEngineUserCancelled
	}
	if s.exact != nil && !s.exact.before(pathOf(item)) {
		return copyEngineUserCancelled
	}
	return 0
}

// sinkPostDeleteItem: (flags, psiItem, hrDelete, psiNewlyCreated).
func sinkPostDeleteItem(this, _, item, hr, created uintptr) uintptr {
	s := sinkOf(this)
	if s == nil {
		return 0
	}
	if s.exact != nil && !s.exact.after(pathOf(item), pathOf(created), int32(hr) >= 0) {
		return 0
	}
	if int32(hr) < 0 {
		if uint32(hr) != copyEngineUserCancelled && s.failed == 0 {
			s.failed = hr
			if item != 0 {
				s.failedPath = itemPath(comPtr(item))
			}
		}
		return 0
	}
	if s.done == nil || item == 0 {
		return 0
	}
	orig := itemPath(comPtr(item))
	if orig == "" {
		return 0
	}
	bin := ""
	if created != 0 {
		bin = itemPath(comPtr(created))
	}
	s.done(orig, bin)
	return 0
}

// comPtr turns a pointer COM passed to a callback back into one; the memory
// belongs to COM, not to Go.
func comPtr(u uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&u)) }

// pathOf is itemPath for an item passed to a callback; "" for none.
func pathOf(item uintptr) string {
	if item == 0 {
		return ""
	}
	return itemPath(comPtr(item))
}

// itemPath is the file system path of a shell item; "" if it has none.
func itemPath(item unsafe.Pointer) string {
	var name *uint16
	// IShellItem: 5 GetDisplayName.
	if com.Call(item, 5, sigdnFileSysPath, uintptr(unsafe.Pointer(&name))) != 0 || name == nil {
		return ""
	}
	defer com.Free(unsafe.Pointer(name))
	return windows.UTF16PtrToString(name)
}

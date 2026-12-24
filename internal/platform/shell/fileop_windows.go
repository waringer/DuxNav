//go:build windows

package shell

import (
	"context"
	"errors"
	"os"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/platform/com"
	"github.com/waringer/DuxNav/internal/platform/winpath"
)

var (
	procSHCreateItemFromParsingName = shell32.NewProc("SHCreateItemFromParsingName")

	clsidFileOperation = com.GUID{Data1: 0x3ad05575, Data2: 0x8857, Data3: 0x4850, Data4: [8]byte{0x92, 0x77, 0x11, 0xb8, 0x5b, 0xdb, 0x8e, 0x09}}
	iidIFileOperation  = com.GUID{Data1: 0x947aab5f, Data2: 0x0a5c, Data3: 0x4c13, Data4: [8]byte{0xb4, 0xd6, 0x4b, 0xf7, 0x83, 0x6f, 0xc9, 0xf8}}
	iidIShellItem      = com.GUID{Data1: 0x43826d1e, Data2: 0xe718, Data3: 0x42ee, Data4: [8]byte{0xbc, 0x55, 0xa1, 0xe2, 0x61, 0xc3, 0x7b, 0xfe}}
)

// IFileOperation flags.
const (
	fofSilent           = 0x4
	fofNoConfirmation   = 0x10
	fofAllowUndo        = 0x40
	fofNoErrorUI        = 0x400
	fofWantNukeWarning  = 0x4000
	fofxRecycleOnDelete = 0x00080000
)

// ErrAborted is returned when the user cancelled a shell file operation
// (for example the question whether to delete a file permanently that does
// not fit into the recycle bin).
var ErrAborted = errors.New("cancelled")

// ErrNoBin is returned by Recycle when a path cannot go to the recycle bin:
// its place has none (WSL, network shares), say. The path and those after
// it are left alone.
var ErrNoBin = errors.New("cannot go to the recycle bin")

// Recycle moves paths into the recycle bin. It blocks until done. Nothing is
// deleted permanently unasked: Recycle stops with ErrNoBin before a path the
// shell would not recycle, and if the shell itself finds out only later, it
// asks (owned by owner); answering no leaves the path (ErrAborted).
//
// done (may be nil) is called for each of paths once it is gone, with the
// path it got in the recycle bin; bin is "" if it was deleted permanently.
// It runs on the worker thread, never after Recycle returned.
//
// Once ctx is cancelled, no further path is touched and Recycle returns
// ctx.Err() when the shell has stopped, or after a while if it does not: the
// path the shell is busy with then may still go later. There is no time
// limit without a cancel: a call that ended for one could run twice.
func (l *Lane) Recycle(ctx context.Context, paths []string, owner uintptr, done func(orig, bin string)) error {
	return l.recycle(ctx, done, func(ctx context.Context, done func(orig, bin string)) error {
		return recycle(ctx, paths, indexPaths(paths), owner, nil, done)
	})
}

// RecycleExact is Recycle for the elevated helper: paths are where the entries
// really lie. The shell only knows paths, so the folder of each entry is
// checked and held right before its turn; if a link leads elsewhere by now,
// the entry is left alone (platform.ErrNotThere). If another entry went to the
// recycle bin all the same, the error is platform.ErrOtherEntry. Either ends
// the call.
func (l *Lane) RecycleExact(ctx context.Context, paths []string, owner uintptr, done func(orig, bin string)) error {
	return l.recycle(ctx, done, func(ctx context.Context, done func(orig, bin string)) error {
		index := indexPaths(paths)
		x := &exactDelete{paths: index}
		defer x.release()
		return recycle(ctx, paths, index, owner, x, done)
	})
}

// recyclePatience is how long a cancelled Recycle waits for the shell.
var recyclePatience = patience{answer: 2 * time.Second, giveUp: 2 * time.Second}

// recycle runs f, which gets a done that does nothing once recycle returned.
func (l *Lane) recycle(ctx context.Context, done func(orig, bin string), f func(context.Context, func(orig, bin string)) error) error {
	var mu sync.Mutex
	over := false
	defer func() {
		mu.Lock()
		over = true
		mu.Unlock()
	}()
	ch := make(chan error, 1)
	if err := l.run(ctx, recyclePatience, func(ctx context.Context, _ func()) {
		ch <- f(ctx, func(orig, bin string) {
			mu.Lock()
			defer mu.Unlock()
			if !over && done != nil {
				done(orig, bin)
			}
		})
	}); err != nil {
		return err
	}
	return <-ch
}

// recycle is Recycle on the worker thread; index is that of paths.
func recycle(ctx context.Context, paths []string, index pathIndex, owner uintptr, exact *exactDelete, done func(orig, bin string)) (err error) {
	if err := ctx.Err(); err != nil {
		return err // cancelled while waiting for the worker
	}
	defer func() {
		if err != nil && ctx.Err() != nil {
			err = ctx.Err()
		}
	}()
	op, err := com.CreateInstance(&clsidFileOperation, &iidIFileOperation)
	if err != nil {
		return err
	}
	defer com.Release(op)
	// IFileOperation: 3 Advise, 4 Unadvise, 5 SetOperationFlags,
	// 9 SetOwnerWindow, 18 DeleteItem, 21 PerformOperations,
	// 22 GetAnyOperationsAborted.
	flags := uintptr(fofAllowUndo | fofxRecycleOnDelete | fofNoConfirmation | fofSilent | fofNoErrorUI | fofWantNukeWarning)
	if err := com.Check("SetOperationFlags", com.Call(op, 5, flags)); err != nil {
		return err
	}
	if owner != 0 {
		com.Call(op, 9, owner)
	}
	// The sink reports the given paths (not what the shell reports inside
	// them) and stops the operation once ctx is cancelled.
	sink := newDeleteSink(ctx, func(orig, bin string) {
		if done == nil {
			return
		}
		if p, ok := index.find(orig); ok {
			done(p, bin)
		}
	})
	sink.exact = exact
	defer sink.close()
	var cookie uint32
	if err := com.Check("Advise", com.Call(op, 3, sink.ptr(), uintptr(unsafe.Pointer(&cookie)))); err != nil {
		return err
	}
	defer com.Call(op, 4, uintptr(cookie))
	for _, p := range paths {
		item, err := shellItem(p)
		if err != nil {
			return err
		}
		hr := com.Call(op, 18, uintptr(item), 0)
		com.Release(item)
		if err := com.Check("DeleteItem("+p+")", hr); err != nil {
			return err
		}
	}
	err = com.Check("PerformOperations", com.Call(op, 21))
	if exact != nil && exact.err != nil {
		return exact.err
	}
	if sink.noBin {
		return ErrNoBin
	}
	if err != nil {
		var ce *com.Error
		if errors.As(err, &ce) && uint32(ce.HR) == copyEngineUserCancelled {
			return ErrAborted
		}
		return err
	}
	if sink.failed != 0 {
		// An item failed (access denied, say); the shell calls that an
		// abort too, but the user declined nothing.
		dlog.Errorf("recycle: %s: HRESULT 0x%08x", sink.failedPath, uint32(sink.failed))
		return itemError(sink.failedPath, sink.failed)
	}
	var aborted int32
	com.Call(op, 22, uintptr(unsafe.Pointer(&aborted)))
	if aborted != 0 {
		return ErrAborted
	}
	return nil
}

// Errors of the copy engine about a missing right (sherrors.h).
const (
	copyEngineAccessDeniedSrc  = 0x80270021
	copyEngineAccessDeniedDest = 0x80270022
)

// itemError turns the HRESULT of a failed item into an error that tells
// missing rights (fs.ErrPermission) and missing files apart.
func itemError(path string, hr uintptr) error {
	var err error = &com.Error{Op: "recycle", HR: hr}
	switch h := uint32(hr); {
	case h == copyEngineAccessDeniedSrc, h == copyEngineAccessDeniedDest:
		err = syscall.ERROR_ACCESS_DENIED
	case h&0xFFFF0000 == 0x80070000: // FACILITY_WIN32
		err = syscall.Errno(h & 0xFFFF)
	}
	if path == "" {
		return err
	}
	return &os.PathError{Op: "recycle", Path: path, Err: err}
}

// shellItem returns the shell item of path. A path the shell would take for
// another entry is refused (winpath.ErrInexact).
func shellItem(path string) (unsafe.Pointer, error) {
	name, err := winpath.ShellUTF16("recycle", path)
	if err != nil {
		return nil, err
	}
	var item unsafe.Pointer
	hr, _, _ := procSHCreateItemFromParsingName.Call(uintptr(unsafe.Pointer(name)), 0,
		uintptr(unsafe.Pointer(&iidIShellItem)), uintptr(unsafe.Pointer(&item)))
	if err := com.Check("SHCreateItemFromParsingName("+path+")", hr); err != nil {
		return nil, err
	}
	return item, nil
}

package local

import (
	"context"
	"os"
	"runtime"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/winpath"
	"github.com/waringer/DuxNav/internal/vfs"
)

// OpenWatch is Watch in two steps: it opens dir at once, on the thread of
// the caller and so with the rights that has (platform.WithBackup; fsnotify
// opens it on a thread of its own). run then reports the changes like Watch,
// with whatever rights, until ctx ends; it must be called once and closes
// dir. check is that of ListChecked.
func (FS) OpenWatch(dir string, check func(real string) error) (run func(ctx context.Context, out func(vfs.Changes)) error, err error) {
	name, err := winpath.UTF16(dir)
	if err != nil {
		return nil, &os.PathError{Op: "watch", Path: dir, Err: err}
	}
	h, err := windows.CreateFile(name, windows.FILE_LIST_DIRECTORY,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OVERLAPPED, 0)
	if err != nil {
		return nil, &os.PathError{Op: "watch", Path: dir, Err: err}
	}
	real, err := platform.HandlePath(h)
	if err != nil {
		err = &os.PathError{Op: "watch", Path: dir, Err: err}
	} else {
		err = check(real)
	}
	if err != nil {
		windows.CloseHandle(h)
		return nil, err
	}
	size := watchBuffer
	if platform.IsNetworkPath(dir) {
		size = netWatchBuffer
	}
	return func(ctx context.Context, out func(vfs.Changes)) error {
		defer windows.CloseHandle(h)
		return watchHandle(ctx, h, dir, size, out)
	}, nil
}

// notifyMask is what fsnotify asks for too.
const notifyMask = windows.FILE_NOTIFY_CHANGE_FILE_NAME | windows.FILE_NOTIFY_CHANGE_DIR_NAME | windows.FILE_NOTIFY_CHANGE_LAST_WRITE

// watchHandle reports the changes in the folder dir, open as h, until ctx
// ends or reading them fails (dir was deleted). No read is pending when it
// returns.
func watchHandle(ctx context.Context, h windows.Handle, dir string, size int, out func(vfs.Changes)) error {
	// A read ends with the thread that started it.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	event, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return os.NewSyscallError("CreateEvent", err)
	}
	defer windows.CloseHandle(event)
	stop, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return os.NewSyscallError("CreateEvent", err)
	}
	defer windows.CloseHandle(stop)
	set := make(chan struct{})
	unhook := context.AfterFunc(ctx, func() {
		windows.SetEvent(stop)
		close(set)
	})
	defer func() {
		if !unhook() {
			<-set // it still uses stop
		}
	}()

	// Windows writes into both while a read is pending.
	var pin runtime.Pinner
	defer pin.Unpin()
	buf, ov := make([]uint32, size/4), &windows.Overlapped{HEvent: event}
	pin.Pin(&buf[0])
	pin.Pin(ov)
	read := func() error {
		return windows.ReadDirectoryChanges(h, (*byte)(unsafe.Pointer(&buf[0])), uint32(len(buf)*4), false, notifyMask, nil, ov, 0)
	}
	err = read()
	if err == windows.ERROR_INVALID_PARAMETER && size > netWatchBuffer {
		// An unknown network file system, see Watch.
		buf = buf[:netWatchBuffer/4]
		err = read()
	}
	if err != nil {
		return os.NewSyscallError("ReadDirectoryChanges", err)
	}
	if hook := WatchActive; hook != nil {
		hook(dir, true)
		defer hook(dir, false)
	}

	var (
		changes changeSet
		due     time.Time // when to report changes, zero: there are none
	)
	for {
		wait := uint32(windows.INFINITE)
		if !due.IsZero() {
			left := time.Until(due)
			if left <= 0 {
				due = time.Time{}
				out(changes.take())
				continue
			}
			wait = uint32(left/time.Millisecond) + 1
		}
		got, err := windows.WaitForMultipleObjects([]windows.Handle{stop, event}, false, wait)
		var n uint32
		switch {
		case err != nil || got == windows.WAIT_OBJECT_0:
			windows.CancelIoEx(h, ov)
			windows.GetOverlappedResult(h, ov, &n, true) // buf is free after it
			if ctx.Err() != nil {
				return nil
			}
			return os.NewSyscallError("WaitForMultipleObjects", err)
		case got == uint32(windows.WAIT_TIMEOUT):
			continue
		}
		err = windows.GetOverlappedResult(h, ov, &n, false)
		switch {
		case err == windows.ERROR_NOTIFY_ENUM_DIR, err == nil && n == 0:
			changes.overflow = true
		case err != nil:
			return os.NewSyscallError("ReadDirectoryChanges", err)
		default:
			changes.addAll(unsafe.Slice((*byte)(unsafe.Pointer(&buf[0])), n))
		}
		if due.IsZero() {
			due = time.Now().Add(WatchDebounce)
		}
		if err := read(); err != nil {
			return os.NewSyscallError("ReadDirectoryChanges", err)
		}
	}
}

// addAll adds the names of the FILE_NOTIFY_INFORMATION records in b.
func (s *changeSet) addAll(b []byte) {
	const head = unsafe.Offsetof(windows.FileNotifyInformation{}.FileName)
	for {
		if uintptr(len(b)) < head {
			s.overflow = true // not what Windows documents: read all
			return
		}
		r := (*windows.FileNotifyInformation)(unsafe.Pointer(&b[0]))
		if uintptr(len(b)) < head+uintptr(r.FileNameLength) {
			s.overflow = true
			return
		}
		s.add(windows.UTF16ToString(unsafe.Slice(&r.FileName, r.FileNameLength/2)))
		if r.NextEntryOffset == 0 {
			return
		}
		b = b[min(int(r.NextEntryOffset), len(b)):]
	}
}

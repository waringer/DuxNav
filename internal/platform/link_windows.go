//go:build windows

package platform

import (
	"context"
	"runtime"
	"runtime/debug"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform/com"
	"github.com/waringer/DuxNav/internal/platform/winpath"
)

var (
	clsidShellLink    = com.GUID{Data1: 0x00021401, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidIShellLinkW    = com.GUID{Data1: 0x000214F9, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidIPersistStream = com.GUID{Data1: 0x00000109, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	// IShellLinkDataList
	iidShellLinkDataList = com.GUID{Data1: 0x45E2B4AE, Data2: 0xB1C3, Data3: 0x11D0, Data4: [8]byte{0xB9, 0x2F, 0x00, 0xA0, 0xC9, 0x03, 0x12, 0xE1}}
)

// sldfRunAsUser is SLDF_RUNAS_USER: "Run as administrator" is set.
const sldfRunAsUser = 0x2000

// LinkTarget returns the file system path a shortcut (.lnk) points to, or
// "" if it points to a shell object without a path. The link is not
// resolved (no search for moved targets), so it does not show any UI.
func LinkTarget(lnk string) (string, error) {
	l, err := ReadLink(lnk)
	return l.Target, err
}

// ReadLink reads the shortcut lnk like LinkTarget: Target and Dir with
// %VAR% expanded, Args as written in the shortcut.
func ReadLink(lnk string) (Link, error) {
	name, err := winpath.ShellUTF16("read link", lnk)
	if err != nil {
		return Link{}, err
	}
	return readLink(func(sl unsafe.Pointer) error {
		pf := com.QueryInterface(sl, &com.IIDIPersistFile)
		if pf == nil {
			return &com.Error{Op: "IPersistFile", HR: 0x80004002}
		}
		defer com.Release(pf)
		// IPersistFile::Load(pszFileName, dwMode = STGM_READ)
		return com.Check("IPersistFile.Load", com.Call(pf, 5, uintptr(unsafe.Pointer(name)), 0))
	})
}

// ReadLinkData is ReadLink for the contents of a shortcut.
func ReadLinkData(data []byte) (Link, error) {
	if len(data) == 0 {
		return Link{}, i18n.Errorf("the shortcut is empty")
	}
	return readLink(func(sl unsafe.Pointer) error {
		ps := com.QueryInterface(sl, &iidIPersistStream)
		if ps == nil {
			return &com.Error{Op: "IPersistStream", HR: 0x80004002}
		}
		defer com.Release(ps)
		stream, err := com.MemStream(data)
		if err != nil {
			return err
		}
		defer com.Release(stream)
		// IPersistStream::Load(pStm)
		return com.Check("IPersistStream.Load", com.Call(ps, 5, uintptr(stream)))
	})
}

// readLink reads the shortcut that load loads into the IShellLinkW sl.
func readLink(load func(sl unsafe.Pointer) error) (Link, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	done, err := com.InitSTA()
	if err != nil {
		return Link{}, err
	}
	defer done()

	sl, err := com.CreateInstance(&clsidShellLink, &iidIShellLinkW)
	if err != nil {
		return Link{}, err
	}
	defer com.Release(sl)
	if err := load(sl); err != nil {
		return Link{}, err
	}
	buf := make([]uint16, 32768)
	get := func(op string, i int, more ...uintptr) (string, error) {
		clear(buf)
		args := append([]uintptr{uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf))}, more...)
		if err := com.Check(op, com.Call(sl, i, args...)); err != nil {
			return "", err
		}
		return syscall.UTF16ToString(buf), nil
	}
	var l Link
	// IShellLinkW::GetPath(pszFile, cch, pfd, fFlags = SLGP_RAWPATH)
	const slgpRawPath = 0x4
	if l.Target, err = get("IShellLink.GetPath", 3, 0, slgpRawPath); err != nil {
		return Link{}, err
	}
	l.Target = expandEnv(l.Target)
	// IShellLinkW::GetWorkingDirectory(pszDir, cch)
	if l.Dir, err = get("IShellLink.GetWorkingDirectory", 8); err != nil {
		return Link{}, err
	}
	l.Dir = expandEnv(l.Dir)
	// IShellLinkW::GetArguments(pszArgs, cch)
	if l.Args, err = get("IShellLink.GetArguments", 10); err != nil {
		return Link{}, err
	}
	if dl := com.QueryInterface(sl, &iidShellLinkDataList); dl != nil {
		defer com.Release(dl)
		var flags uint32
		// IShellLinkDataList::GetFlags(pdwFlags)
		if com.Check("IShellLinkDataList.GetFlags", com.Call(dl, 6, uintptr(unsafe.Pointer(&flags)))) == nil {
			l.Admin = flags&sldfRunAsUser != 0
		}
	}
	return l, nil
}

// expandEnv expands %VAR% references (raw paths may contain them).
func expandEnv(s string) string {
	if s == "" {
		return s
	}
	src, _ := syscall.UTF16PtrFromString(s)
	n, _ := windows.ExpandEnvironmentStrings(src, nil, 0)
	if n == 0 {
		return s
	}
	buf := make([]uint16, n)
	if _, err := windows.ExpandEnvironmentStrings(src, &buf[0], n); err != nil {
		return s
	}
	return syscall.UTF16ToString(buf)
}

// linkGiveUp is how long CreateLink and LinkData wait for Windows after their
// context ended.
const linkGiveUp = 2 * time.Second

// writeLink is saveLink, linkBytes is encodeLink; tests replace them.
var (
	writeLink = saveLink
	linkBytes = encodeLink
)

// CreateLink writes the shortcut lnk pointing to target. Windows may hang in
// it (a shell extension, a drive that does not answer): some time after ctx
// ended it returns all the same. The shortcut then only still appears if
// Windows was already writing it.
func CreateLink(ctx context.Context, lnk, target string) error {
	write := writeLink
	_, err := patientLink(ctx, lnk, func() ([]byte, error) { return nil, write(ctx, lnk, target) })
	return err
}

// LinkData returns the contents of the shortcut lnk pointing to target without
// writing it. It returns like CreateLink if Windows hangs.
func LinkData(ctx context.Context, lnk, target string) ([]byte, error) {
	encode := linkBytes
	return patientLink(ctx, lnk, func() ([]byte, error) { return encode(ctx, lnk, target) })
}

// patientLink runs f for the shortcut lnk and leaves it behind if it still
// hangs some time after ctx ended.
func patientLink(ctx context.Context, lnk string, f func() ([]byte, error)) ([]byte, error) {
	type result struct {
		data []byte
		err  error
	}
	res := make(chan result, 1)
	go func() {
		var r result
		defer func() {
			if p := recover(); p != nil {
				dlog.Errorf("create link %s: panic: %v\n%s", lnk, p, debug.Stack())
				r = result{err: i18n.Errorf("internal error: %v", p)}
			}
			res <- r
		}()
		r.data, r.err = f()
	}()
	select {
	case r := <-res:
		return r.data, r.err
	case <-ctx.Done():
	}
	select {
	case r := <-res:
		return r.data, r.err
	case <-time.After(linkGiveUp):
		return nil, ctx.Err()
	}
}

// saveLink writes the shortcut lnk pointing to target, unless ctx ended
// before.
func saveLink(ctx context.Context, lnk, target string) error {
	return newLink(lnk, target, func(sl unsafe.Pointer, name *uint16) error {
		pf := com.QueryInterface(sl, &com.IIDIPersistFile)
		if pf == nil {
			return &com.Error{Op: "IPersistFile", HR: 0x80004002}
		}
		defer com.Release(pf)
		if err := ctx.Err(); err != nil {
			return err // given up: lnk may be another file's name meanwhile
		}
		// IPersistFile::Save(pszFileName, fRemember)
		return com.Check("IPersistFile.Save", com.Call(pf, 6, uintptr(unsafe.Pointer(name)), 1))
	})
}

// encodeLink returns what saveLink writes.
func encodeLink(ctx context.Context, lnk, target string) (data []byte, err error) {
	err = newLink(lnk, target, func(sl unsafe.Pointer, name *uint16) error {
		// IPersistFile::Save adds the relative path by itself.
		// IShellLinkW::SetRelativePath(pszPathRel, dwReserved)
		if err := com.Check("IShellLink.SetRelativePath", com.Call(sl, 18, uintptr(unsafe.Pointer(name)), 0)); err != nil {
			return err
		}
		ps := com.QueryInterface(sl, &iidIPersistStream)
		if ps == nil {
			return &com.Error{Op: "IPersistStream", HR: 0x80004002}
		}
		defer com.Release(ps)
		stream, err := com.MemStream(nil)
		if err != nil {
			return err
		}
		defer com.Release(stream)
		if err := ctx.Err(); err != nil {
			return err
		}
		// IPersistStream::Save(pStm, fClearDirty)
		if err := com.Check("IPersistStream.Save", com.Call(ps, 6, uintptr(stream), 1)); err != nil {
			return err
		}
		data, err = com.StreamData(stream)
		return err
	})
	return data, err
}

// newLink calls f with a new IShellLinkW to target and the name lnk. The shell
// would take either for another entry if it is inexact.
func newLink(lnk, target string, f func(sl unsafe.Pointer, name *uint16) error) error {
	name, err := winpath.ShellUTF16("link", lnk)
	if err != nil {
		return err
	}
	t, err := winpath.ShellUTF16("link", target)
	if err != nil {
		return err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	done, err := com.InitSTA()
	if err != nil {
		return err
	}
	defer done()

	sl, err := com.CreateInstance(&clsidShellLink, &iidIShellLinkW)
	if err != nil {
		return err
	}
	defer com.Release(sl)

	// IShellLinkW::SetPath
	if err := com.Check("IShellLink.SetPath", com.Call(sl, 20, uintptr(unsafe.Pointer(t)))); err != nil {
		return err
	}
	return f(sl, name)
}

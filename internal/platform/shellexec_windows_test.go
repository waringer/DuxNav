package platform

import (
	"errors"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// shellCall is what a ShellExecuteEx got; key is the full name of its class
// key, "" without the mask for it.
type shellCall struct {
	verb, file, params, dir, key string
	mask                         uint32
	hwnd                         uintptr
	show                         int32
}

// holdShell keeps the shell from starting anything and returns the calls it
// would have got. They return fail or the handle proc.
func holdShell(t *testing.T, proc windows.Handle, fail error) *[]shellCall {
	t.Helper()
	var got []shellCall
	old := shellExecuteEx
	t.Cleanup(func() { shellExecuteEx = old })
	shellExecuteEx = func(i *shellExecuteInfo) error {
		c := shellCall{
			windows.UTF16PtrToString(i.verb), windows.UTF16PtrToString(i.file), windows.UTF16PtrToString(i.parameters),
			windows.UTF16PtrToString(i.directory), "", i.fMask, i.hwnd, i.show,
		}
		if i.file == nil {
			t.Error("no file at all: the shell would open the working folder")
		}
		if i.fMask&seeMaskClassKey == seeMaskClassKey {
			c.key = keyName(t, i.keyClass)
		} else if i.keyClass != 0 || i.fMask&seeMaskClassKey != 0 {
			t.Errorf("class key %#x with the mask %#x", i.keyClass, i.fMask)
		}
		got = append(got, c)
		if fail == nil {
			i.process = proc
		}
		return fail
	}
	return &got
}

// keyName is the name of the open registry key k in the kernel, which tells
// HKLM (\REGISTRY\MACHINE) from the merged HKCR.
func keyName(t *testing.T, k uintptr) string {
	t.Helper()
	var buf [512]uint16 // KEY_NAME_INFORMATION: a uint32 length, the name
	var n uint32
	const keyNameInformation = 3
	r, _, _ := windows.NewLazySystemDLL("ntdll.dll").NewProc("NtQueryKey").Call(k, keyNameInformation,
		uintptr(unsafe.Pointer(&buf[0])), unsafe.Sizeof(buf), uintptr(unsafe.Pointer(&n)))
	if r != 0 {
		t.Errorf("NtQueryKey: %#x", r)
		return ""
	}
	return windows.UTF16ToString(buf[2:])
}

// Programs and batch files start elevated by the file type of Windows, not by
// one of the user; everything else is up to the shell.
func TestAdminStartClass(t *testing.T) {
	got := holdShell(t, 0, nil)
	const machine = `\REGISTRY\MACHINE\SOFTWARE\Classes\`
	for _, c := range []struct {
		file  string
		admin bool
		key   string
	}{
		{`C:\a b\p.exe`, true, "exefile"},
		{`C:\a\P.EXE`, true, "exefile"},
		{`regedit.exe`, true, ""}, // the shell would not search for it
		{`\\srv\s\p.exe`, true, "exefile"},
		{`C:\a\x.bat`, true, "batfile"},
		{`C:\a\x.Cmd`, true, "cmdfile"},
		{`C:\a\p.exe`, false, ""},
		{`C:\a\x.bat`, false, ""},
		{`C:\a\x.cmd`, false, ""},
		{`C:\a\x.txt`, true, ""},
		{`C:\a\p.exe.txt`, true, ""},
		{`gone.lnk`, true, ""},
		{`notepad`, true, ""},
		{``, true, ""},
	} {
		want := shellCall{verb: "open", file: c.file, params: `-x "a b"`, dir: `C:\w`, mask: seeMaskNoAsync | seeMaskFlagNoUI, hwnd: 7, show: windows.SW_SHOWNORMAL}
		if c.admin {
			want.verb = "runas"
		}
		if c.key != "" {
			want.key = machine + c.key
			want.mask |= seeMaskClassKey
		}
		for name, start := range map[string]func() error{
			"Run":       func() error { return Run(c.file, []string{"-x", "a b"}, `C:\w`, c.admin, 7) },
			"RunParams": func() error { return RunParams(c.file, `-x "a b"`, `C:\w`, c.admin, 7) },
		} {
			*got = nil
			if err := start(); err != nil || len(*got) != 1 || (*got)[0] != want {
				t.Errorf("%s(%q, admin %v): %v\n got %+v\nwant %+v", name, c.file, c.admin, err, *got, want)
			}
		}
	}
}

// Without the file type of Windows nothing starts elevated, not even by the
// one of the user.
func TestAdminStartNoClass(t *testing.T) {
	got := holdShell(t, 0, nil)
	old := machineClasses
	t.Cleanup(func() { machineClasses = old })
	machineClasses = `SOFTWARE\Classes\DuxNav-none\`
	if err := RunParams(`C:\a\p.exe`, "", "", true, 0); !errors.Is(err, windows.ERROR_FILE_NOT_FOUND) || len(*got) != 0 {
		t.Errorf("elevated: %v, started %+v", err, *got)
	}
	if err := RunParams(`C:\a\p.exe`, "", "", false, 0); err != nil || len(*got) != 1 {
		t.Errorf("as the user: %v, started %+v", err, *got)
	}
}

// With a class key the shell does not find paths written like these.
func TestAdminStartCleanPath(t *testing.T) {
	got := holdShell(t, 0, nil)
	for _, file := range []string{`C:/a b/p.exe`, `C:\x\..\a b\p.exe`} {
		*got = nil
		if err := RunParams(file, "", "", true, 0); err != nil || len(*got) != 1 || (*got)[0].file != `C:\a b\p.exe` {
			t.Errorf("%s: %v, %+v", file, err, *got)
		}
	}
}

func TestShellExecuteResult(t *testing.T) {
	got := holdShell(t, 42, nil)
	h, err := ShellExecute(ShellStart{File: `C:\p.exe`, Admin: true, Show: windows.SW_HIDE, Process: true})
	if err != nil || h != 42 || len(*got) != 1 || (*got)[0].mask&seeMaskNoCloseProcess == 0 || (*got)[0].show != windows.SW_HIDE {
		t.Errorf("%v, %v, %+v", h, err, *got)
	}
	if _, err := ShellExecute(ShellStart{File: "a\x00b"}); err == nil || len(*got) != 1 {
		t.Errorf("a NUL in the name: %v, %+v", err, *got)
	}
	holdShell(t, 0, windows.ERROR_CANCELLED)
	if err := RunParams(`C:\p.exe`, "", "", true, 0); !errors.Is(err, ErrDeclined) {
		t.Errorf("declined: %v", err)
	}
	holdShell(t, 0, windows.ERROR_ACCESS_DENIED)
	if err := RunParams(`C:\p.exe`, "", "", true, 0); !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		t.Errorf("failed: %v", err)
	}
}

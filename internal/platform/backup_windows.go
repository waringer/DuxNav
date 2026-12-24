//go:build windows

package platform

import (
	"fmt"
	"log"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

// WithBackup runs f on this goroutine with the backup privilege: it reads
// folders whatever their rights say, if the account holds the privilege (an
// administrator, elevated); otherwise f runs with the rights as they are. The
// privilege is on only for the thread of f, not for goroutines f starts.
func WithBackup(f func()) { withPrivilege("SeBackupPrivilege", f) }

// WithSymlinks runs f like WithBackup, but with the privilege to create
// symbolic links.
func WithSymlinks(f func()) { withPrivilege("SeCreateSymbolicLinkPrivilege", f) }

func withPrivilege(name string, f func()) {
	impersonated(name, func() error {
		if err := impersonateWith(name); err != nil {
			log.Printf("%s: %v", name, err)
		}
		return nil
	}, f)
}

// WithoutAdmin runs f like WithBackup, but without the rights of an
// administrator: Windows takes links whose data f writes for those of any
// program (BlockForeignJunctions). The right to create symbolic links stays. If
// the rights cannot be dropped, f does not run.
func WithoutAdmin(f func()) error { return impersonated("without admin", impersonateUser, f) }

// impersonated runs f on this goroutine after begin gave the thread another
// token; an error of begin is returned without running f.
func impersonated(name string, begin func() error, f func()) error {
	runtime.LockOSThread()
	defer func() {
		if err := windows.RevertToSelf(); err != nil {
			// The thread stays locked and so ends with this goroutine: no other
			// one may get the privilege.
			log.Printf("%s: revert: %v", name, err)
			return
		}
		runtime.UnlockOSThread()
	}()
	if err := begin(); err != nil {
		return err
	}
	f()
	return nil
}

var procCreateRestrictedToken = windows.NewLazySystemDLL("advapi32.dll").NewProc("CreateRestrictedToken")

// impersonateUser gives the thread a copy of the token of the process that is
// no member of Administrators.
func impersonateUser() error {
	var self, primary, tok windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_DUPLICATE|windows.TOKEN_QUERY, &self); err != nil {
		return fmt.Errorf("process token: %w", err)
	}
	defer self.Close()
	admins, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if err != nil {
		return err
	}
	deny := windows.SIDAndAttributes{Sid: admins}
	// CreateRestrictedToken(token, flags, SIDs to disable, privileges to
	// delete, SIDs to restrict to, new token), the lists with their lengths
	if r, _, err := procCreateRestrictedToken.Call(uintptr(self), 0, 1, uintptr(unsafe.Pointer(&deny)), 0, 0, 0, 0, uintptr(unsafe.Pointer(&primary))); r == 0 {
		return fmt.Errorf("restrict the token: %w", err)
	}
	defer primary.Close()
	const access = windows.TOKEN_IMPERSONATE | windows.TOKEN_QUERY | windows.TOKEN_ADJUST_PRIVILEGES
	if err := windows.DuplicateTokenEx(primary, access, nil, windows.SecurityImpersonation, windows.TokenImpersonation, &tok); err != nil {
		return fmt.Errorf("duplicate the token: %w", err)
	}
	defer tok.Close()
	if err := switchOn(tok, "SeCreateSymbolicLinkPrivilege"); err != nil {
		return err
	}
	if err := windows.SetThreadToken(nil, tok); err != nil {
		return fmt.Errorf("impersonate: %w", err)
	}
	return nil
}

// impersonateWith gives the thread a copy of the token of the process with the
// privilege on.
func impersonateWith(privilege string) error {
	if err := windows.ImpersonateSelf(windows.SecurityImpersonation); err != nil {
		return fmt.Errorf("impersonate: %w", err)
	}
	var tok windows.Token
	if err := windows.OpenThreadToken(windows.CurrentThread(), windows.TOKEN_ADJUST_PRIVILEGES|windows.TOKEN_QUERY, true, &tok); err != nil {
		return fmt.Errorf("thread token: %w", err)
	}
	defer tok.Close()
	return switchOn(tok, privilege)
}

// switchOn switches the privilege on in tok.
func switchOn(tok windows.Token, privilege string) error {
	name, err := windows.UTF16PtrFromString(privilege)
	if err != nil {
		return err
	}
	p := windows.Tokenprivileges{PrivilegeCount: 1}
	p.Privileges[0].Attributes = windows.SE_PRIVILEGE_ENABLED
	if err := windows.LookupPrivilegeValue(nil, name, &p.Privileges[0].Luid); err != nil {
		return fmt.Errorf("look up: %w", err)
	}
	// Succeeds also if the account does not hold the privilege; then f gets
	// access denied like any other call.
	if err := windows.AdjustTokenPrivileges(tok, false, &p, 0, nil, nil); err != nil {
		return fmt.Errorf("switch on: %w", err)
	}
	return nil
}

package elevation

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/platform"
)

// TestHelperServer: the helper serves only a pipe of the same program; for
// any other it ends before it sends the token.
func TestHelperServer(t *testing.T) {
	b := captureLog(t)
	upper := &started{t: t, exe: strings.ToUpper(os.Args[0])}
	c, err := launchWith(context.Background(), upper.start("ok", false))
	if err != nil {
		t.Fatalf("same program, other case: %v", err)
	}
	c.Close()
	upper.waitExit(10 * time.Second)

	exe, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	other := &started{t: t, exe: filepath.Join(t.TempDir(), filepath.Base(os.Args[0]))}
	if err := os.WriteFile(other.exe, exe, 0o755); err != nil {
		t.Fatal(err)
	}
	c, err = launchWith(context.Background(), other.start("ok", false))
	if err == nil {
		c.Close()
		t.Error("the helper serves another program")
	} else {
		b.wait(t, "the helper ended with exit code 14")
	}
	other.waitExit(10 * time.Second)
}

// TestHelperAccount: over the real pipe the helper changes the rights of the
// account of the main process and of no other.
func TestHelperAccount(t *testing.T) {
	me, err := platform.CurrentUserSID()
	if err != nil {
		t.Fatal(err)
	}
	dir, err := platform.RealFolder(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	all := func() string {
		sd, err := windows.GetNamedSecurityInfo(dir.Path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
		if err != nil {
			t.Fatal(err)
		}
		return sd.String()
	}
	rewriteDACL(t, dir.Path) // or the undo adds the flag "auto-inherited" (AI)
	was := all()
	l := helperLease(t, "ok", dir.Path)
	for _, sid := range []string{"S-1-1-0", "WD", "S-1-5-32-546", ""} {
		if _, _, err := l.GrantRead(dir, sid); err == nil {
			t.Errorf("granted to %q", sid)
		}
	}
	if now := all(); now != was {
		t.Errorf("rights %s, want %s", now, was)
	}
	before, after, err := l.GrantRead(dir, me)
	if err != nil || before == after {
		t.Fatalf("GrantRead = %q, %q, %v", before, after, err)
	}
	if err := l.SetUserRights(dir, me, before); err != nil {
		t.Error(err)
	}
	if now := all(); now != was {
		t.Errorf("rights after the undo %s, want %s", now, was)
	}
}

// rewriteDACL writes the rights of path as they are, which leaves the flags
// that each change of rights leaves.
func rewriteDACL(t *testing.T, path string) {
	t.Helper()
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	acl, _, err := sd.DACL()
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.UNPROTECTED_DACL_SECURITY_INFORMATION, nil, nil, acl, nil); err != nil {
		t.Fatal(err)
	}
}

// TestPipeIdentity: the user owns the pipe, and its server can see who the
// client is but cannot act in its name.
func TestPipeIdentity(t *testing.T) {
	name := pipePrefix + randomHex()
	h, err := createPipe(name)
	if err != nil {
		t.Fatal(err)
	}
	server := os.NewFile(uintptr(h), name)
	defer server.Close()
	client, err := openPipe(name)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	me, err := platform.CurrentUserSID()
	if err != nil {
		t.Fatal(err)
	}
	if account, err := checkServer(windows.Handle(client.Fd())); account != me || err != nil {
		t.Errorf("checkServer = %q, %v, want %q", account, err, me)
	}
	if _, err := client.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	if _, err := server.Read(make([]byte, 1)); err != nil { // needed to impersonate
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	impersonate := windows.NewLazySystemDLL("advapi32.dll").NewProc("ImpersonateNamedPipeClient")
	if r, _, err := impersonate.Call(uintptr(h)); r == 0 {
		t.Fatal(err)
	}
	var tok windows.Token
	var level, n uint32
	err = windows.OpenThreadToken(windows.CurrentThread(), windows.TOKEN_QUERY, true, &tok)
	if err == nil {
		err = windows.GetTokenInformation(tok, windows.TokenImpersonationLevel, (*byte)(unsafe.Pointer(&level)), 4, &n)
		tok.Close()
	}
	f, openErr := os.Open(file)
	if rerr := windows.RevertToSelf(); rerr != nil {
		panic(rerr) // the thread is of no use any more
	}
	if err != nil || level != windows.SecurityIdentification {
		t.Errorf("level %d, %v, want %d", level, err, windows.SecurityIdentification)
	}
	if openErr == nil {
		f.Close()
		t.Error("the server opened a file in the name of the client")
	}
}

//go:build windows

package platform_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

func threadToken() (windows.Token, error) {
	var tok windows.Token
	err := windows.OpenThreadToken(windows.CurrentThread(), windows.TOKEN_QUERY, true, &tok)
	return tok, err
}

// TestWithoutAdmin: f runs with a token of its own that is no administrator;
// afterwards the thread has none any more, also after a panic.
func TestWithoutAdmin(t *testing.T) {
	admins, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if err != nil {
		t.Fatal(err)
	}
	ran := false
	if err := platform.WithoutAdmin(func() {
		ran = true
		tok, err := threadToken()
		if err != nil {
			t.Errorf("no token: %v", err)
			return
		}
		defer tok.Close()
		if is, err := tok.IsMember(admins); err != nil || is {
			t.Errorf("administrator: %v, %v", is, err)
		}
	}); err != nil || !ran {
		t.Fatalf("ran %v, %v", ran, err)
	}
	func() {
		defer func() { recover() }()
		platform.WithoutAdmin(func() { panic("x") })
	}()
	if tok, err := threadToken(); err != windows.ERROR_NO_TOKEN {
		tok.Close()
		t.Errorf("the thread kept its token: %v", err)
	}
}

const copiedDirEnv = "DUXNAV_TEST_COPIED_DIR"

// TestCopiedLinkChild is a process of TestCopiedLinksForeign: it says which
// links in the folder it follows with the protection.
func TestCopiedLinkChild(t *testing.T) {
	dir := os.Getenv(copiedDirEnv)
	if dir == "" {
		t.Skip("only as a process of TestCopiedLinksForeign")
	}
	if err := platform.BlockForeignJunctions(); err != nil {
		t.Skipf("unprotected: %v", err)
	}
	for _, n := range []string{"new-j", "copy-j", "copy-s"} {
		_, err := os.Stat(filepath.Join(dir, n, "v.txt"))
		t.Logf("%s: foreign %v, followed %v", n, platform.IsForeignJunction(err), err == nil)
	}
}

// TestCopiedLinksForeign: Windows does not trust links the helper copied, even
// if it runs elevated; it does trust those it was told to make. Only an
// elevated run shows the difference.
func TestCopiedLinksForeign(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	os.Mkdir(target, 0o755)
	os.WriteFile(filepath.Join(target, "v.txt"), nil, 0o644)
	in := func(n string) string { return filepath.Join(dir, n) }
	x := local.Exact{}
	if err := x.Junction(target, in("new-j")); err != nil {
		t.Fatal(err)
	}
	if err := x.CopyDirLink(in("new-j"), in("copy-j")); err != nil {
		t.Fatal(err)
	}
	want := []string{"copy-j: foreign true"}
	if err := x.Symlink(target, in("new-s"), true); err != nil {
		t.Logf("no symbolic links here: %v", err)
	} else if err := x.CopyDirLink(in("new-s"), in("copy-s")); err != nil {
		t.Error(err)
	} else {
		want = append(want, "copy-s: foreign true")
	}
	elevated := windows.GetCurrentProcessToken().IsElevated()
	t.Logf("elevated: %v", elevated)
	if elevated {
		want = append(want, "new-j: foreign false, followed true")
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestCopiedLinkChild$", "-test.v")
	cmd.Env = append(os.Environ(), copiedDirEnv+"="+dir)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if strings.Contains(string(out), "unprotected") {
		t.Skip("Windows does not know the protection here")
	}
	for _, w := range want {
		if !strings.Contains(string(out), w) {
			t.Errorf("want %q in\n%s", w, out)
		}
	}
}

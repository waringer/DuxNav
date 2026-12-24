package local

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/platform/winpath"
)

func setDACL(t *testing.T, path, sddl string) {
	t.Helper()
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		t.Fatal(err)
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		t.Fatal(err)
	}
	info := windows.SECURITY_INFORMATION(windows.DACL_SECURITY_INFORMATION)
	if strings.HasPrefix(sddl, "D:P") {
		info |= windows.PROTECTED_DACL_SECURITY_INFORMATION
	} else {
		info |= windows.UNPROTECTED_DACL_SECURITY_INFORMATION
	}
	if err := windows.SetNamedSecurityInfo(winpath.Long(path), windows.SE_FILE_OBJECT, info, nil, nil, dacl, nil); err != nil {
		t.Fatal(err)
	}
}

func daclOf(t *testing.T, path string) string {
	t.Helper()
	sd, err := windows.GetNamedSecurityInfo(winpath.Long(path), windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	return sd.String()
}

func me(t *testing.T) string {
	t.Helper()
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	return u.User.Sid.String()
}

// TestCreateWithACL: a file with rights of its own passes exactly these on,
// also after a copy into the new file; one with inherited rights creates
// nothing.
func TestCreateWithACL(t *testing.T) { bothFS(t, testCreateWithACL) }

func testCreateWithACL(t *testing.T, f fullFS) {
	root := t.TempDir()
	dir := filepath.Join(root, strings.Repeat("long", 40), strings.Repeat("path", 40))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	user := me(t)
	setDACL(t, dir, "D:P(A;OICI;FA;;;"+user+")(A;OICI;FR;;;SY)")
	src, model := filepath.Join(root, "src"), filepath.Join(dir, "model")
	os.WriteFile(src, []byte("new"), 0o644)
	os.WriteFile(model, []byte("old"), 0o644)
	tmp := filepath.Join(dir, "tmp")
	if made, err := f.CreateWithACL(tmp, model); made || err != nil {
		t.Fatalf("inherited rights: %v, %v", made, err)
	}
	if _, err := os.Stat(tmp); err == nil {
		t.Fatal("created for inherited rights")
	}
	if made, err := f.CreateWithACL(tmp, filepath.Join(dir, "missing")); made || err != nil {
		t.Fatalf("no model: %v, %v", made, err)
	}
	for _, sddl := range []string{
		"D:P(A;;FA;;;" + user + ")",             // protected
		"D:P(A;;FA;;;" + user + ")(D;;FW;;;BG)", // with a denial
		"D:(A;;FR;;;BU)",                        // one of its own besides the inherited ones
		"D:(D;;FX;;;BG)(A;;FR;;;BU)(A;;FR;;;LS)",
	} {
		setDACL(t, model, sddl)
		want := daclOf(t, model)
		made, err := f.CreateWithACL(tmp, model)
		if !made || err != nil {
			t.Fatalf("%s: %v, %v", sddl, made, err)
		}
		if got := daclOf(t, tmp); got != want {
			t.Errorf("created with %s, want %s", got, want)
		}
		if _, err := f.CreateWithACL(tmp, model); !errors.Is(err, fs.ErrExist) {
			t.Errorf("name taken: %v, want ErrExist", err)
		}
		if err := f.CopyFile(context.Background(), src, tmp, true, nil); err != nil {
			t.Fatal(err)
		}
		if err := f.RenameReplace(tmp, model); err != nil {
			t.Fatal(err)
		}
		if got := daclOf(t, model); got != want {
			t.Errorf("after replacing %s, want %s", got, want)
		}
		if b, _ := os.ReadFile(model); string(b) != "new" {
			t.Errorf("content %q", b)
		}
	}
}

// TestNoModel: a server that is away is an error, not a file without rights.
func TestNoModel(t *testing.T) {
	for err, want := range map[error]bool{
		windows.ERROR_FILE_NOT_FOUND: true, windows.ERROR_PATH_NOT_FOUND: true,
		windows.ERROR_BAD_NETPATH: false, windows.ERROR_BAD_NET_NAME: false, windows.ERROR_ACCESS_DENIED: false, nil: false,
	} {
		if got := noModel(err); got != want {
			t.Errorf("%v: %v", err, got)
		}
	}
}

// TestRenameReplaceKeepsReadOnly: a read-only file that cannot be replaced
// stays read-only.
func TestRenameReplaceKeepsReadOnly(t *testing.T) { bothFS(t, testRenameReplaceKeepsReadOnly) }

func testRenameReplaceKeepsReadOnly(t *testing.T, f fullFS) {
	dir := t.TempDir()
	to := filepath.Join(dir, "to")
	os.WriteFile(to, []byte("old"), 0o444)
	defer os.Chmod(to, 0o644)
	if err := f.RenameReplace(filepath.Join(dir, "missing"), to); err == nil {
		t.Fatal("replaced by a missing file")
	}
	if fi, err := os.Stat(to); err != nil || fi.Mode().Perm()&0o200 != 0 {
		t.Fatalf("mode %v, %v: no longer read-only", fi.Mode(), err)
	}
}

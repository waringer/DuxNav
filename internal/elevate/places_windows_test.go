package elevate

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// TestPlacesDenied: what lies in a folder that denies the user everything is
// found behind a junction too.
func TestPlacesDenied(t *testing.T) {
	me, err := platform.CurrentUserSID()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	secret, j := filepath.Join(dir, "secret"), filepath.Join(dir, "j")
	if err := os.Mkdir(secret, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := (local.FS{}).Junction(secret, j); err != nil {
		t.Fatal(err)
	}
	real, err := platform.FinalPath(secret)
	if err != nil {
		t.Fatal(err)
	}
	set := func(sddl string) {
		t.Helper()
		sd, err := windows.SecurityDescriptorFromString(sddl)
		if err != nil {
			t.Fatal(err)
		}
		acl, _, err := sd.DACL()
		if err != nil {
			t.Fatal(err)
		}
		if err := windows.SetNamedSecurityInfo(secret, windows.SE_FILE_OBJECT,
			windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, acl, nil); err != nil {
			t.Fatal(err)
		}
	}
	set("D:P(A;OICI;FA;;;SY)")
	defer set("D:P(A;OICI;FA;;;" + me + ")")
	if _, err := platform.FinalPath(j); err == nil {
		t.Log("this account may open it whatever its rights")
	}
	if got := Places([]string{filepath.Join(j, "f")})[0]; got != filepath.Join(real, "f") {
		t.Errorf("place %s, want below %s", got, real)
	}
}

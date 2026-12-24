//go:build windows

package platform

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// setDACL gives path the DACL of sddl.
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
	}
	if err := windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, info, nil, nil, dacl, nil); err != nil {
		t.Fatal(err)
	}
}

func daclOf(t *testing.T, path string) string {
	t.Helper()
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	return sd.String()
}

// TestInheritACL: a file moved from a folder that grants Guests (BG) read
// into one that does not loses that right, keeps its own one (Users, BU)
// and takes the rights of its new folder; so does a file in a moved
// folder.
func TestInheritACL(t *testing.T) {
	t.Run("path", func(t *testing.T) { testInheritACL(t, InheritACL) })
	t.Run("exact", func(t *testing.T) { testInheritACL(t, InheritACLExact) })
}

func testInheritACL(t *testing.T, inherit func(string) error) {
	root := t.TempDir()
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	me := user.User.Sid.String()
	bin, dst := filepath.Join(root, "bin"), filepath.Join(root, "dst")
	for _, d := range []string{bin, dst} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	setDACL(t, bin, "D:P(A;OICI;FA;;;"+me+")(A;OICI;FR;;;BG)")
	setDACL(t, dst, "D:P(A;OICI;FA;;;"+me+")(A;OICI;FR;;;SY)")
	f := filepath.Join(bin, "f.txt")
	sub := filepath.Join(bin, "d")
	os.WriteFile(f, []byte("x"), 0o644)
	os.Mkdir(sub, 0o755)
	os.WriteFile(filepath.Join(sub, "g.txt"), []byte("x"), 0o644)
	setDACL(t, f, "D:(A;;FR;;;BU)") // its own right besides the inherited ones
	for _, p := range []string{f, sub} {
		if err := os.Rename(p, filepath.Join(dst, filepath.Base(p))); err != nil {
			t.Fatal(err)
		}
	}
	f, sub = filepath.Join(dst, "f.txt"), filepath.Join(dst, "d")
	g := filepath.Join(sub, "g.txt")
	if !strings.Contains(daclOf(t, f), ";BG)") {
		t.Fatalf("moved file without the rights of bin: %s", daclOf(t, f))
	}
	for _, p := range []string{f, sub} {
		if err := inherit(p); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []string{f, sub, g} {
		s := daclOf(t, p)
		if strings.Contains(s, ";BG)") || !strings.Contains(s, ";SY)") {
			t.Errorf("%s: %s, want the rights of dst, not of bin", filepath.Base(p), s)
		}
	}
	if s := daclOf(t, f); !strings.Contains(s, "(A;;FR;;;BU)") {
		t.Errorf("f.txt lost its own right: %s", s)
	}
	// A protected DACL stays as it is.
	p := filepath.Join(dst, "p.txt")
	os.WriteFile(p, []byte("x"), 0o644)
	setDACL(t, p, "D:P(A;;FA;;;"+me+")(A;;FR;;;BG)")
	before := daclOf(t, p)
	if err := inherit(p); err != nil {
		t.Fatal(err)
	}
	if after := daclOf(t, p); after != before {
		t.Errorf("protected DACL changed: %s, was %s", after, before)
	}
}

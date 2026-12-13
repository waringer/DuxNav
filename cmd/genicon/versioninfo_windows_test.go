package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/version"
)

// buildProbe builds a tiny program with the resource objects of tag and
// returns the path of its exe.
func buildProbe(t *testing.T, tag string) string {
	t.Helper()
	pngs, err := iconPNGs()
	if err != nil {
		t.Fatal(err)
	}
	sysos, err := buildSysos(pngs, tag)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	name := "duxnav_windows_" + runtime.GOARCH + ".syso"
	if sysos[name] == nil {
		t.Skipf("no resource object for %s", runtime.GOARCH)
	}
	files := map[string][]byte{
		"go.mod":  []byte("module probe\n\ngo 1.21\n"),
		"main.go": []byte("package main\n\nfunc main() {}\n"),
		name:      sysos[name],
	}
	for n, b := range files {
		if err := os.WriteFile(filepath.Join(dir, n), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	exe := filepath.Join(dir, "duxnav.exe")
	cmd := exec.CommandContext(ctx, "go", "build", "-o", exe, ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOPROXY=off", "GOWORK=off", "GOFLAGS=")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return exe
}

// fileVersion reads the version information of exe as Windows does for
// Explorer: the fixed part and the strings of the English table.
func fileVersion(t *testing.T, exe string, keys ...string) (windows.VS_FIXEDFILEINFO, map[string]string) {
	t.Helper()
	size, err := windows.GetFileVersionInfoSize(exe, nil)
	if err != nil {
		t.Fatalf("GetFileVersionInfoSize: %v", err)
	}
	buf := make([]byte, size)
	if err := windows.GetFileVersionInfo(exe, 0, size, unsafe.Pointer(&buf[0])); err != nil {
		t.Fatalf("GetFileVersionInfo: %v", err)
	}
	var p unsafe.Pointer
	var n uint32
	if err := windows.VerQueryValue(unsafe.Pointer(&buf[0]), `\`, unsafe.Pointer(&p), &n); err != nil {
		t.Fatalf("VerQueryValue fixed: %v", err)
	}
	fixed := *(*windows.VS_FIXEDFILEINFO)(p)
	strs := make(map[string]string)
	for _, k := range keys {
		if err := windows.VerQueryValue(unsafe.Pointer(&buf[0]), `\StringFileInfo\040904B0\`+k, unsafe.Pointer(&p), &n); err != nil {
			t.Errorf("VerQueryValue %s: %v", k, err)
			continue
		}
		strs[k] = windows.UTF16PtrToString((*uint16)(p))
	}
	return fixed, strs
}

// The version information of a release build reaches Explorer: Windows
// reads the numbers, the pre-release flag and the strings; the icon is
// still there.
func TestVersionInfoRelease(t *testing.T) {
	exe := buildProbe(t, "Alpha-2026-12-13.01")
	fixed, strs := fileVersion(t, exe, "FileDescription", "ProductName", "FileVersion", "ProductVersion", "LegalCopyright", "OriginalFilename", "CompanyName")
	if fixed.Signature != 0xFEEF04BD {
		t.Errorf("signature %#x", fixed.Signature)
	}
	if fixed.FileVersionMS != 2026<<16|12 || fixed.FileVersionLS != 13<<16|1 {
		t.Errorf("file version %#x %#x", fixed.FileVersionMS, fixed.FileVersionLS)
	}
	if fixed.ProductVersionMS != fixed.FileVersionMS || fixed.ProductVersionLS != fixed.FileVersionLS {
		t.Errorf("product version %#x %#x", fixed.ProductVersionMS, fixed.ProductVersionLS)
	}
	if fixed.FileFlags&0x2 == 0 {
		t.Errorf("flags %#x without VS_FF_PRERELEASE", fixed.FileFlags)
	}
	for k, want := range map[string]string{
		"FileDescription":  "DuxNav",
		"ProductName":      "DuxNav",
		"FileVersion":      "2026.12.13.1",
		"ProductVersion":   "Alpha-2026-12-13.01",
		"LegalCopyright":   version.Copyright,
		"OriginalFilename": "duxnav.exe",
		"CompanyName":      "Holger Wolff",
	} {
		if strs[k] != want {
			t.Errorf("%s = %q, want %q", k, strs[k], want)
		}
	}

	// The icon group Gio loads is still there.
	h, err := windows.LoadLibraryEx(exe, 0, windows.LOAD_LIBRARY_AS_DATAFILE)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.FreeLibrary(h)
	if _, err := windows.FindResource(h, windows.ResourceID(1), windows.ResourceID(rtGroupIcon)); err != nil {
		t.Errorf("icon group 1: %v", err)
	}
}

// A release (not a pre-release) has no pre-release flag; a build without
// a tag is dev, 0.0.0.0.
func TestVersionInfoKinds(t *testing.T) {
	fixed, _ := fileVersion(t, buildProbe(t, "Release-2027-01-02.03"))
	if fixed.FileFlags&0x2 != 0 || fixed.FileVersionMS != 2027<<16|1 || fixed.FileVersionLS != 2<<16|3 {
		t.Errorf("release: flags %#x, version %#x %#x", fixed.FileFlags, fixed.FileVersionMS, fixed.FileVersionLS)
	}
	fixed, strs := fileVersion(t, buildProbe(t, ""), "ProductVersion", "FileVersion")
	if fixed.FileVersionMS != 0 || fixed.FileVersionLS != 0 || strs["ProductVersion"] != devVersion || strs["FileVersion"] != "0.0.0.0" {
		t.Errorf("dev: version %#x %#x, strings %v", fixed.FileVersionMS, fixed.FileVersionLS, strs)
	}
}

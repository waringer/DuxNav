package local

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs"
)

// Everything that reads a folder works beyond 260 characters.
func TestLongPathRead(t *testing.T) {
	dir := filepath.Join(t.TempDir(), strings.Repeat("a", 120), strings.Repeat("b", 120))
	if err := os.MkdirAll(`\\?\`+dir, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "File.txt")
	if err := os.WriteFile(`\\?\`+file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if len(file) < 260 {
		t.Fatalf("path of %d characters", len(file))
	}
	var f FS
	if es, _, err := collect(t, f, dir); err != nil || len(es) != 1 || es[0].Name != "File.txt" {
		t.Errorf("List: %+v, %v", es, err)
	}
	if p, err := platform.FinalPath(file); err != nil || !strings.EqualFold(p, file) {
		t.Errorf("FinalPath: %q, %v", p, err)
	}
	if n, err := platform.LinkCount(file); err != nil || n != 1 {
		t.Errorf("LinkCount: %d, %v", n, err)
	}
	if err := f.HardLink(file, filepath.Join(dir, "other")); err != nil {
		t.Fatal(err)
	}
	if ns, err := platform.HardLinkNames(file, 10); err != nil || len(ns) != 1 || filepath.Base(ns[0]) != "other" {
		t.Errorf("HardLinkNames: %q, %v", ns, err)
	}
	if p := platform.RealCase(filepath.Join(dir, "FILE.TXT")); filepath.Base(p) != "File.txt" {
		t.Errorf("RealCase: %q", p)
	}
	if _, total, err := platform.DiskFree(dir); err != nil || total == 0 {
		t.Errorf("DiskFree: %d, %v", total, err)
	}
	short, err1 := platform.VolumeOf(filepath.VolumeName(dir) + `\`)
	if v, err := platform.VolumeOf(file); err != nil || err1 != nil || v != short {
		t.Errorf("VolumeOf: %+v, %v; want %+v, %v", v, err, short, err1)
	}
	if err := platform.InheritACL(file); err != nil {
		t.Errorf("InheritACL: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	got := make(chan vfs.Changes, 16)
	done := make(chan error, 1)
	go func() { done <- f.Watch(ctx, dir, func(c vfs.Changes) { got <- c }) }()
	time.Sleep(200 * time.Millisecond) // let the watch start
	if err := f.Create(filepath.Join(dir, "new"), nil); err != nil {
		t.Fatal(err)
	}
	select {
	case c := <-got:
		if len(c.Names) != 1 || c.Names[0] != "new" {
			t.Errorf("changes %+v", c)
		}
	case err := <-done:
		t.Errorf("Watch: %v", err)
	case <-time.After(5 * time.Second):
		t.Error("no change reported")
	}
}

// NUL.txt in a folder is a file like any other, not the device.
func TestDeviceNameRead(t *testing.T) {
	dir := t.TempDir()
	t.Cleanup(func() { os.RemoveAll(`\\?\` + dir) })
	if err := os.WriteFile(`\\?\`+dir+`\nul`, []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}
	if e, err := (FS{}).Stat(dir, "nul"); err != nil || e.Size != 3 {
		t.Errorf("Stat: %+v, %v", e, err)
	}
}

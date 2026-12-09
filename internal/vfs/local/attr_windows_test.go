//go:build windows

package local

import (
	"context"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/vfs"
)

// fakeInfo is a directory entry with the given attributes and mode.
type fakeInfo struct {
	name  string
	mode  fs.FileMode
	attrs uint32
}

func (f fakeInfo) Name() string       { return f.name }
func (f fakeInfo) Size() int64        { return 0 }
func (f fakeInfo) Mode() fs.FileMode  { return f.mode }
func (f fakeInfo) ModTime() time.Time { return time.Time{} }
func (f fakeInfo) IsDir() bool        { return f.mode.IsDir() }
func (f fakeInfo) Sys() any           { return &syscall.Win32FileAttributeData{FileAttributes: f.attrs} }

// Only junctions, mount points and symbolic links are links; other
// reparse points (cloud placeholders and the like) are not.
func TestReparsePointLinks(t *testing.T) {
	const rp, dir = syscall.FILE_ATTRIBUTE_REPARSE_POINT, syscall.FILE_ATTRIBUTE_DIRECTORY
	for _, c := range []struct {
		name string
		info fakeInfo
		link bool
	}{
		{"junction", fakeInfo{"j", 0, rp | dir}, true},
		{"folder symlink", fakeInfo{"s", fs.ModeSymlink, rp | dir}, true},
		{"file symlink", fakeInfo{"f", fs.ModeSymlink, rp}, true},
		{"cloud folder", fakeInfo{"c", fs.ModeDir, rp | dir}, false},
		{"cloud file", fakeInfo{"c.txt", fs.ModeIrregular, rp}, false},
		{"folder", fakeInfo{"d", fs.ModeDir, dir}, false},
		{"file", fakeInfo{"x.txt", 0, 0}, false},
	} {
		if got := attrsOf(c.info)&vfs.AttrLink != 0; got != c.link {
			t.Errorf("%s: link %v, want %v", c.name, got, c.link)
		}
	}
}

// Cloud placeholders whose content is not on the disk are offline; files
// that are there are not.
func TestOfflineAttr(t *testing.T) {
	const rp = syscall.FILE_ATTRIBUTE_REPARSE_POINT
	for _, c := range []struct {
		name    string
		attrs   uint32
		offline bool
	}{
		{"offline", 0x1000, true},
		{"recall on open", rp | 0x40000, true},
		{"online only (OneDrive)", rp | 0x400000, true},
		{"pinned or local", rp | 0x80000, false},
		{"plain", syscall.FILE_ATTRIBUTE_ARCHIVE, false},
	} {
		if got := attrsOf(fakeInfo{"f.txt", 0, c.attrs})&vfs.AttrOffline != 0; got != c.offline {
			t.Errorf("%s: offline %v, want %v", c.name, got, c.offline)
		}
	}
}

// A real junction is a link both when listed and with Stat, and a plain
// folder is none.
func TestJunctionIsLink(t *testing.T) {
	var f FS
	root := t.TempDir()
	target := filepath.Join(root, "target")
	os.Mkdir(target, 0o755)
	j := filepath.Join(root, "junction")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", j, target).CombinedOutput(); err != nil {
		t.Skipf("mklink: %v %s", err, out)
	}
	attrs := map[string]vfs.Attr{}
	if err := f.List(context.Background(), root, func(es []vfs.Entry) {
		for _, e := range es {
			attrs[e.Name] = e.Attr
		}
	}); err != nil {
		t.Fatal(err)
	}
	st, err := f.Stat(root, "junction")
	if err != nil {
		t.Fatal(err)
	}
	for how, a := range map[string]vfs.Attr{"listed": attrs["junction"], "stat": st.Attr} {
		if a&vfs.AttrLink == 0 || a&vfs.AttrDir == 0 {
			t.Errorf("junction %s: attr %v, want link and dir", how, a)
		}
	}
	if a := attrs["target"]; a&vfs.AttrLink != 0 || a&vfs.AttrDir == 0 {
		t.Errorf("folder: attr %v", a)
	}
}

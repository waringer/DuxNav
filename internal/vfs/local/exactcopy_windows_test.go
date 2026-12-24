package local

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/waringer/DuxNav/internal/platform"
)

// open opens path as another program would.
func open(t *testing.T, path string, access, share uint32) windows.Handle {
	t.Helper()
	h, err := windows.CreateFile(windows.StringToUTF16Ptr(path), access, share, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func ioctl(t *testing.T, path string, code uint32, in []byte) {
	t.Helper()
	h := open(t, path, windows.GENERIC_READ|windows.GENERIC_WRITE, shareAll)
	defer windows.CloseHandle(h)
	var p *byte
	if len(in) > 0 {
		p = &in[0]
	}
	var n uint32
	if err := windows.DeviceIoControl(h, code, p, uint32(len(in)), nil, 0, &n, nil); err != nil {
		t.Skip("not supported here:", err)
	}
}

// hasEFSKey reports whether the account has encrypted files before.
func hasEFSKey() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows NT\CurrentVersion\EFS\CurrentKeys`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	hash, _, err := k.GetBinaryValue("CertificateHash")
	return err == nil && len(hash) > 0
}

// ea is an entry of FILE_FULL_EA_INFORMATION.
func ea(name, value string) []byte {
	b := []byte{0, 0, 0, 0, 0, byte(len(name)), 0, 0}
	binary.LittleEndian.PutUint16(b[6:], uint16(len(value)))
	return append(append(append(b, name...), 0), value...)
}

func setEA(t *testing.T, path, name, value string) {
	t.Helper()
	h := open(t, path, windows.GENERIC_WRITE, shareAll)
	defer windows.CloseHandle(h)
	b := ea(name, value)
	var iosb windows.IO_STATUS_BLOCK
	if err := windows.NtSetEaFile(h, &iosb, &b[0], uint32(len(b))); err != nil {
		t.Fatal(err)
	}
}

// fileState describes all of the file path that a copy takes along.
func fileState(t *testing.T, path string) string {
	t.Helper()
	h := open(t, path, windows.GENERIC_READ, shareAll)
	defer windows.CloseHandle(h)
	i, err := basicOf(h)
	if err != nil {
		t.Fatal(err)
	}
	c := copying{src: h}
	if err := c.findStreams(); err != nil {
		t.Fatal(err)
	}
	created := "now"
	if when := time.Unix(0, (&windows.Filetime{LowDateTime: uint32(i.created), HighDateTime: uint32(i.created >> 32)}).Nanoseconds()); time.Since(when) > time.Hour {
		created = when.String()
	}
	var b strings.Builder
	fmt.Fprintf(&b, "attributes %#x, created %s, written %d, size %d\n", i.attributes, created, i.written, c.size)
	for _, s := range append(c.streams, stream{}) {
		data, err := os.ReadFile(path + s.name)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&b, "%q: %d bytes, %x\n", s.name, len(data), sum(data))
	}
	buf := alignedBytes(1 << 17)
	var iosb windows.IO_STATUS_BLOCK
	if err := windows.NtQueryEaFile(h, &iosb, &buf[0], uint32(len(buf)), false, nil, 0, nil, true); err == nil {
		fmt.Fprintf(&b, "extended %x\n", sum(buf[:iosb.Information]))
	}
	return b.String()
}

func sum(b []byte) (s uint64) {
	for _, c := range b {
		s = s*1099511628211 + uint64(c) + 1
	}
	return s
}

// TestExactCopyAsWindows: a copy of Exact has all that one of CopyFileEx has,
// also when it replaces a file.
func TestExactCopyAsWindows(t *testing.T) {
	big := bytes.Repeat([]byte("0123456789"), 330_000)
	for name, prepare := range map[string]func(t *testing.T, p string){
		"empty":     func(t *testing.T, p string) { os.WriteFile(p, nil, 0o644) },
		"small":     func(t *testing.T, p string) {},
		"big":       func(t *testing.T, p string) { os.WriteFile(p, big, 0o644) },
		"block":     func(t *testing.T, p string) { os.WriteFile(p, make([]byte, copyBlock), 0o644) },
		"protected": func(t *testing.T, p string) { age(t, p) },
		"plain": func(t *testing.T, p string) {
			windows.SetFileAttributes(windows.StringToUTF16Ptr(p), windows.FILE_ATTRIBUTE_NORMAL)
		},
		"temporary": func(t *testing.T, p string) {
			windows.SetFileAttributes(windows.StringToUTF16Ptr(p), windows.FILE_ATTRIBUTE_TEMPORARY|windows.FILE_ATTRIBUTE_NOT_CONTENT_INDEXED|windows.FILE_ATTRIBUTE_OFFLINE)
		},
		"streams": func(t *testing.T, p string) {
			os.WriteFile(p+":Zone.Identifier", []byte("[ZoneTransfer]\r\nZoneId=3\r\n"), 0o644)
			os.WriteFile(p+":empty", nil, 0o644)
			os.WriteFile(p+":big", big, 0o644)
			for i := range 100 {
				os.WriteFile(fmt.Sprintf("%s:%s%d", p, strings.Repeat("n", 100), i), []byte{byte(i)}, 0o644)
			}
			age(t, p)
		},
		"attributes": func(t *testing.T, p string) {
			setEA(t, p, "DUX.ONE", "first")
			setEA(t, p, "DUX.LONGER", strings.Repeat("v", 5001))
			setEA(t, p, "DUX.X", "")
		},
		"compressed": func(t *testing.T, p string) {
			os.WriteFile(p, big, 0o644)
			ioctl(t, p, windows.FSCTL_SET_COMPRESSION, []byte{1, 0})
		},
		"sparse": func(t *testing.T, p string) {
			ioctl(t, p, windows.FSCTL_SET_SPARSE, nil)
			if err := os.Truncate(p, 20<<20); err != nil {
				t.Fatal(err)
			}
		},
		"encrypted": func(t *testing.T, p string) {
			// The first encrypted file of an account makes Windows create a
			// certificate for it and ask for a backup of the key.
			if !hasEFSKey() {
				t.Skip("this account has no key for encryption, and the test must not create one")
			}
			r, _, err := windows.NewLazySystemDLL("advapi32.dll").NewProc("EncryptFileW").Call(uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(p))))
			if r == 0 {
				t.Skip("no encryption here:", err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			src := filepath.Join(dir, "src")
			os.WriteFile(src, []byte("source"), 0o644)
			prepare(t, src)
			for _, overwrite := range []bool{false, true} {
				got := map[bool]string{}
				last := map[bool]int64{}
				for _, exact := range []bool{false, true} {
					dst := filepath.Join(dir, fmt.Sprint("dst", exact, overwrite))
					if overwrite {
						os.WriteFile(dst, big[:2_000_000], 0o644)
						os.WriteFile(dst+":old", []byte("old"), 0o644)
						setEA(t, dst, "DUX.OLD", "old")
						age(t, dst)
					}
					f := fullFS(FS{})
					if exact {
						f = Exact{}
					}
					if err := f.CopyFile(context.Background(), src, dst, overwrite, func(d, total int64) {
						if last[exact] = d; d > total {
							t.Errorf("%d of %d bytes", d, total)
						}
					}); err != nil {
						t.Fatalf("exact %v: %v", exact, err)
					}
					t.Cleanup(func() { windows.SetFileAttributes(windows.StringToUTF16Ptr(dst), windows.FILE_ATTRIBUTE_NORMAL) })
					got[exact] = fileState(t, dst)
				}
				if got[true] != got[false] || last[true] != last[false] {
					t.Errorf("overwrite %v: %d bytes, CopyFileEx reports %d", overwrite, last[true], last[false])
					ours, theirs := strings.Split(got[true], "\n"), strings.Split(got[false], "\n")
					for i := range min(len(ours), len(theirs)) {
						if ours[i] != theirs[i] {
							t.Errorf("%s\nCopyFileEx: %s", ours[i], theirs[i])
							break
						}
					}
				}
			}
		})
	}
}

// TestExactCopyErrors: a copy of Exact fails where one of CopyFileEx does, with
// the same error, and leaves the same behind. The questions of a job and
// "Retry as admin" depend on it.
func TestExactCopyErrors(t *testing.T) {
	const r, w = windows.GENERIC_READ, windows.GENERIC_WRITE
	const sr, sw = windows.FILE_SHARE_READ, windows.FILE_SHARE_WRITE
	for _, c := range []struct {
		name          string
		src, dst      string
		overwrite     bool
		held          string
		access, share uint32
	}{
		{name: "exists", src: "a", dst: "b"},
		{name: "exists, no source", src: "none", dst: "b"},
		{name: "no source", src: "none", dst: "new"},
		{name: "no folder", src: "a", dst: `none\new`},
		{name: "no source folder", src: `none\a`, dst: "new"},
		{name: "folder in a file", src: "a", dst: `b\new`},
		{name: "source a folder", src: "d", dst: "new"},
		{name: "target a folder", src: "a", dst: "d"},
		{name: "target a folder, overwrite", src: "a", dst: "d", overwrite: true},
		{name: "bad name", src: "a", dst: "x?y"},
		{name: "itself", src: "a", dst: "a"},
		{name: "itself, overwrite", src: "a", dst: "a", overwrite: true},
		{name: "source denied", src: "secret", dst: "new"},
		{name: "source denied, exists", src: "secret", dst: "b"},
		{name: "target denied", src: "a", dst: "secret", overwrite: true},
		{name: "folder denied", src: "a", dst: `closed\new`},
		{name: "source locked", src: "a", dst: "new", held: "a", access: r},
		{name: "source written", src: "a", dst: "new", held: "a", access: w, share: sr | sw},
		{name: "source written alone", src: "a", dst: "new", held: "a", access: w, share: sr},
		{name: "source going", src: "a", dst: "new", held: "a", access: r | windows.DELETE, share: shareAll},
		{name: "source going, no share", src: "a", dst: "new", held: "a", access: r | windows.DELETE, share: sr | sw},
		{name: "target read", src: "a", dst: "b", overwrite: true, held: "b", access: r, share: sr},
		{name: "target read, may do all", src: "a", dst: "b", overwrite: true, held: "b", access: r, share: shareAll},
		{name: "new, overwrite", src: "a", dst: "new", overwrite: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			var got [2]string
			for i, f := range []fullFS{FS{}, Exact{}} {
				dir := t.TempDir()
				p := func(n string) string { return filepath.Join(dir, n) }
				for _, n := range []string{"a", "b", "secret"} {
					os.WriteFile(p(n), []byte("content of "+n), 0o644)
				}
				os.Mkdir(p("d"), 0o755)
				os.Mkdir(p("closed"), 0o755)
				setDACL(t, p("secret"), "D:P(D;;GRGW;;;WD)(A;;FA;;;"+me(t)+")")
				setDACL(t, p("closed"), "D:P(D;;0x6;;;WD)(A;;FA;;;"+me(t)+")")
				if c.held != "" {
					h := open(t, p(c.held), c.access, c.share)
					defer windows.CloseHandle(h)
				}
				err := f.CopyFile(context.Background(), p(c.src), p(c.dst), c.overwrite, nil)
				var no windows.Errno
				errors.As(err, &no)
				got[i] = fmt.Sprintf("%v (%d), exists %v, denied %v, missing %v; left %s", err != nil, no,
					errors.Is(err, fs.ErrExist), errors.Is(err, fs.ErrPermission), errors.Is(err, fs.ErrNotExist), names(t, dir))
				for _, n := range []string{"a", "b"} {
					if c.held != n {
						b, _ := os.ReadFile(p(n))
						got[i] += fmt.Sprintf(", %s: %s", n, b)
					}
				}
			}
			if got[0] != got[1] {
				t.Errorf("Exact:      %s\nCopyFileEx: %s", got[1], got[0])
			}
		})
	}
}

// TestExactCopyLeavesNoRest: a copy that ends early leaves nothing of the target,
// whatever it had reached: the content or a further data stream.
func TestExactCopyLeavesNoRest(t *testing.T) {
	const size = 3 << 20
	for _, how := range []string{"cancel", "panic", "error"} {
		for _, at := range []int64{0, copyBlock, size + copyBlock} {
			for _, overwrite := range []bool{false, true} {
				if how == "error" && at != 0 {
					continue
				}
				t.Run(fmt.Sprint(how, at, overwrite), func(t *testing.T) {
					dir := t.TempDir()
					src, dst := filepath.Join(dir, "src"), filepath.Join(dir, "dst")
					os.WriteFile(src, make([]byte, size), 0o644)
					os.WriteFile(src+":more", make([]byte, size), 0o644)
					if overwrite {
						os.WriteFile(dst, []byte("old"), 0o644)
					}
					if how == "error" { // the stream cannot be read
						h := open(t, src+":more", windows.GENERIC_READ, 0)
						defer windows.CloseHandle(h)
					}
					ctx, cancel := context.WithCancel(context.Background())
					defer cancel()
					calls := 0
					err := func() (err error) {
						defer func() {
							if recover() != nil {
								err = context.Canceled
							}
						}()
						return Exact{}.CopyFile(ctx, src, dst, overwrite, func(done, _ int64) {
							if how == "error" || done < at {
								return
							}
							calls++
							if how == "panic" {
								panic("test")
							}
							cancel()
						})
					}()
					if want := error(context.Canceled); how != "error" && !errors.Is(err, want) || how == "error" && !errors.Is(err, windows.ERROR_SHARING_VIOLATION) || calls > 1 {
						t.Errorf("%v after %d calls", err, calls)
					}
					if got := names(t, dir); got != "src" {
						t.Errorf("left %s", got)
					}
				})
			}
		}
	}
}

// TestExactCopyHeld: while a copy runs nobody can put another folder or file in
// the place of its source or target.
func TestExactCopyHeld(t *testing.T) {
	dir := t.TempDir()
	p := func(n string) string { return filepath.Join(dir, n) }
	os.Mkdir(p("from"), 0o755)
	os.Mkdir(p("to"), 0o755)
	os.WriteFile(p(`from\f`), []byte("x"), 0o644)
	tries := 0
	err := Exact{}.CopyFile(context.Background(), p(`from\f`), p(`to\f`), false, func(int64, int64) {
		tries++
		for _, n := range []string{"from", "to", `from\f`, `to\f`} {
			if err := os.Rename(p(n), p(n)+"2"); err == nil {
				t.Errorf("%s was renamed", n)
			}
		}
	})
	if err != nil || tries == 0 {
		t.Errorf("%v, %d calls", err, tries)
	}
}

// TestExactCopyTarget: a link at the target is neither written through nor
// replaced by a file, and a file is not copied onto itself.
func TestExactCopyTarget(t *testing.T) {
	dir := t.TempDir()
	p := func(n string) string { return filepath.Join(dir, n) }
	os.WriteFile(p("a"), []byte("source"), 0o644)
	for _, share := range []uint32{0, shareAll} {
		if share != 0 {
			h := open(t, p("a"), windows.GENERIC_READ|windows.GENERIC_WRITE, share)
			defer windows.CloseHandle(h)
		}
		if err := (Exact{}).CopyFile(context.Background(), p("a"), p("a"), true, nil); err == nil {
			t.Error("copied onto itself")
		}
		if b, _ := os.ReadFile(p("a")); string(b) != "source" {
			t.Fatalf("the source has %q", b)
		}
	}
	os.WriteFile(p("victim"), []byte("keep"), 0o644)
	mkSymlink(t, p("victim"), p("l"), false)
	mkSymlink(t, p("missing"), p("l2"), false)
	for _, n := range []string{"l", "l2"} {
		if err := (Exact{}).CopyFile(context.Background(), p("a"), p(n), true, nil); !errors.Is(err, platform.ErrNotThere) {
			t.Errorf("%s: %v, want ErrNotThere", n, err)
		}
	}
	if b, _ := os.ReadFile(p("victim")); string(b) != "keep" || names(t, dir) != "a l l2 victim" {
		t.Errorf("the target of the link has %q, the folder %s", b, names(t, dir))
	}
}

// TestUserEAs: the attributes of Windows itself are left out, the others stay a
// valid list.
func TestUserEAs(t *testing.T) {
	var list []byte
	last := 0
	for _, e := range [][]byte{ea("$KERNEL.A", "1"), ea("ONE", "12"), ea("$Kernel.B", "123"), ea("TWO", "1234"), ea("$KERNEL.C", "")} {
		for len(list)%4 != 0 {
			list = append(list, 0)
		}
		if len(list) > 0 {
			binary.LittleEndian.PutUint32(list[last:], uint32(len(list)-last))
		}
		last = len(list)
		list = append(list, e...)
	}
	one, two := ea("ONE", "12"), ea("TWO", "1234")
	binary.LittleEndian.PutUint32(one, 16)
	want := append(append(one, make([]byte, 16-len(one))...), two...)
	if got := userEAs(list); !bytes.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
	if got := userEAs(ea("$KERNEL.A", "1")); len(got) != 0 {
		t.Errorf("%q, want nothing", got)
	}
}

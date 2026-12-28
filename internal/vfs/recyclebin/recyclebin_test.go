package recyclebin

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/waringer/DuxNav/internal/vfs"
)

// record builds a $I record of the given version.
func record(version int, path string, size int64, deleted time.Time) []byte {
	le := binary.LittleEndian
	u := append(utf16.Encode([]rune(path)), 0)
	b := make([]byte, 24)
	le.PutUint64(b, uint64(version))
	le.PutUint64(b[8:], uint64(size))
	le.PutUint64(b[16:], uint64(deleted.UnixNano()/100+116444736000000000))
	if version == 2 {
		b = le.AppendUint32(b, uint32(len(u)))
	} else {
		u = append(u, make([]uint16, 260-len(u))...)
	}
	for _, c := range u {
		b = le.AppendUint16(b, c)
	}
	return b
}

func TestParseInfo(t *testing.T) {
	when := time.Date(2026, 11, 25, 10, 30, 0, 0, time.UTC)
	for _, v := range []int{1, 2} {
		info, err := ParseInfo(record(v, `C:\Users\x\Dokumente\a b.txt`, 1234, when))
		if err != nil {
			t.Fatalf("v%d: %v", v, err)
		}
		if info.Path != `C:\Users\x\Dokumente\a b.txt` || info.Size != 1234 || !info.Deleted.Equal(when) {
			t.Errorf("v%d: %+v", v, info)
		}
	}
	// Half a surrogate pair (D83D) in the name stays, or Restore would give
	// the file another name.
	for _, v := range []int{1, 2} {
		b := bytes.Replace(record(v, `C:\a#.txt`, 1, when), []byte{'#', 0}, []byte{0x3D, 0xD8}, 1)
		if info, err := ParseInfo(b); err != nil || info.Path != "C:\\a\xED\xA0\xBD.txt" {
			t.Errorf("v%d: % x, %v", v, info.Path, err)
		}
	}
	for _, b := range [][]byte{nil, make([]byte, 23), record(3, "x", 1, when), make([]byte, 40)} {
		if _, err := ParseInfo(b); err == nil {
			t.Errorf("ParseInfo(% x…) succeeded", b[:min(len(b), 8)])
		}
	}
}

func TestInfoPath(t *testing.T) {
	r := filepath.Join("bin", "$RAB12CD.txt")
	if got, want := InfoPath(r), filepath.Join("bin", "$IAB12CD.txt"); got != want {
		t.Errorf("InfoPath = %q, want %q", got, want)
	}
	if got := InfoPath(filepath.Join("bin", "a.txt")); got != "" {
		t.Errorf("InfoPath of a plain name = %q", got)
	}
}

func TestList(t *testing.T) {
	if filepath.Separator != '\\' {
		t.Skip("the records hold Windows paths")
	}
	bin := t.TempDir()
	when := time.Date(2026, 11, 24, 8, 0, 0, 0, time.UTC)
	mk := func(name string, rec []byte) string {
		p := filepath.Join(bin, "$R"+name)
		if err := os.WriteFile(p, []byte("data"), 0o644); err != nil {
			t.Fatal(err)
		}
		if rec != nil {
			os.WriteFile(filepath.Join(bin, "$I"+name), rec, 0o644)
		}
		return p
	}
	a1 := mk("000001.txt", record(2, `C:\one\a.txt`, 4, when))
	a2 := mk("000002.txt", record(2, `C:\two\a.txt`, 4, when.Add(time.Hour)))
	bare := mk("000003.txt", nil)
	dir := filepath.Join(bin, "$R000004")
	os.Mkdir(dir, 0o755)
	os.WriteFile(filepath.Join(bin, "$I000004"), record(2, `C:\three\Fotos`, 9999, when), 0o644)
	gone := filepath.Join(bin, "$R000005.txt")

	f := FS{Items: func(context.Context) ([]string, error) { return []string{a1, a2, bare, dir, gone}, nil }}
	var got []vfs.Entry
	if err := f.List(context.Background(), "ignored", func(b []vfs.Entry) { got = append(got, b...) }); err != nil {
		t.Fatal(err)
	}
	if len(got) != 4 {
		t.Fatalf("got %d entries, want 4 (the vanished one left out): %+v", len(got), got)
	}
	want := []struct {
		name, display, origin string
		size                  int64
		dir                   bool
	}{
		{a1, "a.txt", `C:\one`, 4, false},
		{a2, "a.txt", `C:\two`, 4, false},
		{bare, "$R000003.txt", "", 4, false},
		{dir, "Fotos", `C:\three`, 9999, true},
	}
	for i, w := range want {
		e := got[i]
		if e.Name != w.name || e.Ext == nil || e.DisplayName() != w.display || e.Ext.Origin != w.origin || e.Size != w.size || e.IsDir() != w.dir {
			t.Errorf("entry %d = %+v %+v, want %+v", i, e, e.Ext, w)
		}
	}
	if got[0].Ext.Deleted != when.Unix() {
		t.Errorf("deleted = %d, want %d", got[0].Ext.Deleted, when.Unix())
	}
}

func TestListUnsupported(t *testing.T) {
	err := FS{}.List(context.Background(), "", func([]vfs.Entry) { t.Error("out called") })
	if !errors.Is(err, vfs.ErrUnsupported) {
		t.Errorf("List without Items: %v", err)
	}
	failed := errors.New("boom")
	err = FS{Items: func(context.Context) ([]string, error) { return nil, failed }}.List(context.Background(), "", nil)
	if !errors.Is(err, failed) {
		t.Errorf("List passes on the error of Items: %v", err)
	}
}

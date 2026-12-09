package app

import (
	"context"
	"slices"
	"testing"

	"github.com/waringer/DuxNav/internal/vfs"
)

// binFS is a fake recycle bin: its entries carry the $R path as name and
// the original name as display name.
type binFS struct{ es []vfs.Entry }

func (f binFS) List(ctx context.Context, dir string, out func([]vfs.Entry)) error {
	out(slices.Clone(f.es))
	return nil
}

func (f binFS) Stat(dir, name string) (vfs.Entry, error) {
	return vfs.Entry{}, vfs.ErrUnsupported
}

func binE(r, display string, dir bool) vfs.Entry {
	e := vfs.Entry{Name: r, Ext: &vfs.EntryExt{Display: display, Origin: `C:\orig`}}
	if dir {
		e.Attr = vfs.AttrDir
	}
	return e
}

func TestRecycleBinPaths(t *testing.T) {
	for _, p := range []string{RecycleBin, "shell:RecycleBinFolder", "SHELL:recyclebinfolder", "Recycle Bin", "recycle bin"} {
		if got := normalize(p); got != RecycleBin {
			t.Errorf("normalize(%q) = %q", p, got)
		}
	}
	if !IsVirtual(RecycleBin) || IsVirtual(ThisPC) || IsVirtual(`C:\`) {
		t.Error("IsVirtual")
	}
	if !IsPseudo(RecycleBin) || !IsPseudo(ThisPC) || IsPseudo(`C:\`) {
		t.Error("IsPseudo")
	}
	if VirtualName(RecycleBin) != RecycleBinLabel || VirtualName(`C:\`) != "" {
		t.Error("VirtualName")
	}
	if p, _ := parentOf(RecycleBin); p != ThisPC {
		t.Errorf("parent %q", p)
	}
	if c := childOf(`C:\`, RecycleBin); c != "" {
		t.Errorf("childOf drive, bin = %q", c)
	}
	if c := childOf(RecycleBin, `C:\x`); c != "" {
		t.Errorf("childOf bin, path = %q", c)
	}
}

// The recycle bin lists through its provider in the mux: entries keep
// their unique $R names, show, sort, filter and select by their original
// names, and are neither entered nor opened.
func TestRecycleBinLister(t *testing.T) {
	const r1, r2, r3 = `C:\$Recycle.Bin\S\$RA1.txt`, `C:\$Recycle.Bin\S\$RB2.txt`, `C:\$Recycle.Bin\S\$RC3`
	// The folder in the bin could be listed: Activate must not enter it.
	local := denyFS{dirs: map[string][]vfs.Entry{`X:\home`: {fileE("x", 1)}, r3: {fileE("inner", 1)}}}
	bin := binFS{es: []vfs.Entry{binE(r3, "b", true), binE(r2, "a.txt", false), binE(r1, "a.txt", false)}}
	h := newDenyHarness(t, local, `X:\home`)
	h.l.fs = vfs.Mux{Default: local, Routes: map[string]vfs.Provider{RecycleBin: bin}}
	free := 0
	h.l.diskFree = func(string) (uint64, uint64, error) { free++; return 1, 2, nil }

	h.l.Navigate("shell:RecycleBinFolder")
	h.settle(t)
	if h.l.Path != RecycleBin || h.l.Message != "" {
		t.Fatalf("path %q message %q", h.l.Path, h.l.Message)
	}
	if h.l.CanUp() {
		t.Error("CanUp in the recycle bin")
	}
	if free != 0 || h.l.Total != 0 {
		t.Errorf("free space asked %d times, total %d", free, h.l.Total)
	}
	if got := h.l.Join(r1); got != r1 {
		t.Errorf("Join = %q", got)
	}
	// Sorted by name: the folder first, then both a.txt (by display name).
	var shown []string
	for i := 0; i < h.l.Len(); i++ {
		shown = append(shown, h.l.Entry(i).DisplayName())
	}
	if !slices.Equal(shown, []string{"b", "a.txt", "a.txt"}) {
		t.Fatalf("shown %v", shown)
	}
	// Both a.txt are separate rows.
	h.l.Click(1, false, false)
	if names := h.l.SelectedNames(); len(names) != 1 || names[0] != h.l.Entry(1).Name {
		t.Fatalf("selected %v", names)
	}
	p, err := ParsePattern("a.*")
	if err != nil {
		t.Fatal(err)
	}
	if n := h.l.SelectPattern(p, true); n != 2 {
		t.Errorf("pattern matched %d", n)
	}
	// Nothing opens: the folder is not entered.
	h.l.Activate(0)
	h.settle(t)
	if h.l.Path != RecycleBin {
		t.Fatalf("Activate entered %q", h.l.Path)
	}
	// The filter matches the display name.
	h.l.SetFilter("b")
	waitView(t, h.l)
	if h.l.Len() != 1 || h.l.Entry(0).Name != r3 {
		t.Errorf("filtered %v", viewNames(h.l))
	}
	h.l.SetFilter("")
	waitView(t, h.l)

	// Back on a local folder, the default provider lists.
	h.l.Navigate(`X:\home`)
	h.settle(t)
	if h.l.Path != `X:\home` || h.l.Len() != 1 {
		t.Fatalf("home: %q %v", h.l.Path, viewNames(h.l))
	}
}

// A recycle bin that cannot be read says so by its name.
func TestRecycleBinError(t *testing.T) {
	local := denyFS{dirs: map[string][]vfs.Entry{`X:\home`: {fileE("x", 1)}}}
	h := newDenyHarness(t, local, `X:\home`)
	h.l.fs = vfs.Mux{Default: local, Routes: map[string]vfs.Provider{RecycleBin: errFS{}}}
	h.l.Navigate(RecycleBin)
	h.settle(t)
	if h.l.Message != "Cannot read the Recycle Bin: no access" {
		t.Errorf("message %q", h.l.Message)
	}
}

type errFS struct{}

func (errFS) List(context.Context, string, func([]vfs.Entry)) error {
	return errNoAccess
}
func (errFS) Stat(string, string) (vfs.Entry, error) { return vfs.Entry{}, errNoAccess }

var errNoAccess = fsErr("no access")

type fsErr string

func (e fsErr) Error() string { return string(e) }

// In a virtual location the lister sorts by the shared VirtualSort; a
// change there reaches the other listers, and leaving gives the tab its
// own sort back.
func TestVirtualSort(t *testing.T) {
	local := denyFS{dirs: map[string][]vfs.Entry{`X:\home`: {fileE("x", 1)}}}
	shared := SortSpec{Key: ByDeleted, Desc: true}
	mux := vfs.Mux{Default: local, Routes: map[string]vfs.Provider{RecycleBin: binFS{es: []vfs.Entry{binE(`C:\$R1`, "a", false)}}}}
	var hs []*harness
	for range 2 {
		h := newDenyHarness(t, local, `X:\home`)
		h.l.fs, h.l.VirtualSort = mux, map[int]*SortSpec{KindBin: &shared}
		h.l.SetSortSpec(SortSpec{Key: BySize})
		hs = append(hs, h)
	}
	a, b := hs[0], hs[1]
	for _, h := range hs {
		h.l.Navigate(RecycleBin)
		h.settle(t)
	}
	if a.l.Sort != shared || a.l.TabSort().Key != BySize {
		t.Fatalf("in the bin: sort %+v own %+v", a.l.Sort, a.l.TabSort())
	}
	a.l.SetSort(ByOrigin)
	if shared.Key != ByOrigin {
		t.Fatalf("shared %+v", shared)
	}
	b.settle(t)
	if b.l.Sort.Key != ByOrigin {
		t.Fatalf("other lister %+v", b.l.Sort)
	}
	var c Lister
	c.inherit(a.l)
	if c.Sort.Key != BySize {
		t.Errorf("inherited %+v", c.Sort)
	}
	a.l.Navigate(`X:\home`)
	a.settle(t)
	if a.l.Sort.Key != BySize || shared.Key != ByOrigin {
		t.Fatalf("after leaving: %+v shared %+v", a.l.Sort, shared)
	}
}

package app

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/waringer/DuxNav/internal/vfs"
)

// treeFS is the fake tree of the RenameTree tests.
func treeFS() (base string, f *sizeFS) {
	base = filepath.Join(string(filepath.Separator), "Holiday")
	j := func(p ...string) string { return filepath.Join(append([]string{base}, p...)...) }
	hidden := vfs.Entry{Name: "h.jpg", Attr: vfs.AttrHidden}
	system := vfs.Entry{Name: "s.jpg", Attr: vfs.AttrSystem}
	f = &sizeFS{dirs: map[string][]vfs.Entry{
		j("Fotos"): {dirE("2024"), fileE("b.jpg", 2), fileE("a.jpg", 1), hidden, dirE("2023"),
			{Name: "link", Attr: vfs.AttrDir | vfs.AttrLink}, {Name: "flink.jpg", Attr: vfs.AttrLink},
			{Name: "hid", Attr: vfs.AttrDir | vfs.AttrHidden}},
		j("Fotos", "2024"):   {fileE("d.jpg", 4), fileE("c.jpg", 3), system},
		j("Fotos", "2023"):   {fileE("e.jpg", 5)},
		j("Fotos", "link"):   {fileE("never.jpg", 1)},
		j("Fotos", "hid"):    {fileE("inhid.jpg", 1)},
		j("Locked"):          {},
		j("Other"):           {dirE("locked"), fileE("o.jpg", 1)},
		j("Other", "locked"): {fileE("x.jpg", 1)},
	}, fail: map[string]bool{j("Other", "locked"): true}}
	return base, f
}

// paths gives the items of r as Folder/Name.
func paths(r RenameTreeResult) []string {
	var out []string
	for _, it := range r.Items {
		out = append(out, filepath.ToSlash(filepath.Join(it.Folder, it.Name))+" ("+it.Parent+")")
	}
	return out
}

func TestRenameTree(t *testing.T) {
	base, f := treeFS()
	targets := []vfs.Entry{fileE("top.txt", 1), dirE("Fotos"), dirE("Other"),
		{Name: "dlink", Attr: vfs.AttrDir | vfs.AttrLink}}
	baseNames := []string{"top.txt", "Fotos", "Other", "dlink"}

	r := RenameTree(context.Background(), f, base, baseNames, targets, Visibility{}, nil)
	want := []string{
		"top.txt (Holiday)",
		"Fotos/a.jpg (Fotos)", "Fotos/b.jpg (Fotos)",
		"Fotos/2023/e.jpg (2023)",
		"Fotos/2024/c.jpg (2024)", "Fotos/2024/d.jpg (2024)",
		"Other/o.jpg (Other)",
	}
	if got := paths(r); !slices.Equal(got, want) {
		t.Errorf("items, hidden not shown:\n got %q\nwant %q", got, want)
	}
	if got := r.Unreadable; !slices.Equal(got, []string{filepath.Join("Other", "locked")}) {
		t.Errorf("unreadable = %q", got)
	}
	fotos := r.Existing["Fotos"]
	for _, n := range []string{"h.jpg", "hid", "link", "flink.jpg", "a.jpg", "2024"} {
		if !slices.Contains(fotos, n) {
			t.Errorf("existing names of Fotos %q lack %q", fotos, n)
		}
	}
	if got := r.Existing[filepath.Join("Fotos", "2024")]; !slices.Contains(got, "s.jpg") {
		t.Errorf("existing names of 2024 %q lack the system file", got)
	}
	if got := r.Existing[""]; !slices.Equal(got, baseNames) {
		t.Errorf("existing names of base = %q", got)
	}
	for _, d := range f.listed {
		if strings.Contains(d, "link") {
			t.Errorf("listed link %s", d)
		}
	}

	var progress []int
	r = RenameTree(context.Background(), f, base, baseNames, targets[1:2], ShowAll, func(n int) { progress = append(progress, n) })
	// after each folder: Fotos, 2023, 2024, hid
	if want := []int{3, 4, 7, 8}; !slices.Equal(progress, want) {
		t.Errorf("progress %v, want %v", progress, want)
	}
	want = []string{
		"Fotos/a.jpg (Fotos)", "Fotos/b.jpg (Fotos)", "Fotos/h.jpg (Fotos)",
		"Fotos/2023/e.jpg (2023)",
		"Fotos/2024/c.jpg (2024)", "Fotos/2024/d.jpg (2024)", "Fotos/2024/s.jpg (2024)",
		"Fotos/hid/inhid.jpg (hid)",
	}
	if got := paths(r); !slices.Equal(got, want) {
		t.Errorf("items, all shown:\n got %q\nwant %q", got, want)
	}
	if len(r.Unreadable) != 0 {
		t.Errorf("unreadable = %q", r.Unreadable)
	}
}

// TestFolderNames: each folder is listed once, with its hidden names; one
// that cannot be read is named and has no names.
func TestFolderNames(t *testing.T) {
	base, f := treeFS()
	f.dirs[base] = []vfs.Entry{dirE("Fotos"), fileE("z.jpg", 1)}
	in, locked := filepath.Join("Fotos", "2024"), filepath.Join("Other", "locked")
	got, bad := FolderNames(context.Background(), f, base, []string{"", in, locked, in, locked, ""})
	if len(got) != 2 || !slices.Equal(got[""], []string{"Fotos", "z.jpg"}) || !slices.Equal(got[in], []string{"d.jpg", "c.jpg", "s.jpg"}) {
		t.Errorf("names %q", got)
	}
	if !slices.Equal(bad, []string{locked}) {
		t.Errorf("unreadable %q", bad)
	}
	if len(f.listed) != 3 {
		t.Errorf("listed %q", f.listed)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got, bad := FolderNames(ctx, f, base, []string{in, locked}); len(got) != 0 || len(bad) != 0 {
		t.Errorf("cancelled: %q %q", got, bad)
	}
}

// hitE is the search hit e in folder, relative to base.
func hitE(base, folder string, e vfs.Entry) vfs.Entry {
	e.Ext = &vfs.EntryExt{Display: e.Name, Origin: folder}
	e.Name = filepath.Join(base, folder, e.Name)
	return e
}

// TestRenameTreeHits: files and folders that lie in another selected folder
// come once, in the order of the walk; the other files come first, with the
// names in their folders.
func TestRenameTreeHits(t *testing.T) {
	base, f := treeFS()
	f.dirs[base] = []vfs.Entry{dirE("Fotos"), dirE("Other"), fileE("z.jpg", 1), fileE("y.jpg", 1)}
	in := filepath.Join("Fotos", "2024")
	hits := []vfs.Entry{
		hitE(base, in, fileE("d.jpg", 4)),
		hitE(base, "Fotos", fileE("b.jpg", 2)),
		hitE(base, "Fotos", dirE("2024")),
		hitE(base, "", fileE("z.jpg", 1)),
		hitE(base, "", dirE("Fotos")),
		hitE(base, "Other", fileE("o.jpg", 1)),
		hitE(base, "Fotos", vfs.Entry{Name: "link", Attr: vfs.AttrDir | vfs.AttrLink}),
		hitE(base, "Fotos", vfs.Entry{Name: "hid", Attr: vfs.AttrDir | vfs.AttrHidden}), // not shown: not in the walk
		hitE(base, "Fotos", vfs.Entry{Name: "h.jpg", Attr: vfs.AttrHidden}),             // not shown either
	}
	n := 0
	r := RenameTreeHits(context.Background(), f, base, hits, Visibility{}, func(int) { n++ })
	want := []string{
		"z.jpg (Holiday)", "Other/o.jpg (Other)", "Fotos/h.jpg (Fotos)",
		"Fotos/a.jpg (Fotos)", "Fotos/b.jpg (Fotos)",
		"Fotos/2023/e.jpg (2023)",
		"Fotos/2024/c.jpg (2024)", "Fotos/2024/d.jpg (2024)",
		"Fotos/hid/inhid.jpg (hid)",
	}
	if got := paths(r); !slices.Equal(got, want) {
		t.Errorf("items:\n got %q\nwant %q", got, want)
	}
	if len(r.Unreadable) != 0 || n != 4 {
		t.Errorf("unreadable %q, %d folders", r.Unreadable, n)
	}
	if got := r.Existing[""]; !slices.Equal(got, []string{"Fotos", "Other", "z.jpg", "y.jpg"}) {
		t.Errorf("names in base %q", got)
	}
	if got := r.Existing["Other"]; !slices.Equal(got, []string{"locked", "o.jpg"}) {
		t.Errorf("names in Other %q", got)
	}
	seen := map[string]bool{}
	for _, d := range f.listed {
		if seen[d] || strings.Contains(d, "link") {
			t.Errorf("listed %q", f.listed)
		}
		seen[d] = true
	}

	// A folder that cannot be read: named once, its files are left out.
	locked := filepath.Join("Other", "locked")
	r = RenameTreeHits(context.Background(), f, base, []vfs.Entry{
		hitE(base, locked, fileE("x.jpg", 1)), hitE(base, "Other", dirE("locked")), hitE(base, "", dirE("Other")),
	}, Visibility{}, nil)
	if got := paths(r); !slices.Equal(got, []string{"Other/o.jpg (Other)"}) || !slices.Equal(r.Unreadable, []string{locked}) {
		t.Errorf("locked: items %q, unreadable %q", got, r.Unreadable)
	}
	// Folders whose names start alike are not in one another.
	f.dirs[filepath.Join(base, "Fotos2")] = []vfs.Entry{fileE("q.jpg", 1)}
	r = RenameTreeHits(context.Background(), f, base, []vfs.Entry{
		hitE(base, "", dirE("Fotos2")), hitE(base, "", dirE("Fotos")),
	}, Visibility{}, nil)
	if got := paths(r); len(got) == 0 || got[0] != "Fotos2/q.jpg (Fotos2)" {
		t.Errorf("alike: %q", got)
	}
}

// TestRenameTreeCancel: a cancelled walk stops and reports no folders as
// unreadable.
func TestRenameTreeCancel(t *testing.T) {
	base, f := treeFS()
	f.block = map[string]bool{filepath.Join(base, "Fotos", "2023"): true}
	f.gate = make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan RenameTreeResult)
	go func() {
		done <- RenameTree(ctx, f, base, nil, []vfs.Entry{dirE("Fotos"), dirE("Other")}, Visibility{}, nil)
	}()
	cancel()
	r := <-done
	if len(r.Unreadable) != 0 {
		t.Errorf("unreadable = %q", r.Unreadable)
	}
	for _, d := range f.listed {
		if strings.Contains(d, "Other") {
			t.Errorf("listed %s after the cancel", d)
		}
	}
}

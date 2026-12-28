package backup

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// TestParseName: ParseName undoes Name and takes no other name.
func TestParseName(t *testing.T) {
	for _, mark := range []string{"", BeforeRestore} {
		for _, n := range []int{1, 2, 10, 100} {
			name := Name(at, mark, n)
			if made, m, k, ok := ParseName(name); !ok || !made.Equal(at) || m != mark || k != n {
				t.Errorf("%s: %v %q %d %v", name, made, m, k, ok)
			}
		}
	}
	for _, name := range []string{"", "mine.zip", "duxnav-backup-.zip", "duxnav-backup-20261228-140307",
		"duxnav-backup-20261328-140307.zip", "duxnav-backup-20261228-1403.zip", "duxnav-backup-20261228-140307-1.zip",
		"duxnav-backup-20261228-140307-02.zip", "duxnav-backup-20261228-140307-+2.zip", "duxnav-backup-20261228-1403072.zip",
		"duxnav-backup-20261228-140307 (2).zip", "duxnav-backup-20261228-140307-2-before-restore.zip",
		"duxnav-backup-20261228-140307-.zip", "x-duxnav-backup-20261228-140307.zip", "duxnav-backup-20261228-140307.zip.bak"} {
		if _, _, _, ok := ParseName(name); ok {
			t.Errorf("%q is taken", name)
		}
	}
}

// TestList: the backups newest first, by time, then counter; nothing else,
// and no folder; a folder that is missing has none, one that cannot be read
// is an error.
func TestList(t *testing.T) {
	dir := t.TempDir()
	old, late := at.AddDate(0, 0, -30), at.AddDate(0, 1, 0)
	want := []string{Name(late, "", 1), Name(at, "", 10), Name(at, "", 2), Name(at, BeforeRestore, 1), Name(old, "", 1)}
	files := map[string]string{"mine.zip": "x", "settings.json": "{}"}
	for i, name := range want {
		files[name] = "12345"[:i+1]
	}
	put(t, dir, files)
	if err := os.Mkdir(filepath.Join(dir, Name(at, "", 3)), 0o755); err != nil {
		t.Fatal(err)
	}
	list, err := List(dir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for i, e := range list {
		got = append(got, filepath.Base(e.Path))
		if e.Size != int64(i+1) || filepath.Dir(e.Path) != dir {
			t.Errorf("%+v", e)
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	if list, err := List(filepath.Join(dir, "none")); err != nil || len(list) != 0 {
		t.Errorf("missing folder: %v, %v", list, err)
	}
	if list, err := List(filepath.Join(dir, "mine.zip")); err == nil {
		t.Errorf("a file: %v", list)
	}
}

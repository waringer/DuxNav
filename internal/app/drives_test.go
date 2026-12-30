package app

import (
	"testing"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs"
)

// The entries of ThisPC carry what the columns of the drives show: the
// capacity as Size, free space, file system and type; a drive that is not
// ready has no sizes and no file system.
func TestThisPCEntries(t *testing.T) {
	home := `C:\home`
	f := denyFS{dirs: map[string][]vfs.Entry{home: nil}, deny: map[string]bool{}}
	h := newDenyHarness(t, f, home)
	h.l.drivesFor = func() []platform.Drive {
		return []platform.Drive{
			{Root: `C:\`, Type: platform.DriveFixed, Ready: true, Total: 1000, Free: 250, FS: "NTFS"},
			{Root: `E:\`, Type: platform.DriveRemovable},
		}
	}
	h.l.Navigate(ThisPC)
	h.settle(t)
	if h.l.Len() != 2 {
		t.Fatalf("%d drives", h.l.Len())
	}
	c, e := h.l.Entry(h.l.IndexOf(`C:\`)), h.l.Entry(h.l.IndexOf(`E:\`))
	if c.Size != 1000 || DriveFree(c) != 250 || DriveFS(c) != "NTFS" || string(DriveKind(c)) != platform.DriveFixed.String() {
		t.Errorf("C: %+v %+v", *c, *c.Ext)
	}
	if e.Size != 0 || DriveFree(e) != 0 || DriveFS(e) != "" || string(DriveKind(e)) != platform.DriveRemovable.String() {
		t.Errorf("E: %+v %+v", *e, *e.Ext)
	}
}

// The columns of the drives sort by their values, not by the fields of
// folders.
func TestSortDrives(t *testing.T) {
	drive := func(name string, total, free int64, fs string, kind i18n.Msg) vfs.Entry {
		return vfs.Entry{Name: name, Size: total, Attr: vfs.AttrDir, Ext: &vfs.EntryExt{Free: free, FS: fs, Kind: kind}}
	}
	es := []vfs.Entry{
		drive(`C:\`, 1000, 100, "NTFS", "Local Disk"),  // used 900
		drive(`D:\`, 4000, 3500, "exFAT", "Removable"), // used 500: not the order of Size
		drive(`E:\`, 500, 400, "ReFS", "CD Drive"),     // used 100
	}
	for _, c := range []struct {
		key  SortKey
		want string
	}{
		{ByFree, `C:\ E:\ D:\`},
		{ByUsed, `E:\ D:\ C:\`},
		{ByFS, `D:\ C:\ E:\`},
		{ByType, `E:\ C:\ D:\`},
	} {
		got := append([]vfs.Entry(nil), es...)
		SortEntries(got, SortSpec{Key: c.key})
		if s := got[0].Name + " " + got[1].Name + " " + got[2].Name; s != c.want {
			t.Errorf("sort %d: %s, want %s", c.key, s, c.want)
		}
	}
}

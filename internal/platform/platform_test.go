package platform

import (
	"os"
	"testing"
)

func TestDrives(t *testing.T) {
	ds := Drives()
	if len(ds) == 0 {
		t.Fatal("no drives found")
	}
	ready := 0
	for _, d := range ds {
		t.Logf("%-4s %-30s type=%v ready=%v free=%d total=%d", d.Root, d.DisplayName(), d.Type, d.Ready, d.Free, d.Total)
		if d.Ready {
			ready++
			if d.Total == 0 || d.Free > d.Total {
				t.Errorf("%s: implausible sizes free=%d total=%d", d.Root, d.Free, d.Total)
			}
		}
	}
	if ready == 0 {
		t.Error("no ready drive")
	}
}

func TestDiskFree(t *testing.T) {
	free, total, err := DiskFree(os.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if total == 0 || free > total {
		t.Fatalf("free=%d total=%d", free, total)
	}
}

func TestDisplayName(t *testing.T) {
	cases := []struct {
		d    Drive
		want string
	}{
		{Drive{Root: `C:\`, Type: DriveFixed}, "Local Disk (C:)"},
		{Drive{Root: `F:\`, Label: "Data 2TB SSD", Type: DriveFixed}, "Data 2TB SSD (F:)"},
		{Drive{Root: "/", Label: "Root"}, "Root"},
	}
	for _, c := range cases {
		if got := c.d.DisplayName(); got != c.want {
			t.Errorf("DisplayName() = %q, want %q", got, c.want)
		}
	}
}

func TestVolumeOf(t *testing.T) {
	tmp := os.TempDir()
	v, err := VolumeOf(tmp)
	if err != nil || v.ID == "" {
		t.Fatalf("%v %v", v, err)
	}
	t.Logf("%s: %s %v", tmp, v.ID, v.Kind)
	// A path that does not exist yet lies on the volume of its parent.
	w, err := VolumeOf(tmp + string(os.PathSeparator) + "does-not-exist" + string(os.PathSeparator) + "x")
	if err != nil || w != v {
		t.Fatalf("missing path: %v %v", w, err)
	}
	if dir := os.Getenv("DUXNAV_TEST_VOLUME"); dir != "" {
		n, err := VolumeOf(dir)
		t.Logf("%s: %v %v", dir, n, err)
	}
}

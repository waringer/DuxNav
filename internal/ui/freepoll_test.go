package ui

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/testtemp/testdrives"
)

// fakeSpace is the free space of the drives of a test: the folders below a
// folder "net" lie on a network drive.
type fakeSpace struct {
	mu    sync.Mutex
	free  uint64
	reads map[string]int // by the name of the folder
}

func (f *fakeSpace) set(free uint64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.free = free
}

func (f *fakeSpace) count(name string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reads[name]
}

// freeDriver opens the folder "disk" in the left and "net" in the right
// list, with the settings lister.
func freeDriver(t *testing.T, lister string) (*uiDriver, *fakeSpace, string) {
	t.Helper()
	f := &fakeSpace{free: 1000, reads: map[string]int{}}
	app.SetDiskSpace(func(path string) (uint64, uint64, error) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.reads[filepath.Base(path)]++
		return f.free, 5000, nil
	}, func(path string) platform.DriveType {
		if strings.EqualFold(filepath.Base(path), "net") {
			return platform.DriveNetwork
		}
		return platform.DriveFixed
	})
	t.Cleanup(func() { app.SetDiskSpace(nil, nil) })
	root := t.TempDir()
	for _, n := range []string{"disk", "net", "other"} {
		if err := os.Mkdir(filepath.Join(root, n), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	d, _ := setPanelDriver(t, `{"version": 1, "lister": {`+lister+`}}`)
	d.u.ws.Panes[0].Lister().Navigate(filepath.Join(root, "disk"))
	d.u.ws.Panes[1].Lister().Navigate(filepath.Join(root, "net"))
	d.settle()
	if !d.u.ws.Both() {
		t.Fatal("one list only")
	}
	return d, f, root
}

// at draws frames as if skew had passed since the start, long enough for a
// read started by them to arrive.
func (d *uiDriver) at(skew time.Duration) {
	d.skew = skew
	for range 5 {
		d.frame()
		time.Sleep(10 * time.Millisecond)
	}
	d.frame()
}

// The free space follows other programs after the interval of the drive,
// not before, and once per interval.
func TestFreeSpacePoll(t *testing.T) {
	d, f, _ := freeDriver(t, "")
	local, network := d.u.ws.Panes[0].Lister(), d.u.ws.Panes[1].Lister()
	if d.u.freePoll.wake == nil {
		t.Fatal("no timer")
	}
	disk, net := f.count("disk"), f.count("net")
	f.set(900)
	d.at(8 * time.Second)
	if local.Free != 1000 || f.count("disk") != disk {
		t.Fatalf("after 8 s: free %d", local.Free)
	}
	d.at(11 * time.Second)
	if local.Free != 900 || f.count("disk") != disk+1 {
		t.Errorf("after 11 s: free %d, %d reads", local.Free, f.count("disk")-disk)
	}
	if network.Free != 1000 || f.count("net") != net {
		t.Errorf("network after 11 s: free %d", network.Free)
	}
	if wait := d.u.freePoll.wakeAt.Sub(d.u.dates.now); wait <= 5*time.Second || wait > 10*time.Second {
		t.Errorf("next in %v", wait)
	}
	d.at(31 * time.Second)
	if network.Free != 900 || f.count("net") != net+1 {
		t.Errorf("network after 31 s: free %d, %d reads", network.Free, f.count("net")-net)
	}
}

// The timer draws the frame that reads: nothing else happens in the window.
func TestFreeSpacePollWakes(t *testing.T) {
	d, f, _ := freeDriver(t, "")
	l := d.u.ws.Panes[0].Lister()
	f.set(900)
	d.u.freePoll.wakeAt = time.Time{} // arm the timer anew, for the skewed time
	d.at(9500 * time.Millisecond)     // it fires in less than 0.5 s
	deadline := time.After(5 * time.Second)
	for l.Free != 900 {
		select {
		case <-d.dirty:
			d.frame()
		case <-deadline:
			t.Fatal("no redraw")
		}
	}
}

// Never reads nothing and arms no timer; a changed setting works at once
// and for its kind of drive only.
func TestFreeSpacePollSettings(t *testing.T) {
	d, f, _ := freeDriver(t, `"freeSpaceLocal": "never", "freeSpaceNetwork": "never"`)
	local, network := d.u.ws.Panes[0].Lister(), d.u.ws.Panes[1].Lister()
	f.set(900)
	d.at(time.Hour)
	if local.Free != 1000 || network.Free != 1000 || d.u.freePoll.wake != nil {
		t.Fatalf("never: free %d and %d, timer %v", local.Free, network.Free, d.u.freePoll.wake != nil)
	}
	d.runOK("Settings lister.freeSpaceNetwork=5m")
	d.at(time.Hour)
	if local.Free != 1000 || network.Free != 900 || d.u.freePoll.wake == nil {
		t.Errorf("network 5m: free %d and %d, timer %v", local.Free, network.Free, d.u.freePoll.wake != nil)
	}
	d.runOK("Settings lister.freeSpaceLocal=5s")
	d.at(time.Hour)
	if local.Free != 900 {
		t.Errorf("local 5s: free %d", local.Free)
	}
	d.runOK("Settings lister.freeSpaceLocal=never lister.freeSpaceNetwork=never")
	d.frame()
	if d.u.freePoll.wake != nil {
		t.Error("a timer after never")
	}
}

// Hidden tabs, a hidden list and lists behind a panel are not read; the
// lists catch up when the panel closes.
func TestFreeSpacePollHidden(t *testing.T) {
	d, f, root := freeDriver(t, "")
	u := d.u
	u.ws.AddTab(0, filepath.Join(root, "other"), -1, true) // hides the tab "disk"
	d.settle()
	d.runOK("Set DUAL=off") // hides the right list
	d.settle()
	other, disk, net := f.count("other"), f.count("disk"), f.count("net")
	d.at(time.Minute)
	if f.count("other") != other+1 || f.count("disk") != disk || f.count("net") != net {
		t.Errorf("reads: shown %d, hidden tab %d, hidden list %d", f.count("other")-other, f.count("disk")-disk, f.count("net")-net)
	}
	d.openSettings()
	time.Sleep(time.Second) // freeInterval
	f.set(900)
	d.at(2 * time.Minute)
	if f.count("other") != other+1 || u.freePoll.wake != nil {
		t.Errorf("behind the panel: %d reads, timer %v", f.count("other")-other-1, u.freePoll.wake != nil)
	}
	d.runOK("Settings CLOSE")
	d.at(2 * time.Minute)
	if u.lister().Free != 900 {
		t.Errorf("panel closed: free %d", u.lister().Free)
	}
}

// thisPCDriver shows This PC in the left list, with the local drive C: and
// the network drive N:, and the folder "disk" in the right one.
func thisPCDriver(t *testing.T, lister string) (*uiDriver, *fakeSpace) {
	t.Helper()
	app.SetDrives(func() []platform.Drive {
		return []platform.Drive{
			{Root: `C:\`, Type: platform.DriveFixed, Ready: true, Total: 5000, Free: 1000},
			{Root: `N:\`, Type: platform.DriveNetwork, Ready: true, Total: 5000, Free: 1000},
		}
	})
	t.Cleanup(func() { app.SetDrives(testdrives.List) })
	d, f, root := freeDriver(t, lister)
	d.u.ws.Panes[1].Lister().Navigate(filepath.Join(root, "disk"))
	d.u.ws.Panes[0].Lister().Navigate(app.ThisPC)
	d.settle()
	return d, f
}

func driveFree(d *uiDriver, root string) int64 {
	l := d.u.ws.Panes[0].Lister()
	return app.DriveFree(l.Entry(l.IndexOf(root)))
}

// The drives in This PC follow the interval of their kind.
func TestFreeSpacePollThisPC(t *testing.T) {
	d, f := thisPCDriver(t, "")
	f.set(900)
	d.at(8 * time.Second)
	if c, n := driveFree(d, `C:\`), driveFree(d, `N:\`); c != 1000 || n != 1000 {
		t.Fatalf("after 8 s: C: %d, N: %d", c, n)
	}
	d.at(11 * time.Second)
	if c, n := driveFree(d, `C:\`), driveFree(d, `N:\`); c != 900 || n != 1000 {
		t.Errorf("after 11 s: C: %d, N: %d", c, n)
	}
	if wait := d.u.freePoll.wakeAt.Sub(d.u.dates.now); wait <= 5*time.Second || wait > 10*time.Second {
		t.Errorf("next in %v", wait)
	}
	d.at(31 * time.Second)
	if n := driveFree(d, `N:\`); n != 900 {
		t.Errorf("after 31 s: N: %d", n)
	}
}

// Never works per kind of drive; jobs reread all drives also then.
func TestFreeSpacePollThisPCNever(t *testing.T) {
	d, f := thisPCDriver(t, `"freeSpaceLocal": "never", "freeSpaceNetwork": "never"`)
	f.set(900)
	d.at(time.Hour)
	if c, n := driveFree(d, `C:\`), driveFree(d, `N:\`); c != 1000 || n != 1000 || d.u.freePoll.wake != nil {
		t.Fatalf("never: C: %d, N: %d, timer %v", c, n, d.u.freePoll.wake != nil)
	}
	d.runOK("Settings lister.freeSpaceNetwork=5m")
	d.at(time.Hour)
	if c, n := driveFree(d, `C:\`), driveFree(d, `N:\`); c != 1000 || n != 900 {
		t.Errorf("network 5m: C: %d, N: %d", c, n)
	}
	d.u.refreshFreeAll() // a job wrote a file
	d.at(time.Hour)
	if c := driveFree(d, `C:\`); c != 900 {
		t.Errorf("after a job: C: %d", c)
	}
}

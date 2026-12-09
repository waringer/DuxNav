package local

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/waringer/DuxNav/internal/platform"
)

// fakeReconnect replaces reconnect by f and counts the calls.
func fakeReconnect(t *testing.T, f func(dir string) (bool, error)) (calls *int) {
	t.Helper()
	calls = new(int)
	old := reconnect
	reconnect = func(dir string) (bool, error) {
		*calls++
		return f(dir)
	}
	t.Cleanup(func() { reconnect = old })
	return calls
}

// fakeNetwork makes every path a network drive and the errors for which
// isNet returns true network errors; it counts the drive changes notified.
func fakeNetwork(t *testing.T, isNet func(error) bool) (changes *atomic.Int32) {
	t.Helper()
	changes = new(atomic.Int32)
	oldErr, oldDrive := networkError, onNetworkDrive
	networkError = isNet
	onNetworkDrive = func(string) bool { return true }
	platform.SetOnDriveChange(func() { changes.Add(1) })
	t.Cleanup(func() {
		networkError, onNetworkDrive = oldErr, oldDrive
		platform.SetOnDriveChange(nil)
	})
	return changes
}

// A folder that appears by reconnecting its drive is listed and probed.
func TestListReconnects(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "share")
	calls := fakeReconnect(t, func(d string) (bool, error) {
		if d != dir {
			return false, nil
		}
		return true, os.MkdirAll(filepath.Join(dir, "sub"), 0o755)
	})
	got, _, err := collect(t, FS{}, dir)
	if err != nil || len(got) != 1 || got[0].Name != "sub" {
		t.Fatalf("List = %v, %v", got, err)
	}
	if *calls != 1 {
		t.Errorf("reconnects %d, want 1", *calls)
	}
	// Opening fine needs no reconnect.
	if _, _, err := collect(t, FS{}, dir); err != nil || *calls != 1 {
		t.Errorf("second List: %v, reconnects %d", err, *calls)
	}

	dir2 := filepath.Join(filepath.Dir(dir), "share2")
	fakeReconnect(t, func(d string) (bool, error) {
		return true, os.MkdirAll(filepath.Join(d, "x"), 0o755)
	})
	if ok, err := (FS{}).HasSubdirs(context.Background(), dir2); !ok || err != nil {
		t.Errorf("HasSubdirs = %v, %v", ok, err)
	}
}

// A failed reconnect returns its error; a folder that is not on a remembered
// drive keeps the error of the open.
func TestListReconnectFails(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "gone")
	rerr := &platform.ReconnectError{Drive: "M:", Err: errors.New("offline")}
	tried := true
	fakeReconnect(t, func(string) (bool, error) {
		if !tried {
			return false, nil
		}
		return true, rerr
	})
	if _, _, err := collect(t, FS{}, dir); err != rerr {
		t.Fatalf("List = %v, want the reconnect error", err)
	}
	if _, err := (FS{}).HasSubdirs(context.Background(), dir); err != rerr {
		t.Fatalf("HasSubdirs = %v, want the reconnect error", err)
	}
	tried = false
	if _, _, err := collect(t, FS{}, dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("List = %v, want not found", err)
	}
}

// An open failing with a network error marks the drive disconnected, a
// successful one clears the mark; only the changes are notified. Other
// errors leave the mark alone.
func TestDriveMarks(t *testing.T) {
	root := t.TempDir()
	vol := filepath.VolumeName(root)
	if len(vol) != 2 {
		t.Skip("needs a drive letter")
	}
	fakeReconnect(t, func(string) (bool, error) { return false, nil })
	netDown := true
	changes := fakeNetwork(t, func(err error) bool { return netDown && errors.Is(err, os.ErrNotExist) })
	t.Cleanup(func() { platform.SetDriveOffline(vol, false) })
	platform.SetDriveOffline(vol, false)
	changes.Store(0)

	dir := filepath.Join(root, "share")
	for range 2 {
		if _, _, err := collect(t, FS{}, dir); err == nil {
			t.Fatal("List of a missing folder worked")
		}
	}
	if !platform.DriveDisconnected(vol+`\`) || changes.Load() != 1 {
		t.Fatalf("after failures: disconnected %v, changes %d; want true, 1", platform.DriveDisconnected(vol+`\`), changes.Load())
	}
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if ok, err := (FS{}).HasSubdirs(context.Background(), dir); ok || err != nil {
		t.Fatalf("HasSubdirs = %v, %v", ok, err)
	}
	if platform.DriveDisconnected(vol) || changes.Load() != 2 {
		t.Fatalf("after success: disconnected %v, changes %d; want false, 2", platform.DriveDisconnected(vol), changes.Load())
	}
	netDown = false // another error than a network one
	if _, _, err := collect(t, FS{}, filepath.Join(root, "gone")); err == nil {
		t.Fatal("List of a missing folder worked")
	}
	if platform.DriveDisconnected(vol) || changes.Load() != 2 {
		t.Errorf("other error: disconnected %v, changes %d", platform.DriveDisconnected(vol), changes.Load())
	}
}

// Listing a server marks it disconnected on a network error and clears the
// mark when the shares list again; other errors do not mark.
func TestServerMarks(t *testing.T) {
	const server = `\\offsrv`
	var down, netErr = true, true
	errDown := errors.New("network path not found")
	old := shares
	shares = func(string) ([]string, error) {
		if down {
			return nil, errDown
		}
		return []string{"pub"}, nil
	}
	t.Cleanup(func() { shares = old; platform.SetDriveOffline(server, false) })
	changes := fakeNetwork(t, func(err error) bool { return netErr && errors.Is(err, errDown) })

	for range 2 {
		if _, _, err := collect(t, FS{}, server); err == nil {
			t.Fatal("List of an unreachable server worked")
		}
	}
	if !platform.RemoteDisconnected(server) || changes.Load() != 1 {
		t.Fatalf("after failures: disconnected %v, changes %d; want true, 1", platform.RemoteDisconnected(server), changes.Load())
	}
	down = false
	if got, _, err := collect(t, FS{}, server); err != nil || len(got) != 1 {
		t.Fatalf("List = %v, %v", got, err)
	}
	if platform.RemoteDisconnected(server) || changes.Load() != 2 {
		t.Fatalf("after success: disconnected %v, changes %d; want false, 2", platform.RemoteDisconnected(server), changes.Load())
	}
	down, netErr = true, false
	if _, _, err := collect(t, FS{}, server); err == nil {
		t.Fatal("List worked")
	}
	if platform.RemoteDisconnected(server) || changes.Load() != 2 {
		t.Errorf("other error: disconnected %v, changes %d", platform.RemoteDisconnected(server), changes.Load())
	}
}

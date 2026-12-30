package platform

import (
	"errors"
	"io/fs"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestMergeRemembered(t *testing.T) {
	drives := []Drive{
		{Root: `C:\`, Type: DriveFixed, Ready: true},
		{Root: `N:\`, Label: "Private", Type: DriveNetwork, Ready: true},
		{Root: `Q:\`, Type: DriveNetwork}, // present but unavailable
		{Root: `R:\`, Type: DriveFixed, Ready: true},
	}
	rem := []remembered{
		{Letter: "m:", Remote: `\10.21.3.1\Public`},
		{Letter: "N:", Remote: `\10.21.3.1\Private`},
		{Letter: "Q:", Remote: `\10.21.3.1\Backups`},
	}
	got := mergeRemembered(drives, rem)
	want := []struct {
		root, name, typ, remote string
		disconnected            bool
	}{
		{`C:\`, "Local Disk (C:)", "Local Disk", "", false},
		{`M:\`, `Public (\10.21.3.1) (M:)`, "Disconnected Network Drive", `\10.21.3.1\Public`, true},
		{`N:\`, "Private (N:)", "Network Drive", `\10.21.3.1\Private`, false},
		{`Q:\`, `Backups (\10.21.3.1) (Q:)`, "Disconnected Network Drive", `\10.21.3.1\Backups`, true},
		{`R:\`, "Local Disk (R:)", "Local Disk", "", false},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d drives, want %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		d := got[i]
		if d.Root != w.root || d.DisplayName() != w.name || string(d.TypeName()) != w.typ || d.Remote != w.remote || d.Disconnected != w.disconnected {
			t.Errorf("drive %d = %q %q %q %q %v, want %+v", i, d.Root, d.DisplayName(), d.TypeName(), d.Remote, d.Disconnected, w)
		}
	}
}

func TestRemoteLabel(t *testing.T) {
	for in, want := range map[string]string{
		`\10.21.3.1\Public`: `Public (\10.21.3.1)`,
		`\srv\share\sub\`:   `sub (\srv\share)`,
		`\srv`:              `\srv`,
		`odd`:               `odd`,
	} {
		if got := remoteLabel(in); got != want {
			t.Errorf("remoteLabel(%q) = %q, want %q", in, got, want)
		}
	}
}

// fakeConn replaces the OS hooks of Reconnect: the letters in down are
// remembered and not connected until restored.
type fakeConn struct {
	mu       sync.Mutex
	down     map[string]bool
	restores atomic.Int32
	err      error         // returned by restore
	gate     chan struct{} // restore waits for it if not nil
	started  chan struct{} // signalled when a restore starts
}

func (f *fakeConn) install(t *testing.T) {
	t.Helper()
	oc, or, on := connUnavailable, restoreConn, needsSignIn
	connUnavailable = func(letter string) (string, bool) {
		f.mu.Lock()
		defer f.mu.Unlock()
		return `\srv\` + letter[:1], f.down[letter]
	}
	restoreConn = func(letter string) error {
		f.restores.Add(1)
		if f.started != nil {
			f.started <- struct{}{}
		}
		if f.gate != nil {
			<-f.gate
		}
		if f.err != nil {
			return f.err
		}
		f.mu.Lock()
		f.down[letter] = false
		f.mu.Unlock()
		return nil
	}
	needsSignIn = func(err error) bool { return errors.Is(err, errSignIn) }
	t.Cleanup(func() {
		connUnavailable, restoreConn, needsSignIn = oc, or, on
		restoreMu.Lock()
		clear(restores)
		restoreMu.Unlock()
	})
}

var errSignIn = errors.New("sign-in failed")

func TestReconnect(t *testing.T) {
	f := &fakeConn{down: map[string]bool{"M:": true}}
	f.install(t)

	for _, p := range []string{`C:\x`, `\srv\share\x`, `rel`} {
		if tried, err := Reconnect(p); tried || err != nil {
			t.Errorf("Reconnect(%q) = %v, %v, want no try", p, tried, err)
		}
	}
	if tried, err := Reconnect(`m:\a\b`); !tried || err != nil {
		t.Fatalf("Reconnect(M:) = %v, %v, want a successful try", tried, err)
	}
	if n := f.restores.Load(); n != 1 {
		t.Fatalf("restores = %d, want 1", n)
	}
	if f.down["M:"] {
		t.Fatal("M: still down")
	}
}

func TestReconnectFails(t *testing.T) {
	f := &fakeConn{down: map[string]bool{"M:": true}, err: errSignIn}
	f.install(t)
	tried, err := Reconnect(`M:\a`)
	var re *ReconnectError
	if !tried || !errors.As(err, &re) || re.Drive != "M:" || re.Remote != `\srv\M` {
		t.Fatalf("Reconnect = %v, %v (%T), want a ReconnectError", tried, err, err)
	}
	msg := err.Error()
	if !strings.HasPrefix(msg, `Could not reconnect M: (\srv\M): sign-in failed`) || !strings.Contains(msg, "Sign-in needed") {
		t.Errorf("message %q", msg)
	}
	// "The network path was not found" must not read as a missing folder.
	re.Err = fs.ErrNotExist
	if errors.Is(err, fs.ErrNotExist) {
		t.Error("a ReconnectError reads as not found")
	}
	if strings.Contains((&ReconnectError{Drive: "M:", Err: errors.New("offline")}).Error(), "Sign-in") {
		t.Error("sign-in hint on another error")
	}
	// The next access tries again.
	if tried, _ := Reconnect(`M:\a`); !tried || f.restores.Load() != 2 {
		t.Errorf("second try: tried %v, restores %d", tried, f.restores.Load())
	}
}

// Two panes opening the same drive restore it once; both retry.
func TestReconnectConcurrent(t *testing.T) {
	f := &fakeConn{down: map[string]bool{"M:": true}, gate: make(chan struct{}), started: make(chan struct{}, 2)}
	f.install(t)
	type res struct {
		tried bool
		err   error
	}
	out := make(chan res, 2)
	call := func() {
		tried, err := Reconnect(`M:\`)
		out <- res{tried, err}
	}
	go call()
	<-f.started
	go call()
	time.Sleep(50 * time.Millisecond) // the second call waits for the first
	close(f.gate)
	for range 2 {
		if r := <-out; !r.tried || r.err != nil {
			t.Errorf("Reconnect = %v, %v, want a successful try", r.tried, r.err)
		}
	}
	if n := f.restores.Load(); n != 1 {
		t.Errorf("restores = %d, want 1", n)
	}
	// Right after, a caller whose open failed meanwhile is told to retry.
	if tried, err := Reconnect(`M:\x`); !tried || err != nil {
		t.Errorf("after: %v, %v, want a retry", tried, err)
	}
}

// clearMarks removes all disconnected marks and the change hook at the end
// of the test.
func clearMarks(t *testing.T) *atomic.Int32 {
	t.Helper()
	n := new(atomic.Int32)
	SetOnDriveChange(func() { n.Add(1) })
	t.Cleanup(func() {
		SetOnDriveChange(nil)
		offlineMu.Lock()
		clear(offline)
		offlineMu.Unlock()
	})
	return n
}

func TestDriveMarks(t *testing.T) {
	changes := clearMarks(t)
	if !SetDriveOffline(`u:\config\x`, true) || SetDriveOffline(`U:\`, true) || changes.Load() != 1 {
		t.Fatalf("mark: changes %d, want 1", changes.Load())
	}
	for p, want := range map[string]bool{`U:\`: true, `u:`: true, `U:\x`: false, `M:\`: false, `\srv\share`: false, "": false} {
		if got := DriveDisconnected(p); got != want {
			t.Errorf("DriveDisconnected(%q) = %v, want %v", p, got, want)
		}
	}
	if SetDriveOffline(`\srv\share`, true) || SetDriveOffline(`relative`, true) || changes.Load() != 1 {
		t.Error("a path without drive or server was marked")
	}
	if !SetDriveOffline(`U:\a`, false) || SetDriveOffline(`U:\a`, false) || DriveDisconnected(`U:\`) || changes.Load() != 2 {
		t.Errorf("clear: disconnected %v, changes %d, want false, 2", DriveDisconnected(`U:\`), changes.Load())
	}
}

// A marked network drive is disconnected; remembered disconnected drives
// get marked. Other drives stay as they are.
func TestMarkOffline(t *testing.T) {
	clearMarks(t)
	SetDriveOffline(`U:\`, true)
	SetDriveOffline(`C:\`, true) // not a network drive: no effect
	drives := mergeRemembered([]Drive{
		{Root: `C:\`, Type: DriveFixed, Ready: true, Total: 9},
		{Root: `N:\`, Label: "Private", Type: DriveNetwork, Ready: true, Total: 9},
		{Root: `U:\`, Label: "config", Type: DriveNetwork, Ready: true, Total: 9},
	}, []remembered{{"M:", `\10.21.3.1\Public`}, {"U:", `\ha\config`}})
	got := markOffline(drives)
	want := map[string]bool{`C:\`: false, `M:\`: true, `N:\`: false, `U:\`: true}
	for _, d := range got {
		if d.Disconnected != want[d.Root] {
			t.Errorf("%s disconnected %v, want %v", d.Root, d.Disconnected, want[d.Root])
		}
		if d.Disconnected && (d.Ready || d.Total != 0 || d.TypeName() != "Disconnected Network Drive") {
			t.Errorf("%s: %+v", d.Root, d)
		}
	}
	if !DriveDisconnected(`M:\`) {
		t.Error("the remembered disconnected drive is not marked")
	}
}

// A successful reconnect clears the mark and notifies, also unmarked.
func TestReconnectNotifies(t *testing.T) {
	changes := clearMarks(t)
	f := &fakeConn{down: map[string]bool{"M:": true, "U:": true}}
	f.install(t)
	SetDriveOffline(`U:\`, true)
	changes.Store(0)
	Reconnect(`U:\x`)
	Reconnect(`M:\x`)
	if DriveDisconnected(`U:\`) || changes.Load() != 2 {
		t.Errorf("disconnected %v, changes %d; want false, 2", DriveDisconnected(`U:\`), changes.Load())
	}
}

func TestIsNetworkErrorReconnect(t *testing.T) {
	if !IsNetworkError(&ReconnectError{Drive: "M:", Err: errors.New("x")}) || IsNetworkError(errors.New("x")) || IsNetworkError(nil) {
		t.Error("IsNetworkError")
	}
}

// Servers and shares get marks of their own, case-insensitive; a share
// connected again also clears its server. Only the roots read as
// disconnected, and drive letters are not affected.
func TestRemoteMarks(t *testing.T) {
	changes := clearMarks(t)
	if !SetDriveOffline(`\\HA\Config\sub`, true) || SetDriveOffline(`\\ha\config`, true) || changes.Load() != 1 {
		t.Fatalf("share mark: changes %d, want 1", changes.Load())
	}
	if !SetDriveOffline(`\\ha`, true) || changes.Load() != 2 {
		t.Fatalf("server mark: changes %d, want 2", changes.Load())
	}
	for p, want := range map[string]bool{
		`\\ha`: true, `\\HA\`: true, `\\ha\config`: true, `\\ha\CONFIG\`: true,
		`\\ha\config\sub`: false, `\\ha\other`: false, `\\other`: false, `U:\`: false, "": false,
	} {
		if got := RemoteDisconnected(p); got != want {
			t.Errorf("RemoteDisconnected(%q) = %v, want %v", p, got, want)
		}
	}
	if DriveDisconnected(`\\ha\config`) {
		t.Error("DriveDisconnected for a share")
	}
	if !SetDriveOffline(`\\ha\config\sub`, false) || RemoteDisconnected(`\\ha`) || RemoteDisconnected(`\\ha\config`) || changes.Load() != 3 {
		t.Errorf("clear: server %v, share %v, changes %d; want false, false, 3",
			RemoteDisconnected(`\\ha`), RemoteDisconnected(`\\ha\config`), changes.Load())
	}
	// Clearing the server alone keeps its shares.
	SetDriveOffline(`\\ha\config`, true)
	SetDriveOffline(`\\ha`, true)
	if !SetDriveOffline(`\\ha`, false) || !RemoteDisconnected(`\\ha\config`) {
		t.Error("clearing the server cleared its share")
	}
}

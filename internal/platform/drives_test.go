package platform

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeDrives answers drive queries; those of the roots in hang wait.
type fakeDrives struct {
	mu       sync.Mutex
	hang     map[string]chan struct{}
	asked    map[string]int
	running  map[string]int
	most     int // concurrent queries of one drive
	label    string
	notified atomic.Int32
}

func newFakeDrives() (*fakeDrives, *driveQueries) {
	f := &fakeDrives{hang: map[string]chan struct{}{}, asked: map[string]int{}, running: map[string]int{}, label: "Disk"}
	q := newDriveQueries(f.query, func() { f.notified.Add(1) })
	q.wait, q.delay = 60*time.Millisecond, time.Millisecond
	return f, q
}

func (f *fakeDrives) query(d Drive) Drive {
	f.mu.Lock()
	f.asked[d.Root]++
	f.running[d.Root]++
	f.most = max(f.most, f.running[d.Root])
	ch, label := f.hang[d.Root], f.label
	f.mu.Unlock()
	if ch != nil {
		<-ch
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.running[d.Root]--
	d.Ready, d.Label, d.Total = true, label, 9
	return d
}

func (f *fakeDrives) set(root string, ch chan struct{}, label string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.hang[root], f.label = ch, label
}

func (f *fakeDrives) count(root string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.asked[root]
}

func someDrives() []Drive {
	return []Drive{{Root: `C:\`, Type: DriveFixed}, {Root: `R:\`, Type: DriveFixed}, {Root: `S:\`, Type: DriveNetwork}}
}

// waitNotified waits until n late answers were notified.
func (f *fakeDrives) waitNotified(t *testing.T, n int32) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); f.notified.Load() < n; {
		if time.Now().After(end) {
			t.Fatalf("%d notifications; want %d", f.notified.Load(), n)
		}
		time.Sleep(time.Millisecond)
	}
}

// A hanging drive is pending after the wait, with its last label; the
// others are there. While it hangs nobody waits for it, and it is not asked
// again. Its late answer is notified once and taken over without asking.
func TestDriveHangs(t *testing.T) {
	f, q := newFakeDrives()
	if ds := q.all(someDrives()); len(ds) != 3 || !ds[1].Ready || ds[1].Pending || ds[1].Root != `R:\` {
		t.Fatalf("before: %+v", ds)
	}
	gate := make(chan struct{})
	f.set(`R:\`, gate, "New")
	ds := q.all(someDrives())
	if !ds[0].Ready || ds[0].Label != "New" || !ds[2].Ready || ds[0].Pending || ds[2].Pending {
		t.Errorf("others: %+v", ds)
	}
	if r := ds[1]; !r.Pending || r.Ready || r.Total != 0 || r.Root != `R:\` || r.Type != DriveFixed || r.DisplayName() != "Disk (R:)" || r.TypeName() != "Not responding" {
		t.Errorf("hanging: %+v", r)
	}
	// Known to hang: nobody waits for it any more.
	q.wait = time.Hour
	q.calls[`R:\`].start = time.Now().Add(-2 * time.Hour)
	start := time.Now()
	if ds := q.all(someDrives()); !ds[1].Pending || !ds[0].Ready || time.Since(start) > time.Minute {
		t.Errorf("again: %+v after %v", ds, time.Since(start))
	}
	if n := f.count(`R:\`); n != 2 {
		t.Errorf("asked %d times; want 2", n)
	}
	close(gate)
	f.waitNotified(t, 1)
	if ds := q.all(someDrives()); ds[1].Pending || ds[1].Label != "New" || f.count(`R:\`) != 2 {
		t.Errorf("late answer: %+v, asked %d times", ds[1], f.count(`R:\`))
	}
	// Later it is asked as before.
	q.grace = 0
	if ds := q.all(someDrives()); ds[1].Pending || f.count(`R:\`) != 3 {
		t.Errorf("after: %+v, asked %d times", ds[1], f.count(`R:\`))
	}
	time.Sleep(20 * time.Millisecond)
	if n := f.notified.Load(); n != 1 {
		t.Errorf("%d notifications", n)
	}
}

// The drives are asked side by side: several slow ones cost one wait.
func TestDrivesSideBySide(t *testing.T) {
	f, q := newFakeDrives()
	q.wait = 500 * time.Millisecond
	gate := make(chan struct{})
	defer close(gate)
	for _, r := range []string{`C:\`, `R:\`, `S:\`} {
		f.set(r, gate, "Disk")
	}
	start := time.Now()
	for _, d := range q.all(someDrives()) {
		if !d.Pending {
			t.Errorf("%+v", d)
		}
	}
	if d := time.Since(start); d > 1200*time.Millisecond {
		t.Errorf("took %v", d)
	}
}

// Two callers at once share a query, but none takes an answer asked for
// before its own call: the drive may have changed.
func TestDrivesConcurrent(t *testing.T) {
	f, q := newFakeDrives()
	q.wait = time.Hour
	gate := make(chan struct{})
	f.set(`R:\`, gate, "Old")
	first, second := make(chan []Drive, 1), make(chan []Drive, 1)
	go func() { first <- q.all(someDrives()) }()
	for f.count(`R:\`) == 0 {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(20 * time.Millisecond) // the clock moves on
	go func() { second <- q.all(someDrives()) }()
	for f.count(`C:\`) < 2 { // the second asks
		time.Sleep(time.Millisecond)
	}
	f.set(`R:\`, nil, "New")
	close(gate)
	if d := (<-first)[1]; d.Pending || d.Label != "Old" {
		t.Errorf("first: %+v", d)
	}
	if d := (<-second)[1]; d.Pending || d.Label != "New" {
		t.Errorf("second: %+v", d)
	}
	if f.most != 1 || f.notified.Load() != 0 {
		t.Errorf("%d queries of one drive at once, %d notifications", f.most, f.notified.Load())
	}
	if len(q.calls) != 0 {
		t.Errorf("%d calls kept", len(q.calls))
	}
}

// A drive that did not answer is not taken for disconnected, unless it is
// marked so; a remembered one has its name.
func TestPendingNotDisconnected(t *testing.T) {
	clearMarks(t)
	SetDriveOffline(`U:\`, true)
	got := markOffline(mergeRemembered([]Drive{
		{Root: `N:\`, Type: DriveNetwork, Pending: true},
		{Root: `U:\`, Type: DriveNetwork, Pending: true},
	}, []remembered{{"N:", `\\srv\Private`}, {"U:", `\\ha\config`}}))
	if n := got[0]; n.Disconnected || n.TypeName() != "Not responding" || n.DisplayName() != `Private (\\srv) (N:)` || DriveDisconnected(`N:\`) {
		t.Errorf("not marked: %+v", n)
	}
	if u := got[1]; !u.Disconnected || u.TypeName() != "Disconnected Network Drive" {
		t.Errorf("marked: %+v", u)
	}
}

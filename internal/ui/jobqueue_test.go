package ui

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/ui/theme"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// heldFS holds every copy until open is closed.
type heldFS struct {
	local.FS
	open chan struct{}
}

func (f *heldFS) CopyFile(ctx context.Context, src, dst string, ow bool, pr func(int64, int64)) error {
	select {
	case <-f.open:
	case <-ctx.Done():
		return ctx.Err()
	}
	return f.FS.CopyFile(ctx, src, dst, ow, pr)
}

// queueDriver shows the Queue tab of a running copy with three copies
// waiting behind it on its lane.
func queueDriver(t *testing.T) (*jobViewDriver, []int) {
	root := t.TempDir()
	dst := filepath.Join(root, "b")
	os.Mkdir(dst, 0o755)
	fsys := &heldFS{open: make(chan struct{})}
	q := job.New(job.Config{
		FS:     fsys,
		Volume: func(string) (platform.Volume, error) { return platform.Volume{ID: "v", Kind: platform.VolumeSSD}, nil },
	})
	t.Cleanup(func() {
		close(fsys.open)
		q.Close(5 * time.Second)
	})
	var ids []int
	for k := range 4 {
		f := filepath.Join(root, string(rune('0'+k))+".txt")
		os.WriteFile(f, []byte("x"), 0o644)
		ids = append(ids, q.Add(job.Spec{Kind: job.Copy, Sources: []string{f}, Dest: dst}))
		deadline := time.Now().Add(5 * time.Second)
		for {
			i := jobInfo(q, ids[k])
			if (k == 0 && i.State == job.Running) || (k > 0 && i.Queued == k) {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("job %d: %+v", k, i)
			}
			time.Sleep(2 * time.Millisecond)
		}
	}
	d := &jobViewDriver{t: t, q: q, id: ids[0], th: theme.New("")}
	d.v.tab = tabQueue
	d.frame()
	return d, ids[1:]
}

func jobInfo(q *job.Queue, id int) job.Info {
	for _, i := range q.Snapshot() {
		if i.ID == id {
			return i
		}
	}
	return job.Info{}
}

// order returns the waiting jobs by their place.
func (d *jobViewDriver) order() []int {
	var ids []int
	for _, i := range queued(d.q.Snapshot(), jobInfo(d.q, d.id)) {
		ids = append(ids, i.ID)
	}
	return ids
}

// queueRow returns the geometry of the Queue tab and the top of row k.
func (d *jobViewDriver) queueRow(k int) (queueGeometry, float32) {
	m := unit.Metric{PxPerDp: 1, PxPerSp: 1}
	rh := m.Dp(d.th.RowHeight)
	g := queueGeometry{w: jobViewW, rowH: 3*rh + rh/2, btn: rh, m: m.Dp(8),
		bar: m.Dp(material.List(d.th.Theme, &d.v.list).Width()), grip: m.Dp(12)}
	return g, float32(m.Dp(d.th.BarHeight) + g.m + k*g.rowH)
}

// drag presses at row from on its grip (or at x if not 0), moves by dy
// and releases.
func (d *jobViewDriver) drag(from int, x, dy float32) {
	g, y := d.queueRow(from)
	y += 10
	if x == 0 {
		x = float32(g.m + g.grip/2)
	}
	d.router.Queue(
		pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(x, y)},
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(x, y)},
		pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(x, y+dy)},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: f32.Pt(x, y+dy)},
	)
	d.frame()
}

// moveBtn clicks ↑ (down false) or ↓ of row k.
func (d *jobViewDriver) moveBtn(k int, down bool) {
	b := 0
	if down {
		b = 1
	}
	d.rowBtn(k, b)
}

// rowBtn clicks button b (↑, ↓, ▶, ×) of row k.
func (d *jobViewDriver) rowBtn(k, b int) {
	g, y := d.queueRow(k)
	p := g.btnAt(b)
	d.click(f32.Pt(float32(p.X+g.btn/2), y+float32(p.Y+g.btn/2)))
}

func TestJobViewQueueReorder(t *testing.T) {
	d, ids := queueDriver(t)
	a, b, c := ids[0], ids[1], ids[2]
	check := func(step string, want ...int) {
		t.Helper()
		d.frame()
		if got := d.order(); !slices.Equal(got, want) {
			t.Fatalf("%s: order %v, want %v", step, got, want)
		}
	}
	check("start", a, b, c)

	d.drag(0, 0, 2) // below the threshold
	check("small drag", a, b, c)

	_, top := d.queueRow(0)
	_, next := d.queueRow(1)
	d.drag(0, 200, next-top) // on the text, not the grip
	check("drag on the text", a, b, c)
	d.drag(0, 0, next-top) // by the grip onto the second row
	check("drag", b, a, c)

	d.moveBtn(0, true) // ↓ on the first
	check("down", a, b, c)
	d.moveBtn(0, false) // ↑ on the first does nothing
	check("up on the first", a, b, c)
	d.moveBtn(2, false) // ↑ on the last
	check("up", a, c, b)
	d.moveBtn(2, true) // ↓ on the last does nothing
	check("down on the last", a, c, b)
	if d.v.dragID != 0 || d.v.dragging {
		t.Fatalf("still dragging %d", d.v.dragID)
	}
}

func TestMoveQueuedList(t *testing.T) {
	l := []job.Info{{ID: 1}, {ID: 2}, {ID: 3}}
	ids := func(l []job.Info) (r []int) {
		for _, i := range l {
			r = append(r, i.ID)
		}
		return r
	}
	if got := ids(moveQueued(slices.Clone(l), 1, 3)); !slices.Equal(got, []int{2, 3, 1}) {
		t.Fatalf("%v", got)
	}
	if got := ids(moveQueued(slices.Clone(l), 3, 2)); !slices.Equal(got, []int{1, 3, 2}) {
		t.Fatalf("%v", got)
	}
	if got := ids(moveQueued(slices.Clone(l), 3, 9)); !slices.Equal(got, []int{1, 2, 3}) {
		t.Fatalf("%v", got)
	}
}

func TestJobViewQueueStartAndCancel(t *testing.T) {
	d, ids := queueDriver(t)
	a, b, c := ids[0], ids[1], ids[2]
	d.rowBtn(1, 2) // ▶ on b
	if !slices.Equal(d.v.started, []int{b}) {
		t.Fatalf("started %v", d.v.started)
	}
	if i := jobInfo(d.q, b); i.Lane != "" || i.Queued != 0 {
		t.Fatalf("started job %+v", i)
	}
	d.frame()
	if got := d.order(); !slices.Equal(got, []int{a, c}) {
		t.Fatalf("order %v", got)
	}
	d.rowBtn(0, 3) // × on a
	deadline := time.Now().Add(5 * time.Second)
	for jobInfo(d.q, a).State != job.Cancelled {
		if time.Now().After(deadline) {
			t.Fatalf("not cancelled: %+v", jobInfo(d.q, a))
		}
		time.Sleep(2 * time.Millisecond)
	}
	d.frame()
	if got := d.order(); !slices.Equal(got, []int{c}) {
		t.Fatalf("order %v", got)
	}
}

func TestShowJobNow(t *testing.T) {
	d, ids := queueDriver(t)
	u := &Window{}
	u.jobs.q = d.q
	u.jw.open = []*jobWindow{{job: d.id, lane: "v"}}
	var opened []int
	u.onShowJob = func(id int, auto bool) {
		if auto {
			t.Errorf("job %d opened as automatic", id)
		}
		opened = append(opened, id)
	}
	// Waiting behind the shown job: showJob opens nothing, showJobNow does.
	u.showJob(jobInfo(d.q, ids[0]), false)
	u.showJobNow(ids[0])
	u.showJobNow(999)
	if !slices.Equal(opened, []int{ids[0]}) {
		t.Fatalf("opened %v", opened)
	}
}

package ui

import (
	"errors"
	"fmt"
	"image"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/ui/theme"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// drawnText is a text of a frame and where it was drawn.
type drawnText struct {
	text string
	at   image.Rectangle
}

// jobDrawer draws job windows of made up jobs.
type jobDrawer struct {
	q  *job.Queue
	th *theme.Theme
}

func newJobDrawer(t *testing.T) *jobDrawer {
	q := job.New(job.Config{})
	t.Cleanup(func() { q.Close(5 * time.Second) })
	return &jobDrawer{q: q, th: theme.New("")}
}

// at is the time the windows are drawn at; the jobs began 31 s before.
var jobDrawnAt = time.Unix(131, 0)

func (d *jobDrawer) gtx(ops *op.Ops, r *input.Router) layout.Context {
	return layout.Context{
		Ops:         ops,
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(jobViewW, jobViewH)),
		Now:         jobDrawnAt,
		Source:      r.Source(),
	}
}

// draw returns the texts of the page tab of a window on job i.
func (d *jobDrawer) draw(tab int, i job.Info, queue ...job.Info) []drawnText {
	var (
		ops op.Ops
		r   input.Router
	)
	v := &jobView{tab: tab, shownEnd: i.ID}
	for range 2 {
		ops.Reset()
		v.Layout(d.gtx(&ops, &r), d.th, d.q, i, queue)
		r.Frame(&ops)
	}
	var out []drawnText
	for _, n := range r.AppendSemantics(nil) {
		if n.Desc.Label != "" {
			out = append(out, drawnText{n.Desc.Label, n.Desc.Bounds})
		}
	}
	return out
}

// jobCase is a made up job, the page to draw and the jobs behind it.
type jobCase struct {
	name  string
	tab   int
	i     job.Info
	queue []job.Info
}

func jobCases() []jobCase {
	var cs []jobCase
	one := []string{`C:\a\x.txt`}
	run := func(s job.Spec) job.Info {
		return job.Info{ID: 1, Spec: s, State: job.Running, Running: time.Unix(100, 0), Files: 40, FilesDone: 3,
			Bytes: 1000, BytesDone: 400, Rate: 10, Current: `C:\a\cur.bin`, CurrentSize: 100, CurrentDone: 50}
	}
	add := func(name string, tab int, i job.Info, queue ...job.Info) {
		cs = append(cs, jobCase{name, tab, i, queue})
	}
	var specs []job.Spec
	for k := job.Copy; k <= job.Grant; k++ {
		if k != job.Link {
			specs = append(specs, job.Spec{Kind: k, Sources: one, Dest: `D:\b`})
		}
	}
	for l := job.LinkShortcut; l <= job.LinkJunction; l++ {
		specs = append(specs, job.Spec{Kind: job.Link, LinkType: l, Sources: one, Dest: `D:\b`})
	}
	for _, s := range specs {
		name := fmt.Sprintf("kind %d.%d", s.Kind, s.LinkType)
		add(name, tabProgress, run(s))
		add(name+" queued", tabQueue, run(s), job.Info{ID: 2, Spec: s, State: job.Waiting})
	}
	state := func(name string, f func(i *job.Info)) {
		i := run(job.Spec{Kind: job.Copy, Sources: one, Dest: `D:\b`})
		f(&i)
		add(name, tabProgress, i)
	}
	state("elevated", func(i *job.Info) { i.Elevated = true })
	state("one file", func(i *job.Info) { i.Files, i.FilesDone = 1, 0 })
	state("counting", func(i *job.Info) { i.Scanning = true })
	state("counting, one file", func(i *job.Info) { i.Scanning, i.Files, i.FilesDone = true, 1, 0 })
	state("paused", func(i *job.Info) { i.State, i.Paused = job.Paused, true })
	state("cancelling", func(i *job.Info) { i.Cancelling = true })
	state("queued", func(i *job.Info) { i.State, i.Running = job.Waiting, time.Time{} })
	state("queued on a lane", func(i *job.Info) { i.State, i.Running, i.Lane = job.Waiting, time.Time{}, "v" })
	state("drive busy", func(i *job.Info) { i.DriveBusy = true })
	state("system busy", func(i *job.Info) { i.SystemBusy = true })
	state("question", func(i *job.Info) {
		i.Failure = &job.Failure{CanRetry: true, Error: job.Error{Path: `C:\a`, Err: fs.ErrPermission}}
	})
	end := func(s job.State, errs ...job.Error) func(i *job.Info) {
		return func(i *job.Info) { i.State, i.Ended, i.Errors = s, time.Unix(110, 0), errs }
	}
	bad := job.Error{Path: `C:\a`, Err: errors.New("why")}
	state("done", end(job.Done))
	state("cancelled", end(job.Cancelled))
	state("done, 1 error", end(job.Done, bad))
	state("done, 2 errors", end(job.Done, bad, bad))
	state("cancelled, 1 error", end(job.Cancelled, bad))
	state("cancelled, 2 errors", end(job.Cancelled, bad, bad))

	redo := &job.Item{Src: "x"}
	notes := run(job.Spec{Kind: job.Copy, Sources: one})
	end(job.Done, job.Error{Path: `C:\1`, Err: fs.ErrPermission, Redo: redo}, job.Error{Path: `C:\2`, Err: fs.ErrPermission, Redo: redo, Asked: true},
		job.Error{Path: `C:\3`, Err: fs.ErrPermission}, job.Error{Path: `C:\4`, Err: fs.ErrPermission, Asked: true})(&notes)
	add("errors", tabErrors, notes)

	two := []string{`C:\a\x`, `C:\a\y`}
	bin := []string{`C:\$Recycle.Bin\$R1`, `C:\$Recycle.Bin\$R2`}
	for _, s := range []job.Spec{
		{Kind: job.Copy, Sources: two, Dest: `D:\b`}, {Kind: job.Delete, Sources: bin[:1], Bin: true}, {Kind: job.Delete, Sources: bin, Bin: true},
	} {
		add(fmt.Sprintf("%d sources, bin %v", len(s.Sources), s.Bin), tabQueue, run(s),
			job.Info{ID: 2, Spec: s, State: job.Waiting}, job.Info{ID: 3, Spec: s, State: job.Waiting, Paused: true})
		add(fmt.Sprintf("%d sources, bin %v, progress", len(s.Sources), s.Bin), tabProgress, run(s))
	}
	add("no queue", tabQueue, run(job.Spec{Kind: job.Copy, Sources: one}))
	return cs
}

// jobTexts returns the texts of all job windows, of the status bar and of
// the question about aborting, in the language used now.
func jobTexts(t *testing.T) []asked {
	var out []asked
	d := newJobDrawer(t)
	for _, c := range jobCases() {
		var lines []string
		for _, s := range d.draw(c.tab, c.i, c.queue...) {
			lines = append(lines, s.text)
		}
		out = append(out, asked{name: c.name, def: -1, dlg: widget.Dialog{Title: jobTitle(c.i), Text: strings.Join(lines, "\n")}})
	}
	busy := job.Info{State: job.Running, Bytes: 3 << 20, BytesDone: 1 << 20, Rate: 1.5 * (1 << 20)}
	bad := job.Info{State: job.Done, Errors: []job.Error{{Path: "x"}}}
	for _, snap := range [][]job.Info{{busy}, {busy, busy}, {bad}, {busy, busy, bad, bad}} {
		out = append(out, asked{name: "status bar", def: -1, dlg: widget.Dialog{Title: summarize(snap)}})
	}
	j := newJobsDriver(t, 2)
	j.run("Jobs ABORT")
	if !j.u.dlg.IsOpen() {
		t.Fatal("no question")
	}
	out = append(out, asked{name: "abort", def: j.u.dlg.Selected(), dlg: widget.Dialog{Title: j.u.dlg.Title, Text: j.u.dlg.Text, Buttons: j.u.dlg.Buttons}})
	return out
}

// TestJobTextsEnglish: the texts of the job windows, the queue and the
// status bar.
func TestJobTextsEnglish(t *testing.T) { checkGolden(t, "jobs-en.txt", jobTexts(t)) }

// TestJobTextsGerman: the same in German.
func TestJobTextsGerman(t *testing.T) {
	useLanguage(t, "de")
	checkGolden(t, "jobs-de.txt", jobTexts(t))
}

// TestJobTextsTranslated: every text of the job windows and the status bar
// is translated, except names, sizes and the reason of a foreign error.
func TestJobTextsTranslated(t *testing.T) {
	useLanguage(t, i18n.PseudoTag)
	foreign := []string{"", "– DuxNav", "· 33 % · 1.5 MB/s", "· 33 % · 3.0 MB/s", "· 33 % · 3.0 MB/s ·", ":", "why", "why ()",
		"cur.bin", `C:\a\x.txt`, `D:\b`, `C:\a`, `C:\1`, `C:\2`, `C:\3`, `C:\4`, "50 B / 100 B", "10 B/s"}
	for _, a := range jobTexts(t) {
		for _, s := range append([]string{a.dlg.Title}, append(strings.Split(a.dlg.Text, "\n"), a.dlg.Buttons...)...) {
			if u := untranslated(s); !slices.Contains(foreign, u) {
				t.Errorf("%s: %q of %q is not translated", a.name, u, s)
			}
		}
	}
}

// TestJobTextsFit: in German and in the longer pseudo language no text of a
// job window is cut off, and no two overlap at the default width.
func TestJobTextsFit(t *testing.T) {
	for _, tag := range []string{"", "de", i18n.PseudoTag} {
		if tag != "" {
			useLanguage(t, tag)
		}
		d := newJobDrawer(t)
		var (
			ops op.Ops
			r   input.Router
		)
		gtx := d.gtx(&ops, &r)
		for _, c := range jobCases() {
			if c.i.Failure != nil {
				continue // the question lies over the page
			}
			texts := d.draw(c.tab, c.i, c.queue...)
			for k, a := range texts {
				// The bounds are those inside the padding.
				if w := d.th.TextWidth(gtx, a.text) - 2*gtx.Dp(d.th.Pad); w > a.at.Dx() {
					t.Errorf("%q, %s: %q needs %d, has %d", tag, c.name, a.text, w, a.at.Dx())
				}
				for _, b := range texts[:k] {
					if a.at.Overlaps(b.at) {
						// Only the values on the graph share a place, one left and one right.
						if strings.HasSuffix(a.text, " B/s") && c.i.Rate > 0 && a.at.Min.Y-b.at.Min.Y == gtx.Dp(20) {
							continue
						}
						t.Errorf("%q, %s: %q %v overlaps %q %v", tag, c.name, a.text, a.at, b.text, b.at)
					}
				}
			}
		}
	}
}

// TestJobButtonsLanguage: with an error to retry the buttons do in German
// what they do in English.
func TestJobButtonsLanguage(t *testing.T) {
	useLanguage(t, "de")
	q, id := newBlockedJob(t)
	d := &jobViewDriver{t: t, q: q, id: id, th: theme.New("")}
	d.state(job.Running)
	d.frame()
	d.frame()
	find := func(label string) image.Rectangle {
		t.Helper()
		for _, n := range d.router.AppendSemantics(nil) {
			if n.Desc.Label == label {
				return n.Desc.Bounds
			}
		}
		t.Fatalf("no text %q", label)
		return image.Rectangle{}
	}
	click := func(label string) {
		t.Helper()
		b := find(label)
		d.click(f32.Pt(float32(b.Min.X+b.Max.X)/2, float32(b.Min.Y+b.Max.Y)/2))
	}
	click("Pause")
	d.state(job.Paused)
	d.frame()
	click("Fortsetzen")
	d.state(job.Running)
	d.frame()
	click("Warteschlange (0)")
	if d.v.tab != tabQueue {
		t.Error("the Queue page did not open")
	}
	click("Fortschritt")
	d.frame()
	click("Abbrechen")
	d.state(job.Cancelled)

	d = failedJobView(t, 1, false)
	d.finished()
	d.frame()
	d.frame()
	click("Fehlgeschlagene wiederholen")
	if !d.v.retry {
		t.Error("Retry failed did nothing")
	}
	click("Schließen")
	if !d.v.closed {
		t.Error("Close did nothing")
	}
}

// TestJobsLanguageChange: the status bar, the window titles and the
// completions change with the language at once, without a job doing anything;
// the log stays English.
func TestJobsLanguageChange(t *testing.T) {
	d := newJobsDriver(t, 2)
	u := d.u
	u.jobsChanged()
	if s := u.jobs.summary; !strings.HasPrefix(s, "2 jobs") {
		t.Fatalf("summary %q", s)
	}
	b := captureLog(t)
	dlog.SetLevel(dlog.Debug)
	d.speak("de")
	if s := u.jobs.summary; !strings.HasPrefix(s, "2 Jobs") {
		t.Errorf("German summary %q", s)
	}
	i := jobInfo(u.jobs.q, d.ids[0])
	if s := jobTitle(i); s != "(0 %) In den Papierkorb – DuxNav" {
		t.Errorf("title %q", s)
	}
	cs := u.jobCandidates("Jobs ID=", "")
	if len(cs) != 2 || cs[0].Text != fmt.Sprint(d.ids[0])+" " || !strings.Contains(cs[0].Label, ": (0 %) In den Papierkorb ") {
		t.Errorf("completions %+v", cs)
	}
	b.take()
	id := d.add()
	logJobButton("PAUSE", id)
	if s := b.take(); !strings.Contains(s, fmt.Sprintf("job %d: Recycle, 1 sources", id)) || !strings.Contains(s, fmt.Sprintf("Jobs PAUSE ID=%d", id)) {
		t.Errorf("log:\n%s", s)
	}
	d.speak("en")
	if s := u.jobs.summary; !strings.HasPrefix(s, "3 jobs") && !strings.HasPrefix(s, "2 jobs") {
		t.Errorf("English summary %q", s)
	}
	// Without a queue there is nothing to say, and none is started.
	n := newDriver(t)
	n.u.Open(t.TempDir())
	n.settle()
	n.speak("de")
	if n.u.jobs.q != nil || n.u.jobs.summary != "" {
		t.Errorf("without jobs: queue %v, summary %q", n.u.jobs.q != nil, n.u.jobs.summary)
	}
}

// TestJobButtonsStay: with large letters the buttons grow with their texts,
// and Pause and Resume take the same room. Before, texts were cut off.
func TestJobButtonsStay(t *testing.T) {
	useLanguage(t, "de")
	d := newJobDrawer(t)
	d.th.SetTextSize(18)
	at := map[string]image.Rectangle{}
	for _, c := range jobCases() {
		if c.name == "kind 0.0" || c.name == "paused" {
			for _, s := range d.draw(tabProgress, c.i) {
				at[s.text] = s.at
			}
		}
	}
	pause, resume, abort := at["Pause"], at["Fortsetzen"], at["Abbrechen"]
	// The bounds have a pixel more where a letter leans out.
	if d := resume.Dx() - pause.Dx(); pause.Empty() || resume.Min != pause.Min || d < 0 || d > 1 {
		t.Errorf("Pause at %v, Resume at %v", pause, resume)
	}
	// The last button ends at the margin, however wide it is.
	if right := jobViewW - 8 - int(d.th.Pad); abort.Dx() <= 90-2*int(d.th.Pad) || abort.Max.X < right || abort.Max.X > right+1 {
		t.Errorf("Abort at %v, want it to end at %d", abort, right)
	}
	if resume.Dx() <= 90-2*int(d.th.Pad) || resume.Overlaps(abort) || resume.Overlaps(at["Überspringen"]) {
		t.Errorf("Skip at %v, Resume at %v, Abort at %v", at["Überspringen"], resume, abort)
	}
}

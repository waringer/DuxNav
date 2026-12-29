package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/testtemp"
)

// A job that moved, renamed or deleted many entries: tab, history and
// search hits follow the one they are concerned by.
func TestJobDoneManyEntries(t *testing.T) {
	const n = 30
	root := searchRoot(t) // a.txt, sub\b.txt, c.go
	outside := t.TempDir()
	other := func(k int) string { return filepath.Join(root, fmt.Sprint("other", k)) }
	d := searchDriver(t, root)
	d.useQueue(&fakeRecycle{})
	sub := filepath.Join(root, "sub")

	for _, tc := range []struct {
		op   job.UndoOp
		to   string // where sub goes, "": deleted
		tab  string
		hits []string
	}{
		{job.UndoMove, filepath.Join(outside, "sub"), filepath.Join(outside, "sub"), []string{"a.txt"}},
		{job.UndoRename, filepath.Join(root, "sub2"), filepath.Join(root, "sub2"), []string{"a.txt", "b.txt"}},
		{0, "", root, []string{"a.txt"}},
	} {
		if err := os.MkdirAll(sub, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(sub, "b.txt"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		// The search is shown, a hidden tab stands in sub and one was there.
		d.u.Open(root)
		d.settle()
		in := d.u.ws.AddTab(0, sub, -1, false)
		was := d.u.ws.AddTab(1, sub, -1, true)
		d.settle()
		was.Navigate(outside)
		d.settle()
		l := searchHere(t, d, "Search *.txt")
		hitsAre(d, l, "a.txt", "b.txt")

		i := job.Info{ID: 1, State: job.Done, Touched: []string{root}}
		add := func(from, to string) {
			if tc.to == "" {
				i.Spec.Kind = job.Delete
				i.Spec.Sources = append(i.Spec.Sources, from)
			} else {
				i.Undo = append(i.Undo, job.UndoStep{Op: tc.op, From: from, To: to})
			}
		}
		for k := range n {
			if k == n/2 {
				add(sub, tc.to)
			}
			add(other(k), filepath.Join(filepath.Dir(tc.to), fmt.Sprint("moved", k)))
		}
		var err error
		if tc.to == "" {
			err = testtemp.RemoveAll(sub)
		} else {
			err = testtemp.Rename(sub, tc.to)
		}
		if err != nil {
			t.Fatal(err)
		}
		d.u.jobDone(i)

		hitsAre(d, l, tc.hits...)
		back, _ := was.History()
		if want := map[bool]string{true: sub, false: tc.to}[tc.to == ""]; !slices.Contains(back, want) {
			t.Errorf("%v: history %q, want %q", tc.op, back, want)
		}
		d.u.ws.SelectTab(0, slices.Index(d.u.ws.Panes[0].Tabs, in))
		d.waitFor("tab in "+tc.tab, func() bool { return in.Path == tc.tab && !in.Loading })
		if tc.to != "" {
			if err := testtemp.RemoveAll(tc.to); err != nil {
				t.Logf("left: %v", err) // still watched; the next case uses other names
			}
		}
	}
}

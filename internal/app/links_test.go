package app

import (
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/vfs"
)

// TestListerLinkCount checks when the number of hard links of a row is
// asked for, how answers are kept and that a new load starts afresh.
func TestListerLinkCount(t *testing.T) {
	l := newMemLister([]vfs.Entry{
		{Name: "a.txt"},
		{Name: "dir", Attr: vfs.AttrDir},
		{Name: "link", Attr: vfs.AttrLink},
		{Name: "cloud.txt", Attr: vfs.AttrOffline},
	})
	waitView(t, l)
	row := func(name string) int {
		for i := range l.Len() {
			if l.Entry(i).Name == name {
				return i
			}
		}
		t.Fatalf("no row %q", name)
		return -1
	}
	a := row("a.txt")
	now := time.Now()
	if n, ok, ask := l.LinkCount(a, now); n != 0 || ok || !ask {
		t.Fatalf("first: %d %v %v, want an ask", n, ok, ask)
	}
	if _, _, ask := l.LinkCount(a, now.Add(time.Second)); ask {
		t.Fatal("asked again while the first ask runs")
	}
	gen := l.LoadGen()
	if l.LinkNames(a) != nil {
		t.Fatal("names before the answer")
	}
	if !l.SetLinkCount(gen, "a.txt", 3, []string{`C:\x\b.txt`, `C:\y\c.txt`}) {
		t.Fatal("new count not reported as change")
	}
	if l.SetLinkCount(gen, "a.txt", 3, []string{`C:\x\b.txt`}) {
		t.Fatal("same count reported as change")
	}
	// The names follow the latest answer even with the same count.
	if got := l.LinkNames(a); len(got) != 1 || got[0] != `C:\x\b.txt` {
		t.Fatalf("names %v", got)
	}
	if n, ok, ask := l.LinkCount(a, now.Add(2*time.Second)); n != 3 || !ok || ask {
		t.Fatalf("known: %d %v %v", n, ok, ask)
	}
	// After LinkTTL it is asked again; the old number stays meanwhile.
	if n, ok, ask := l.LinkCount(a, now.Add(LinkTTL)); n != 3 || !ok || !ask {
		t.Fatalf("stale: %d %v %v", n, ok, ask)
	}
	for _, name := range []string{"dir", "link", "cloud.txt"} {
		if _, _, ask := l.LinkCount(row(name), now); ask || l.LinkCountable(row(name)) {
			t.Fatalf("%s is asked for", name)
		}
	}
	// An answer for an earlier load is dropped; a new load starts afresh.
	l.gen++
	if l.SetLinkCount(gen, "a.txt", 5, nil) {
		t.Fatal("answer of an earlier load taken")
	}
	if n, ok, ask := l.LinkCount(a, now.Add(3*time.Second)); n != 0 || ok || !ask {
		t.Fatalf("after a new load: %d %v %v", n, ok, ask)
	}
	if l.LinkNames(a) != nil {
		t.Fatal("names of an earlier load")
	}
}

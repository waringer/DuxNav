package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/testtemp"
)

// seqDriver starts a window with a toolbar of one button "Seq" running
// lines, on a folder with a.txt and the folder sub; it returns the folder.
func seqDriver(t *testing.T, lines ...string) (*uiDriver, string) {
	t.Helper()
	cmd, _ := json.Marshal(lines)
	d := toolbarDriver(t, `{"version": 1, "toolbars": [{"buttons": [{"text": "Seq", "command": `+string(cmd)+`}]}]}`, "a.txt")
	if d.u.dlg.IsOpen() {
		t.Fatalf("dialog %q: %s", d.u.dlg.Title, d.u.dlg.Text)
	}
	d.useQueue(&fakeRecycle{})
	root := d.u.lister().Path
	mkdir(t, filepath.Join(root, "sub"))
	d.run("Go REFRESH")
	return d, root
}

// A single command line is written as a string, several as a list.
func TestCmdLinesJSON(t *testing.T) {
	for _, c := range []struct {
		lines cmdLines
		json  string
	}{{cmdLines{"Go UP"}, `"Go UP"`}, {cmdLines{"Go UP", "Go BACK"}, `["Go UP","Go BACK"]`}} {
		b, err := json.Marshal(c.lines)
		if err != nil || string(b) != c.json {
			t.Fatalf("%q: %s, %v", c.lines, b, err)
		}
		var back cmdLines
		if err := json.Unmarshal(b, &back); err != nil || !slices.Equal(back, c.lines) {
			t.Fatalf("%s: %q, %v", b, back, err)
		}
	}
}

// The lines of a button run one after the other, each on the lister active
// at its turn: Tab NEW, then Go in the new tab.
func TestSequenceTarget(t *testing.T) {
	d, root := seqDriver(t, "Tab NEW", "Go PATH={source}\\sub")
	d.click(d.toolPoint("Seq"))
	d.settle()
	p := d.u.ws.Panes[d.u.ws.Active]
	if len(p.Tabs) != 2 || p.Current != 1 {
		t.Fatalf("tabs %d, current %d", len(p.Tabs), p.Current)
	}
	if !app.SamePath(p.Tabs[1].Path, filepath.Join(root, "sub")) || !app.SamePath(p.Tabs[0].Path, root) {
		t.Fatalf("tabs in %q and %q", p.Tabs[0].Path, p.Tabs[1].Path)
	}
	if len(d.u.seqs) != 0 {
		t.Fatal("sequence not ended")
	}
}

// An error ends the sequence with a dialog, also one found in the
// background: the next line waits for it.
func TestSequenceError(t *testing.T) {
	for _, first := range []string{"Foo", "Copy TO=no\\such"} {
		d, root := seqDriver(t, "Go REFRESH", "CreateFolder NAME=x")
		d.u.runLines(d.gtx(), seqKey{}, cmdLines{first, "CreateFolder NAME=x"})
		d.waitFor("dialog", d.tq().IsOpen)
		d.settle()
		if !d.tq().IsOpen() || d.tq().Title != "Command failed" || !strings.HasPrefix(d.tq().Text, first+"\n") {
			t.Fatalf("%s: dialog %q open %v: %s", first, d.tq().Title, d.tq().IsOpen(), d.tq().Text)
		}
		if exists(filepath.Join(root, "x")) || len(d.u.seqs) != 0 {
			t.Fatalf("%s: the sequence went on", first)
		}
	}
}

// A line with nothing to do ends the sequence silently; the button is
// greyed by its first line.
func TestSequenceDisabled(t *testing.T) {
	d, root := seqDriver(t, "Undo", "CreateFolder NAME=x")
	if !d.greyed("Seq") {
		t.Fatal("not greyed by Undo")
	}
	d.u.runLines(d.gtx(), seqKey{}, cmdLines{"Undo", "CreateFolder NAME=x"})
	d.settle()
	if d.u.dlg.IsOpen() || exists(filepath.Join(root, "x")) || len(d.u.seqs) != 0 {
		t.Fatalf("dialog %v %q, x %v", d.u.dlg.IsOpen(), d.u.dlg.Text, exists(filepath.Join(root, "x")))
	}
}

// A prompt in a later line asks at its turn; the line after it runs once
// it is answered. Esc ends the sequence.
func TestSequencePrompt(t *testing.T) {
	d, root := seqDriver(t, "Go PATH={source}\\sub", "CreateFolder NAME={prompt:Name}", "CreateFolder NAME=after")
	sub := filepath.Join(root, "sub")
	d.click(d.toolPoint("Seq"))
	// The prompt asks once sub is loaded: the line creates its folder there.
	d.waitFor("prompt", func() bool { return d.tv().promptBar.Open })
	d.settleFocus()
	d.answerPrompt("Name", "", "p")
	// The folder is there before the sequence has the end of its job.
	d.waitFor("sequence done", func() bool { return len(d.u.seqs) == 0 })
	if !isDir(filepath.Join(sub, "after")) || !isDir(filepath.Join(sub, "p")) || d.u.dlg.IsOpen() {
		t.Fatalf("after %v, p %v, dialog %q", isDir(filepath.Join(sub, "after")), isDir(filepath.Join(sub, "p")), d.u.dlg.Text)
	}

	if err := testtemp.Remove(filepath.Join(sub, "after")); err != nil {
		t.Fatal(err)
	}
	d.run("Go UP")
	d.click(d.toolPoint("Seq"))
	d.waitFor("prompt", func() bool { return d.tv().promptBar.Open })
	d.settleFocus()
	d.key(key.NameEscape, 0)
	d.settleFocus()
	d.settle()
	if d.tv().promptBar.Open || d.u.dlg.IsOpen() || exists(filepath.Join(sub, "after")) {
		t.Fatalf("prompt open %v, dialog %q, after %v", d.tv().promptBar.Open, d.u.dlg.Text, exists(filepath.Join(sub, "after")))
	}
	if len(d.u.seqs) != 0 || d.greyed("Seq") {
		t.Fatalf("cancelled sequence still runs: %d, greyed %v", len(d.u.seqs), d.greyed("Seq"))
	}
}

// conflictSeq starts a sequence whose first line copies a.txt into sub,
// where a.txt exists: the job waits in the conflict question.
func conflictSeq(t *testing.T) (*uiDriver, string) {
	t.Helper()
	d, root := seqDriver(t, "Copy TO={source}\\sub", "CreateFolder NAME=x", "Go REFRESH")
	if err := os.WriteFile(filepath.Join(root, "sub", "a.txt"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	d.run("Select PATTERN=a.txt")
	d.click(d.toolPoint("Seq"))
	d.waitFor("conflict question", func() bool { return d.tq().IsOpen() && d.tq().Title == "File already exists" })
	d.settle()
	if exists(filepath.Join(root, "x")) {
		t.Fatal("the next line did not wait for the job")
	}
	if !d.greyed("Seq") {
		t.Fatal("the button is not greyed while its sequence runs")
	}
	return d, root
}

// The next line waits for the jobs of a line; a skipped conflict is no
// error: the sequence goes on.
func TestSequenceWaitsForJob(t *testing.T) {
	d, root := conflictSeq(t)
	d.frame()
	d.key(key.NameReturn, 0) // Skip
	d.waitFor("x", func() bool { return isDir(filepath.Join(root, "x")) })
	d.waitFor("sequence ended", func() bool { return len(d.u.seqs) == 0 })
	d.settle()
	if d.greyed("Seq") {
		t.Fatal("still greyed")
	}
}

// A cancelled job ends the sequence silently.
func TestSequenceJobCancelled(t *testing.T) {
	d, root := conflictSeq(t)
	d.u.jobs.q.Cancel(d.u.jobs.q.LastID())
	d.waitFor("sequence ended", func() bool { return len(d.u.seqs) == 0 })
	d.settle()
	if exists(filepath.Join(root, "x")) || d.tq().IsOpen() {
		t.Fatalf("x %v, dialog %q", exists(filepath.Join(root, "x")), d.tq().Text)
	}
}

// A job with errors ends the sequence silently, also with the error skipped
// in its question; the job window shows it.
func TestSequenceJobError(t *testing.T) {
	d, root := seqDriver(t, "Delete", "CreateFolder NAME=x")
	d.useQueue(&fakeRecycle{bin: filepath.Join(root, "no", "bin")}) // the move into it fails
	d.run("Select PATTERN=a.txt")
	d.click(d.toolPoint("Seq"))
	d.waitFor("error question", func() bool { return d.tq().IsOpen() && strings.HasPrefix(d.tq().Title, "Cannot ") })
	d.u.jobs.q.Answer(d.u.jobs.q.LastID(), job.SkipError)
	d.waitFor("sequence ended", func() bool { return len(d.u.seqs) == 0 })
	d.settle()
	if exists(filepath.Join(root, "x")) {
		t.Fatal("the sequence went on after a failed job")
	}
}

// A line that opens a dialog waits for it and for the job from it; closing
// it without a job ends the sequence silently.
func TestSequenceDialog(t *testing.T) {
	d, root := seqDriver(t, "CreateFolder", "Tab NEW")
	p := d.u.ws.Panes[d.u.ws.Active]
	d.click(d.toolPoint("Seq"))
	d.settleFocus()
	if !d.u.dlg.IsOpen() || d.u.dlg.Title != "New folders" {
		t.Fatalf("dialog %q open %v", d.u.dlg.Title, d.u.dlg.IsOpen())
	}
	d.settle()
	if len(p.Tabs) != 1 {
		t.Fatal("the next line did not wait for the dialog")
	}
	d.typeText("y")
	d.key(key.NameReturn, 0)
	d.waitFor("new tab", func() bool { return len(p.Tabs) == 2 })
	d.settle()
	if !isDir(filepath.Join(root, "y")) || len(d.u.seqs) != 0 {
		t.Fatalf("y %v, sequences %d", isDir(filepath.Join(root, "y")), len(d.u.seqs))
	}

	d.run("Tab CLOSE")
	d.click(d.toolPoint("Seq"))
	d.settleFocus()
	d.key(key.NameEscape, 0)
	d.settleFocus()
	d.settle()
	if d.u.dlg.IsOpen() || len(p.Tabs) != 1 || len(d.u.seqs) != 0 {
		t.Fatalf("dialog %v, tabs %d, sequences %d", d.u.dlg.IsOpen(), len(p.Tabs), len(d.u.seqs))
	}
}

// Other buttons work while a sequence runs; each sequence greys only its
// own button.
func TestSequenceParallel(t *testing.T) {
	d, root := seqDriver(t, "Go REFRESH")
	d.u.setToolbars([]toolbarDef{{Buttons: []toolButton{
		{Text: "A", Command: cmdLines{"Copy TO={source}\\sub", "CreateFolder NAME=x"}},
		{Text: "B", Command: cmdLines{"CreateFolder NAME=b", "Go REFRESH"}},
	}}})
	if err := os.WriteFile(filepath.Join(root, "sub", "a.txt"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	d.run("Select PATTERN=a.txt")
	d.click(d.toolPoint("A"))
	d.waitFor("conflict question", func() bool { return d.tq().IsOpen() && d.tq().Title == "File already exists" })
	d.settle()
	// The question blocks its tab (U3d): B runs in a second tab on the folder.
	d.key("T", key.ModShortcut) // Tab DUPLICATE
	d.settle()
	if !d.greyed("A") || d.greyed("B") {
		t.Fatalf("greyed A %v, B %v", d.greyed("A"), d.greyed("B"))
	}
	d.u.runLines(d.gtx(), seqKey{bar: 0, button: 1}, cmdLines{"CreateFolder NAME=b", "Go REFRESH"})
	d.waitFor("b", func() bool { return isDir(filepath.Join(root, "b")) })
	if exists(filepath.Join(root, "x")) {
		t.Fatal("A went on")
	}
	d.key("Q", key.ModShortcut|key.ModShift) // Tab QUESTION: back to it
	d.settleFocus()
	d.key(key.NameReturn, 0) // Skip
	d.waitFor("x", func() bool { return isDir(filepath.Join(root, "x")) })
}

package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
)

// answerPrompt checks that the prompt bar asks label with text and answers
// it with s (typed over the selected text; "" keeps it).
func (d *uiDriver) answerPrompt(label, text, s string) {
	d.t.Helper()
	tv := d.tv()
	if !tv.promptBar.Open || d.u.prompt == nil || d.u.prompt.label != label {
		var got string
		if d.u.prompt != nil {
			got = d.u.prompt.label
		}
		d.t.Fatalf("prompt %q: bar open %v, asking %q", label, tv.promptBar.Open, got)
	}
	if got := tv.promptBar.Text(); got != text {
		d.t.Fatalf("prompt %q: text %q, want %q", label, got, text)
	}
	if s != "" {
		d.key("A", key.ModShortcut)
		d.typeText(s)
	}
	d.key(key.NameReturn, 0)
	d.settleFocus()
}

// TestPromptCreateFolder: a {prompt:…} asks in the prompt bar instead of
// the command bar; the answer runs the line, the focus returns to the list.
func TestPromptCreateFolder(t *testing.T) {
	d, _ := dualFileDriver(t, "a.txt")
	l := d.u.lister()
	tv := d.tv()
	d.runBar("CreateFolder NAME={prompt:Folder name}")
	if tv.cmdBar.Open {
		t.Fatalf("the command bar stayed open beside the prompt: %q, hint %q", tv.cmdBar.Text(), tv.cmdBar.Hint)
	}
	d.answerPrompt("Folder name", "", "new")
	d.waitFor("new created", func() bool { return exists(l.Join("new")) })
	if tv.promptBar.Open || d.u.prompt != nil || !tv.listFocused || d.u.dlg.IsOpen() {
		t.Fatalf("after success: bar open %v, prompt %v, list focused %v", tv.promptBar.Open, d.u.prompt, tv.listFocused)
	}
}

// TestPromptSequence: the prompts of a line ask one after the other, a
// default has its placeholders replaced, a label asked once counts for
// every prompt with it.
func TestPromptSequence(t *testing.T) {
	d, root := newDirDriver(t, "p")
	if err := os.MkdirAll(filepath.Join(root, "p", "p", "p"), 0o755); err != nil {
		t.Fatal(err)
	}
	l := d.u.lister()
	d.settleFocus()

	d.runBar(`Go {prompt:Parent|{source}}\{prompt:Child}`)
	d.answerPrompt("Parent", root, "")
	d.answerPrompt("Child", "", "p")
	d.settle()
	if want := filepath.Join(root, "p"); !app.SamePath(l.Path, want) {
		t.Fatalf("two prompts: %q, want %q", l.Path, want)
	}

	// {source} is root\p now.
	d.runBar(`Go {source}\{prompt:Name}\{prompt:Name}`)
	d.answerPrompt("Name", "", "p")
	d.settle()
	if d.tv().promptBar.Open {
		t.Fatalf("the same label asked again: %q", d.u.prompt.label)
	}
	if want := filepath.Join(root, "p", "p", "p"); !app.SamePath(l.Path, want) {
		t.Fatalf("same label twice: %q, want %q", l.Path, want)
	}
}

// TestPromptErrors: an error after the answer shows below the input, which
// stays for a new answer; Esc drops the line silently.
func TestPromptErrors(t *testing.T) {
	d, dest := dualFileDriver(t, "a.txt")
	l := d.u.lister()
	tv := d.tv()

	d.runBar("Set VIEW={prompt:View}")
	d.answerPrompt("View", "", "foo")
	if !tv.promptBar.Open || !strings.Contains(tv.promptBar.Hint, "is not one of") {
		t.Fatalf("bad answer: bar open %v, hint %q", tv.promptBar.Open, tv.promptBar.Hint)
	}
	d.answerPrompt("View", "foo", "list")
	if l.View != app.ViewList || tv.promptBar.Open {
		t.Fatalf("second answer: view %v, bar open %v", l.View, tv.promptBar.Open)
	}

	// An error from the background check of TO.
	l.Click(l.IndexOf("a.txt"), false, false)
	d.runBar(`Copy TO={dest}\{prompt:Sub}\`) // a folder: \ at the end
	d.answerPrompt("Sub", "", "s")
	d.waitFor("hint", func() bool { return tv.promptBar.Hint != "" })
	if !tv.promptBar.Open || !strings.Contains(tv.promptBar.Hint, "not found") {
		t.Fatalf("missing folder: bar open %v, hint %q", tv.promptBar.Open, tv.promptBar.Hint)
	}
	if err := os.Mkdir(filepath.Join(dest, "s"), 0o755); err != nil {
		t.Fatal(err)
	}
	d.answerPrompt("Sub", "s", "s")
	d.waitFor("copied", func() bool { return exists(filepath.Join(dest, "s", "a.txt")) })

	// Esc drops the line: nothing runs, no dialog, the list has the focus.
	d.runBar("CreateFolder NAME={prompt:Folder name}")
	d.typeText("never")
	d.key(key.NameEscape, 0)
	d.settleFocus()
	d.settle()
	if tv.promptBar.Open || d.u.prompt != nil || d.u.dlg.IsOpen() || !tv.listFocused || exists(l.Join("never")) {
		t.Fatalf("Esc: bar open %v, prompt %v, dialog %v, list focused %v", tv.promptBar.Open, d.u.prompt, d.u.dlg.IsOpen(), tv.listFocused)
	}
}

// TestPromptNotDisabled: a menu item with a prompt is never greyed out.
func TestPromptNotDisabled(t *testing.T) {
	d := newFileDriver(t, "a.txt")
	if d.u.commandDisabled(cmdTarget{p: d.u.pane(0)}, "Set VIEW={prompt:View}") {
		t.Fatal("a line with a prompt is disabled")
	}
}

package ui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"gioui.org/io/key"
)

// savedCtxMenu waits for the saver and returns contextmenu.json as written.
func savedCtxMenu(t *testing.T, u *Window) map[string]json.RawMessage {
	t.Helper()
	u.ctxMenuSaver.wait()
	data, err := os.ReadFile(ctxMenuPath(t))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("%v: %s", err, data)
	}
	return m
}

// ctxSaveDriver is a ctxMenuDriver whose writes end before the folder goes.
func ctxSaveDriver(t *testing.T, data string) *uiDriver {
	t.Helper()
	d := ctxMenuDriver(t, data, "a.txt")
	t.Cleanup(d.u.ctxMenuSaver.wait)
	return d
}

// TestCtxMenuSaveKeeps: contextmenu.json is written with the reference to
// its schema; an entry that cannot be decoded and an unknown field stay as
// written, the others come from their definitions.
func TestCtxMenuSaveKeeps(t *testing.T) {
	d := ctxSaveDriver(t, `{"version": 1, "future": {"x": 1}, "entries": [
		{"text": "Good", "match": ["*.txt"], "folders": true, "command": "Go UP"},
		{"text": "Odd", "colour": 1},
		{"separator": true}
	]}`)
	u := d.u
	if ownTexts(u) != "Good,separator" {
		t.Fatalf("read: %q", ownTexts(u))
	}
	u.ctxMenuState.entries[0].def.Text = "Better"
	u.ctxMenuChanged()
	m := savedCtxMenu(t, u)
	if string(m["$schema"]) != `"./schemas/contextmenu.schema.json"` || string(m["version"]) != "1" {
		t.Fatalf("$schema %s, version %s", m["$schema"], m["version"])
	}
	if got := compactJSON(t, m["future"]); got != `{"x":1}` {
		t.Fatalf("future %s", got)
	}
	var es []json.RawMessage
	if err := json.Unmarshal(m["entries"], &es); err != nil || len(es) != 3 {
		t.Fatalf("entries %s: %v", m["entries"], err)
	}
	want := []string{
		`{"text":"Better","command":"Go UP","match":["*.txt"],"folders":true}`,
		`{"text":"Odd","colour":1}`,
		`{"separator":true}`,
	}
	for i, w := range want {
		if got := compactJSON(t, es[i]); got != w {
			t.Errorf("entry %d: %s, want %s", i, got, w)
		}
	}
	if ownTexts(u) != "Better,separator" {
		t.Fatalf("menus: %q", ownTexts(u))
	}
}

// TestCtxMenuOwnWrite: reading back an older own write changes nothing;
// the file written is valid by its schema.
func TestCtxMenuOwnWrite(t *testing.T) {
	d := ctxSaveDriver(t, `{"version": 1, "entries": [{"text": "A", "command": "Go UP"}]}`)
	u := d.u
	u.ctxMenuState.entries[0].def.Text = "A1"
	u.ctxMenuChanged()
	u.ctxMenuSaver.wait()
	older, err := os.ReadFile(ctxMenuPath(t))
	if err != nil {
		t.Fatal(err)
	}
	if err := validate(t, compileSchema(t, contextMenuSchema()), string(older)); err != nil {
		t.Fatalf("written file: %v", err)
	}
	u.ctxMenuState.entries[0].def.Text = "B"
	u.ctxMenuChanged()
	u.ctxMenuSaver.wait()
	reloadCtxMenuFile(t, u, string(older))
	if ownTexts(u) != "B" || u.ctxMenuState.entries[0].def.Text != "B" {
		t.Fatalf("after the older own write: %q", ownTexts(u))
	}
	reloadCtxMenuFile(t, u, `{"version": 1, "entries": [{"text": "C", "command": "Go UP"}]}`)
	if ownTexts(u) != "C" {
		t.Fatalf("after a change from outside: %q", ownTexts(u))
	}
}

// TestCtxMenuUnreadableNoWrite: a contextmenu.json that cannot be read is
// never written over.
func TestCtxMenuUnreadableNoWrite(t *testing.T) {
	const broken = `{"version": 1, "entries": [`
	d := ctxSaveDriver(t, broken)
	u := d.u
	if u.ctxMenuState.readErr == nil {
		t.Fatal("readable")
	}
	u.ctxMenuChanged()
	u.ctxMenuSaver.wait()
	data, err := os.ReadFile(ctxMenuPath(t))
	if err != nil || !bytes.Equal(data, []byte(broken)) {
		t.Fatalf("file %q: %v", data, err)
	}
}

// TestCtxMenuSeqKeyIndex: the sequence of an own entry is keyed by its
// place in the file, entries left out counted.
func TestCtxMenuSeqKeyIndex(t *testing.T) {
	d := ctxMenuDriver(t, `{"version": 1, "entries": [
		{"text": "Bad", "colour": 1},
		{"text": "Seq", "command": ["CreateFolder NAME={prompt:Name}", "Go UP"]}
	]}`, "a.txt")
	if d.u.dlg.IsOpen() { // the entry left out
		d.key(key.NameEscape, 0)
		d.settleFocus()
	}
	d.ctxMenuOn("a.txt")
	clickMenuItem(d, "Seq")
	d.settleFocus() // the sequence waits for the prompt
	if !d.tv().promptBar.Open {
		t.Fatal("no prompt")
	}
	var keys []string
	for _, s := range d.u.seqs {
		keys = append(keys, fmt.Sprintf("%+v", s.key))
	}
	if !d.u.seqRunning(seqKey{bar: ctxMenuBar, button: 1}) {
		t.Fatalf("sequences %q", keys)
	}
}

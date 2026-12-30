package ui

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/ui/theme"
)

// TestMessagesKeepBackslash: messages show paths, command lines and other
// values as they were given, not escaped as in Go source.
func TestMessagesKeepBackslash(t *testing.T) {
	line := `Go PATH=C:\a`
	conflict := func(page int) string {
		u := &Window{th: theme.New("")}
		u.keyPanel.page, u.keyPanel.mode = page, keyConflict
		u.keyPanel.cand, u.keyPanel.candLine = keyCombo{name: key.NameF8}, line
		return u.keyPanelHints()[0].text
	}
	capture := func(page int) string {
		u := &Window{th: theme.New("")}
		u.keyPanel.page, u.keyPanel.mode = page, keyCapture
		u.keyPanel.target.line = line
		return u.keyPanelHints()[0].text
	}
	msg := func(err error) string {
		if err == nil {
			return "no error"
		}
		return err.Error()
	}
	_, clash := applyKeymap(nil, map[string]*string{`Ctrl+\`: nil, `ctrl+\`: nil}, "list", nil)
	keys := keymapState{errs: map[string]map[string]error{"list": clash, "mouse": {`Row a\b`: errRunNeedsPath}}}
	_, option := settingItems(settingDef{path: "x"}, []string{`C:\x`}, `C:\a`)
	_, field := settingItems(settingDef{path: "x", field: true, fieldHint: errors.New("a folder")}, nil, `C:\a`)
	_, click := parseClick("Row", `a\b`)
	_, unknownKey := parseKey(`a\b`)
	_, _, bars := parseToolbars([]json.RawMessage{json.RawMessage(`{"name": "a\\b", "buttons": [{}]}`)})
	match := []string{`re:\d(`}

	replace := newRenameStep(stepReplace)
	replace.texts[0], replace.texts[1], replace.flags[0] = `\d+`, `$0\`, true
	insert := newRenameStep(stepInsert)
	insert.texts[charText] = `a\b`
	trim := newRenameStep(stepTrim)
	trim.texts[trimChars] = `\`
	summary := func(s renameStep) string {
		text, _ := s.summary()
		return text
	}

	for _, c := range []struct{ name, got, want string }{
		{"key conflict", conflict(pageKeys), `"` + line + `"`},
		{"click conflict", conflict(pageMouse), `"` + line + `"`},
		{"key capture", capture(pageKeys), `"` + line + `"`},
		{"click capture", capture(pageMouse), `"` + line + `"`},
		{"same key", msg(clash[`Ctrl+\`]), `the same key as "ctrl+\"`},
		{"keymap problems", strings.Join(keys.problems(), "\n"), `list "Ctrl+\": `},
		{"mouse problems", strings.Join(keys.problems(), "\n"), `mouse "Row" "a\b": `},
		{"unknown key", msg(unknownKey), `"a\b"`},
		{"unknown click", msg(click), `"a\b"`},
		{"setting", msg(option), `"C:\a" is not one of "C:\x"`},
		{"setting field", msg(field), `"C:\a": a folder`},
		{"toolbar", strings.Join(bars, "\n"), `toolbar "a\b", button 1`},
		{"icon", msg(checkIcon(`C:\a\b`)), `icon "C:\a\b" is neither`},
		{"match", msg(checkCtxMenuEntry(&ctxMenuEntry{toolButton: toolButton{Text: "x", Command: cmdLines{"Undo"}}, Match: &match})), `match: "re:\d("`},
		{"preset", msg(checkPresets([]viewPreset{{Name: `a\b`, View: `c\d`}})), `preset "a\b": unknown view "c\d"`},
		{"replace step", summary(replace), `"\d+" → "$0\"  (regex`},
		{"insert step", summary(insert), `"a\b" at 0`},
		{"trim step", summary(trim), `also "\"`},
	} {
		if !strings.Contains(c.got, c.want) {
			t.Errorf("%s: %s, want %s", c.name, c.got, c.want)
		}
	}
}

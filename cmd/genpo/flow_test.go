package main

import (
	"bytes"
	"go/ast"
	"go/token"
	"strings"
	"testing"
)

const samplePath = modulePath + "/cmd/genpo/testdata/sample"

// loadSample follows the strings of testdata/sample.
func loadSample(t *testing.T) *result {
	t.Helper()
	p, err := load(".", "./testdata/sample")
	if err != nil {
		t.Fatal(err)
	}
	r, err := follow(p, []sink{{samplePath, "Show", 0}}, []sink{{samplePath, "Command.Name", whole}})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// TestSample checks each string of testdata/sample against what it says of
// itself.
func TestSample(t *testing.T) {
	r := loadSample(t)
	shown, errs := map[token.Pos]bool{}, map[token.Pos]bool{}
	for _, s := range r.shown.texts() {
		shown[s.pos] = true
		if !strings.HasPrefix(s.text, "yes") {
			t.Errorf("%s: %q is among the texts", r.line(s.pos), s.text)
		}
	}
	for _, s := range r.errs.texts() {
		errs[s.pos] = true
		if !strings.HasPrefix(s.text, "err") {
			t.Errorf("%s: %q is among the errors", r.line(s.pos), s.text)
		}
	}
	pieces := map[token.Pos]bool{}
	for s := range r.flow.pieces {
		pieces[s.pos] = true
	}
	n := 0
	for _, f := range r.prog.pkgs[0].files {
		folded := map[ast.Node]bool{} // the parts of a constant after the first
		ast.Inspect(f, func(x ast.Node) bool {
			if b, ok := x.(*ast.BinaryExpr); ok && r.prog.pkgs[0].info.Types[b].Value != nil {
				folded[b.Y] = true
			}
			l, ok := x.(*ast.BasicLit)
			if !ok || l.Kind != token.STRING || folded[l] {
				return true
			}
			pos, text := l.Pos(), strings.Trim(l.Value, `"`)
			if text == "yes named constant" || text == "err constant note" {
				pos = r.declared(text)
				if r.line(pos) != r.line(l.Pos()) {
					t.Errorf("%q is at %s, want %s", text, r.line(pos), r.line(l.Pos()))
				}
			}
			word, _, _ := strings.Cut(text, " ")
			want, piece := strings.CutSuffix(word, "+")
			switch want {
			case "yes":
				if !shown[pos] {
					t.Errorf("%s: %q is missing", r.line(pos), text)
				}
			case "err":
				if !errs[pos] {
					t.Errorf("%s: %q is missing among the errors", r.line(pos), text)
				}
			default:
				return true
			}
			n++
			if pieces[pos] != piece {
				t.Errorf("%s: %q: put together = %v", r.line(pos), text, pieces[pos])
			}
			return true
		})
	}
	if n < 45 {
		t.Errorf("only %d strings checked", n)
	}
}

// declared is where the constant with this text is declared.
func (r *result) declared(text string) token.Pos {
	for n := range r.shown {
		if s, ok := n.(site); ok && s.text == text {
			return s.pos
		}
	}
	for n := range r.errs {
		if s, ok := n.(site); ok && s.text == text {
			return s.pos
		}
	}
	return token.NoPos
}

func TestIsText(t *testing.T) {
	for s, want := range map[string]bool{
		"Copy": true, "Find/Replace": true, "Copy to…": true, "%d items": true, "See settings.json": true, "Größe": true,
		"": false, "…": false, "%d%%": false, "%[2]s: %-5.1f": false, "settings.json": false,
		`C:\Users`: false, "themes/": false, "/s": false, "https://example.com/a": false, "::{20D04FE0}": false,
	} {
		if got := isText(s); got != want {
			t.Errorf("isText(%q) = %v", s, got)
		}
	}
}

func TestUnknownSink(t *testing.T) {
	r := loadSample(t)
	for _, s := range []sink{{samplePath, "Gone", 0}, {samplePath, "Show", 1}, {samplePath, "Show", firstResult}, {samplePath, "Command.Gone", whole}} {
		if _, err := r.prog.node(s); err == nil {
			t.Errorf("%v is found", s)
		}
	}
}

func TestReport(t *testing.T) {
	r := loadSample(t)
	var b bytes.Buffer
	r.write(&b)
	for _, want := range []string{
		"| I1m | cmd/genpo/testdata/sample/sample.go |",
		`    + cmd/genpo/testdata/sample/sample.go:`,
		"\"yes literal\"\n",
		"\"err new\"\n",
	} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("the report lacks %q", want)
		}
	}
	var again bytes.Buffer
	loadSample(t).write(&again)
	if !bytes.Equal(b.Bytes(), again.Bytes()) {
		t.Error("two reports of the same source differ")
	}

	b.Reset()
	if !r.why(&b, "yes result") || !strings.Contains(b.String(), "→ result 0 of one (") {
		t.Errorf("why: %s", b.String())
	}
	if r.why(&b, "no unused") {
		t.Error("why finds a text that is not shown")
	}
}

func TestStageOf(t *testing.T) {
	for file, want := range map[string]string{
		"internal/ui/menus.go":           "I1b",
		"internal/ui/language.go":        "I1b",
		"internal/ui/widget/menu.go":     "I1d1",
		"internal/ui/presets.go":         "I1d2",
		"internal/ui/toolbarctx.go":      "I1d2",
		"internal/ui/mouse.go":           "I1j1",
		"internal/ui/toolbardefault.go":  "I1e",
		"internal/app/group.go":          "I1f1",
		"internal/app/search.go":         "I1k2",
		"internal/ui/jobwindow_view.go":  "I1h",
		"internal/ui/setpanel_defs.go":   "I1i1",
		"internal/ui/setpanel.go":        "I1i2",
		"internal/ui/renamepanel.go":     "I1k1",
		"internal/ui/viewer.go":          "I1l2",
		"internal/ui/toolpanel.go":       "I1j2",
		"internal/platform/netdrive.go":  "I1m",
		"internal/ui/updateinstall.go":   "I1l1",
		"internal/ui/commands_files.go":  "I1g2",
		"internal/ui/commands_filter.go": "I1k2",
	} {
		if got := stageOf(file); got != want {
			t.Errorf("%s: %s, want %s", file, got, want)
		}
	}
}

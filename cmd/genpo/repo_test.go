package main

import (
	"go/ast"
	"go/token"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// labelKeys are fields that hold a text of the window, whatever the type.
var labelKeys = map[string]bool{
	"Label": true, "Title": true, "Text": true, "Tip": true, "Buttons": true,
	"Option": true, "Note": true, "label": true, "help": true, "warning": true, "labels": true,
}

// loadRepo reads DuxNav once for all tests.
var loadRepo = sync.OnceValues(func() (*result, error) { return analyzeRepo(".") })

// TestRepo fails if a text of DuxNav is fixed or not translated. Most
// mistakes go away with: go run ./cmd/genpo -update
func TestRepo(t *testing.T) {
	r, err := loadRepo()
	if err != nil {
		t.Fatal(err)
	}
	found, err := r.repoFindings(r.prog.root)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range found {
		t.Error(f)
	}
}

// TestNoLabelMissed compares the texts followed through the source of
// DuxNav with a plain search of its syntax: a literal given to a field with
// a name such as Label must be among them.
func TestNoLabelMissed(t *testing.T) {
	r, err := loadRepo()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[token.Pos]bool{}
	for _, s := range r.shown.texts() {
		seen[s.pos] = true
	}
	for _, m := range r.msgs {
		for _, p := range m.places {
			seen[p] = true
		}
	}
	n := 0
	var literal func(e ast.Expr)
	literal = func(e ast.Expr) {
		switch e := e.(type) {
		case *ast.CompositeLit:
			for _, x := range e.Elts {
				literal(x)
			}
		case *ast.CallExpr: // i18n.T("Label"), i18n.C("context", "Label")
			if n := len(e.Args); n > 0 {
				literal(e.Args[n-1])
			}
		case *ast.BasicLit:
			s, err := strconv.Unquote(e.Value)
			if e.Kind != token.STRING || err != nil || !isText(s) {
				return
			}
			n++
			if !seen[e.Pos()] {
				t.Errorf("%s: %q is not among the texts", r.line(e.Pos()), s)
			}
		}
	}
	for _, pkg := range r.prog.pkgs {
		if !strings.HasPrefix(pkg.types.Path(), modulePath+"/internal/ui") {
			continue
		}
		for _, f := range pkg.files {
			ast.Inspect(f, func(x ast.Node) bool {
				if kv, ok := x.(*ast.KeyValueExpr); ok {
					if id, ok := kv.Key.(*ast.Ident); ok && labelKeys[id.Name] {
						literal(kv.Value)
					}
				}
				return true
			})
		}
	}
	if n < 300 {
		t.Errorf("only %d labels found by their fields", n)
	}
	t.Logf("%d labels", n)
}

// TestDrawing looks for some widgets, among them ones DuxNav does not use.
func TestDrawing(t *testing.T) {
	r, err := loadRepo()
	if err != nil {
		t.Fatal(err)
	}
	const pkg = "gioui.org/widget/material"
	got, err := r.prog.drawing(pkg)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []sink{{pkg, "Label", 2}, {pkg, "Body1", 1}, {pkg, "Button", 2}, {pkg, "RadioButton", 3}, {pkg, "LabelStyle.Text", whole}, {pkg, "EditorStyle.Hint", whole}} {
		if !slices.Contains(got, s) {
			t.Errorf("%v is missing", s)
		}
	}
	for _, s := range got {
		if s.name == "RadioButton" && s.param == 2 || s.name == "RadioButtonStyle.Key" {
			t.Errorf("%v is the key of a button, not a text", s)
		}
	}
}

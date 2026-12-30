package main

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"path"
	"slices"
	"strings"
	"unicode"

	"github.com/waringer/DuxNav/internal/i18n"
)

// message is a text to translate with all the places it is used in.
type message struct {
	messageKey
	places []token.Pos // in the order of the files
	format bool        // it has placeholders, or could have
}

// messageKey tells messages apart, as in package i18n.
type messageKey struct{ ctx, text, plural string }

// finding is a mistake, in the source or a file with translations.
type finding struct {
	pos  token.Pos // in the source, else NoPos
	file string
	line int
	text string
}

func (f finding) String() string { return fmt.Sprintf("%s:%d: %s", f.file, f.line, f.text) }

// report notes a mistake in the source.
func (r *result) report(pos token.Pos, format string, args ...any) {
	r.found = append(r.found, finding{pos, r.file(pos), r.prog.fset.Position(pos).Line, fmt.Sprintf(format, args...)})
}

// has says whether the package of path is a part of p.
func (p *program) has(path string) bool {
	return slices.ContainsFunc(p.pkgs, func(s *srcPkg) bool { return s.types.Path() == path })
}

// i18nTexts are the only files of package i18n that have texts to translate.
var i18nTexts = []string{"errtexts.go", "number.go"}

// collector finds the messages of a program.
type collector struct {
	*result
	byKey   map[messageKey]*message
	formats trace // what arrives at the formats of Tf and N
	// handled are the expressions that are not a message of their own, or
	// a function that is called.
	handled map[ast.Expr]bool
}

// collect finds the messages and the mistakes in how they are used.
func (r *result) collect(formats trace) {
	c := &collector{r, map[messageKey]*message{}, formats, map[ast.Expr]bool{}}
	for _, pkg := range r.prog.pkgs {
		r.flow.pkg = pkg
		for _, f := range pkg.files {
			if pkg.types.Path() == i18nPath && !slices.Contains(i18nTexts, path.Base(r.file(f.Pos()))) {
				continue
			}
			ast.Inspect(f, c.visit)
		}
	}
	for _, m := range c.byKey {
		slices.SortFunc(m.places, r.byPlace)
		r.msgs = append(r.msgs, m)
	}
	slices.SortFunc(r.msgs, func(a, b *message) int {
		return cmp.Or(r.byPlace(a.places[0], b.places[0]), cmp.Compare(a.text, b.text))
	})

	// gettext knows a text and its context only once.
	first := map[[2]string]*message{}
	for _, m := range r.msgs {
		k := [2]string{m.ctx, m.text}
		if o := first[k]; o == nil {
			first[k] = m
		} else {
			r.report(m.places[0], "%q has other plural forms at %s", m.text, r.line(o.places[0]))
		}
	}
}

// byPlace orders by the names of the files, then by the place in them.
func (r *result) byPlace(a, b token.Pos) int {
	return cmp.Or(cmp.Compare(r.file(a), r.file(b)), cmp.Compare(a, b))
}

func (c *collector) add(pos token.Pos, k messageKey, format bool) {
	if k.ctx == "" && !strings.ContainsFunc(verb.ReplaceAllString(k.text, ""), unicode.IsLetter) {
		return // "%s: %v" is the same in all languages
	}
	m := c.byKey[k]
	if m == nil {
		m = &message{messageKey: k}
		c.byKey[k] = m
	}
	m.places = append(m.places, pos)
	m.format = m.format || format
}

func (c *collector) visit(n ast.Node) bool {
	info := c.flow.pkg.info
	switch n := n.(type) {
	case *ast.GenDecl:
		return n.Tok != token.CONST // counts where it is used
	case *ast.CallExpr:
		if info.Types[n].Value == nil {
			c.call(n)
		}
	case *ast.AssignStmt:
		if n.Tok == token.ADD_ASSIGN && isMsg(c.flow.typeOf(n.Lhs[0])) {
			c.report(n.Pos(), "a text put together has no translation, use Tf")
		}
	case *ast.BinaryExpr:
		switch {
		case info.Types[n].Value != nil:
		case n.Op == token.ADD && isMsg(c.flow.typeOf(n)):
			c.report(n.Pos(), "a text put together has no translation, use Tf")
		case n.Op == token.EQL || n.Op == token.NEQ:
			for _, e := range []ast.Expr{n.X, n.Y} {
				if info.Types[e].Value != nil {
					c.handled[e] = true
				}
			}
		}
	case *ast.Ident:
		if o, ok := info.Uses[n].(*types.Func); ok && !c.handled[n] {
			switch name := i18nFunc(o); name {
			case "Tf", "C", "N", "Errorf":
				c.report(n.Pos(), "%s has to be called, its texts are not found otherwise", name)
			}
		}
	}

	e, ok := n.(ast.Expr)
	if !ok {
		return true
	}
	if c.handled[e] {
		return false
	}
	if v := info.Types[e].Value; v != nil && isMsg(c.flow.typeOf(e)) {
		ctx, text := i18n.Split(i18n.Msg(constant.StringVal(v)))
		c.add(e.Pos(), messageKey{ctx, text, ""}, c.isFormat(e))
		return false
	}
	return true
}

// isFormat says whether the constant e arrives at Tf, Errorf or N.
func (c *collector) isFormat(e ast.Expr) bool {
	return slices.ContainsFunc(c.flow.sources(e), func(n node) bool { _, ok := c.formats[n]; return ok })
}

// call takes the messages of C and N and checks conversions and formats.
func (c *collector) call(n *ast.CallExpr) {
	info := c.flow.pkg.info
	if info.Types[n.Fun].IsType() {
		if isMsg(c.flow.typeOf(n.Fun)) && !isMsg(c.flow.typeOf(n.Args[0])) {
			c.report(n.Pos(), "a text that is not constant has no translation")
		}
		return
	}
	o := c.flow.callee(n)
	if o == nil {
		return
	}
	name := i18nFunc(o)
	if name == "" {
		c.standardFormat(n, o)
		return
	}
	ast.Inspect(n.Fun, func(x ast.Node) bool {
		if id, ok := x.(*ast.Ident); ok {
			c.handled[id] = true
		}
		return true
	})
	// constants returns the values of some arguments.
	constants := func(args ...ast.Expr) ([]string, bool) {
		var out []string
		for _, a := range args {
			c.handled[a] = true
			v := info.Types[a].Value
			if v == nil {
				c.report(a.Pos(), "%s takes constant texts only", name)
				return nil, false
			}
			out = append(out, constant.StringVal(v))
		}
		return out, true
	}
	switch name {
	case "C":
		if s, ok := constants(n.Args...); ok {
			c.add(n.Args[1].Pos(), messageKey{s[0], s[1], ""}, false)
		}
	case "Tf", "Errorf":
		c.checkCall(n, n.Args[0], n.Args[1:])
	case "N":
		s, ok := constants(n.Args[1:3]...)
		if !ok {
			return
		}
		ctx, one := i18n.Split(i18n.Msg(s[0]))
		if one == "" || s[1] == "" || strings.ContainsRune(s[1], '\x04') {
			c.report(n.Pos(), "N takes two texts, a context stands in the first")
			return
		}
		c.add(n.Args[1].Pos(), messageKey{ctx, one, s[1]}, true)
		c.checkCall(n, n.Args[1], n.Args[3:])
		c.checkCall(n, n.Args[2], n.Args[3:])
	}
}

// i18nFunc is the name of o if it is a function of package i18n.
func i18nFunc(o *types.Func) string {
	if o.Pkg() == nil || o.Pkg().Path() != i18nPath || o.Signature().Recv() != nil {
		return ""
	}
	return o.Name()
}

// isMsg says whether t is the type of the texts to translate.
func isMsg(t types.Type) bool {
	if t == nil {
		return false
	}
	n, ok := types.Unalias(t).(*types.Named)
	return ok && n.Obj().Name() == "Msg" && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == i18nPath
}

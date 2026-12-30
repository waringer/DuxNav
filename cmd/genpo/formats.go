package main

import (
	"go/ast"
	"go/constant"
	"go/types"
	"maps"
	"slices"
	"strings"

	"github.com/waringer/DuxNav/internal/i18n"
)

// checkCall compares the arguments of a call of Tf, Errorf or N with the format, or
// with all that can arrive there from a table.
func (c *collector) checkCall(n *ast.CallExpr, format ast.Expr, args []ast.Expr) {
	if n.Ellipsis.IsValid() {
		c.report(n.Pos(), "arguments handed on with ... cannot be checked")
		return
	}
	for i, a := range args {
		if isMsg(c.flow.typeOf(a)) {
			c.report(a.Pos(), "argument %d stays English, use T", i+1)
		}
	}
	var texts []string
	if v := c.flow.pkg.info.Types[format].Value; v != nil {
		texts = []string{constant.StringVal(v)}
	} else {
		for n := range c.flow.reach(c.flow.sources(format), nil) {
			if s, ok := n.(site); ok && s.text != "" {
				texts = append(texts, s.text)
			}
		}
		slices.Sort(texts)
		texts = slices.Compact(texts)
	}
	for _, text := range texts {
		_, text = i18n.Split(i18n.Msg(text))
		c.checkFormat(n, text, args)
	}
}

func (c *collector) checkFormat(n *ast.CallExpr, text string, args []ast.Expr) {
	shown, ok := i18n.Placeholders(text)
	if !ok {
		c.report(n.Pos(), "%q: a placeholder is wrong", text)
		return
	}
	for i := range args {
		if shown[i+1] == nil {
			c.report(n.Pos(), "%q does not show argument %d", text, i+1)
		}
	}
	for _, i := range slices.Sorted(maps.Keys(shown)) {
		if i > len(args) {
			c.report(n.Pos(), "%q shows argument %d of %d", text, i, len(args))
			continue
		}
		t := c.flow.typeOf(args[i-1])
		for _, verb := range shown[i] {
			if verb == 'w' && i18nFunc(c.flow.callee(n)) == "Errorf" && hasMethod(t, "Error") {
				continue
			}
			if !fits(verb, t, 0) {
				c.report(args[i-1].Pos(), "%q shows argument %d of type %s as %%%c", text, i, t, verb)
			}
		}
	}
}

// standardFormat reports a translation that is the format of a function of
// package fmt: nobody checks its placeholders.
func (c *collector) standardFormat(n *ast.CallExpr, o *types.Func) {
	if o.Pkg() == nil || o.Pkg().Path() != "fmt" || !strings.HasSuffix(o.Name(), "f") {
		return
	}
	i := 0
	if strings.HasPrefix(o.Name(), "F") || strings.HasPrefix(o.Name(), "Append") {
		i = 1
	}
	if a, ok := ast.Unparen(n.Args[i]).(*ast.CallExpr); ok {
		if o := c.flow.callee(a); o != nil && (i18nFunc(o) == "T" || i18nFunc(o) == "C") {
			c.report(a.Pos(), "a translation as format, use Tf")
		}
	}
}

// fits says whether fmt can show a value of type t with verb. It is true
// in case of doubt.
func fits(verb rune, t types.Type, depth int) bool {
	if verb == 'v' || verb == 'T' || depth > 5 {
		return true
	}
	in := func(verbs string) bool { return strings.ContainsRune(verbs, verb) }
	if !in("*bcdeEfFgGoOpqstxXU") {
		return false
	}
	if hasMethod(t, "Format") {
		return true
	}
	if in("sqxX") && (hasMethod(t, "Error") || hasMethod(t, "String")) {
		return true
	}
	switch u := t.Underlying().(type) {
	case *types.Basic:
		switch i := u.Info(); {
		case i&types.IsBoolean != 0:
			return verb == 't'
		case i&types.IsInteger != 0:
			return in("*bcdoOqxXU") || u.Kind() == types.Uintptr && verb == 'p'
		case i&(types.IsFloat|types.IsComplex) != 0:
			return in("beEfFgGxX")
		case i&types.IsString != 0:
			return in("sqxX")
		}
		return true // nil, unsafe.Pointer
	case *types.Interface:
		return !hasMethod(t, "Error")
	case *types.Slice:
		if b, ok := u.Elem().Underlying().(*types.Basic); ok && b.Kind() == types.Byte && in("sqxX") {
			return true
		}
		return verb == 'p' || verb != '*' && fits(verb, u.Elem(), depth+1)
	case *types.Array:
		return verb != '*' && fits(verb, u.Elem(), depth+1)
	case *types.Map:
		return verb == 'p' || verb != '*' && fits(verb, u.Key(), depth+1) && fits(verb, u.Elem(), depth+1)
	case *types.Struct:
		for i := range u.NumFields() {
			if verb == '*' || !fits(verb, u.Field(i).Type(), depth+1) {
				return false
			}
		}
		return true
	case *types.Pointer:
		if in("pbdoxX") {
			return true
		}
		_, ok := u.Elem().Underlying().(*types.Struct)
		return ok && depth == 0 && fits(verb, u.Elem(), depth+1)
	case *types.Chan, *types.Signature:
		return verb == 'p'
	}
	return true
}

func hasMethod(t types.Type, name string) bool {
	o, _, _ := types.LookupFieldOrMethod(t, false, nil, name)
	_, ok := o.(*types.Func)
	return ok
}

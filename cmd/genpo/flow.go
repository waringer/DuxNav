package main

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// A node is a place a string passes through: a variable, field or
// parameter (types.Object), a parameter or result of a function value
// (part) or a constant (site). A slice or map is one place with its
// elements, the keys of a map are left out.
type node any

// part is parameter or result i of the function values that reach fn.
type part struct {
	fn     node
	result bool
	i      int
}

// site is a constant string in the source, by where it starts.
type site struct {
	pos  token.Pos
	text string
}

// errorCall is the English text of an error: a call of its method Error, or
// the error as an argument of fmt.
type errorCall struct{ pos token.Pos }

// flow says for each node where its strings come from, whatever the order
// of the statements.
type flow struct {
	from  map[node][]node
	known map[[2]node]bool // the edges in from
	// pieces are the constants that are put together with something else,
	// by + or as the format of Sprintf.
	pieces map[site]bool
	// errs is where the texts of errors end: errors.New, fmt.Errorf and
	// the results of the methods Error.
	errs []node
	// plain are the calls of errors.New and fmt.Errorf.
	plain []token.Pos

	pkg *srcPkg // being walked
}

// receiverPart is the receiver of a method among its parameters.
const receiverPart = -1

// maxFuncDepth bounds how deep functions that take or return functions are
// connected.
const maxFuncDepth = 3

func newFlow(p *program) *flow {
	f := &flow{from: map[node][]node{}, known: map[[2]node]bool{}, pieces: map[site]bool{}}
	for _, pkg := range p.pkgs {
		f.pkg = pkg
		for _, file := range pkg.files {
			f.walk(file, nil, nil)
		}
	}
	f.linkInterfaces(p)
	return f
}

// trace is what can arrive at some places: for each node the one it goes on
// to, nil for the places themselves.
type trace map[node]node

// reach follows the strings back from the nodes to. It ends at stops.
func (f *flow) reach(to, stops []node) trace {
	via, end := trace{}, map[node]bool{}
	for _, n := range stops {
		end[n] = true
	}
	var todo []node
	visit := func(n, next node) {
		if _, ok := via[n]; !ok && !end[n] {
			via[n] = next
			todo = append(todo, n)
		}
	}
	for _, n := range to {
		visit(n, nil)
	}
	for len(todo) > 0 { // breadth first, for short paths in why
		n := todo[0]
		todo = todo[1:]
		for _, m := range f.from[n] {
			visit(m, n)
		}
	}
	return via
}

// texts are the constants of t that are words, in the order of the source.
func (t trace) texts() []site {
	var out []site
	for n := range t {
		if s, ok := n.(site); ok && isText(s.text) {
			out = append(out, s)
		}
	}
	slices.SortFunc(out, func(a, b site) int { return cmp.Compare(a.pos, b.pos) })
	return out
}

var (
	verb = regexp.MustCompile(`%[-+# 0]*(\[\d+\])?[\d.*]*[a-zA-Z%]`)
	// fileName is a name such as settings.json, a path or an address.
	fileName = regexp.MustCompile(`^(\S+\.[a-zA-Z]\S*|\S*\\\S*|/\S*|\S*/|\S+://\S*|::\{\S+)$`)
)

// isText reports whether s has a word to translate: a letter besides the
// verbs of a format, and more than the name of a file.
func isText(s string) bool {
	return strings.ContainsFunc(verb.ReplaceAllString(s, ""), unicode.IsLetter) && !fileName.MatchString(s)
}

// link lets the strings of src, a value of type t, flow to dst. Functions
// are connected by their results and, the other way, their parameters.
func (f *flow) link(dst, src node, t types.Type) { f.linkDepth(dst, src, t, maxFuncDepth) }

func (f *flow) linkDepth(dst, src node, t types.Type, depth int) {
	if dst == nil || src == nil || dst == src || depth == 0 {
		return
	}
	if e := [2]node{dst, src}; !f.known[e] {
		f.known[e] = true
		f.from[dst] = append(f.from[dst], src)
	}
	sig, ok := element(t).(*types.Signature)
	if !ok {
		return
	}
	for i := range sig.Params().Len() {
		f.linkDepth(part{src, false, i}, part{dst, false, i}, sig.Params().At(i).Type(), depth-1)
	}
	for i := range sig.Results().Len() {
		f.linkDepth(part{dst, true, i}, part{src, true, i}, sig.Results().At(i).Type(), depth-1)
	}
}

// linkInterfaces connects the methods of the interfaces of the module with
// those of the types that implement them.
func (f *flow) linkInterfaces(p *program) {
	var ifaces []*types.Interface
	var named []*types.Named
	for _, pkg := range p.pkgs {
		for _, name := range pkg.types.Scope().Names() {
			tn, ok := pkg.types.Scope().Lookup(name).(*types.TypeName)
			if !ok || tn.IsAlias() {
				continue
			}
			t, ok := tn.Type().(*types.Named)
			if !ok || t.TypeParams().Len() > 0 {
				continue
			}
			if i, ok := t.Underlying().(*types.Interface); ok {
				ifaces = append(ifaces, i)
			} else {
				named = append(named, t)
			}
		}
	}
	for _, i := range ifaces {
		for _, t := range named {
			ptr := types.NewPointer(t)
			if i.NumMethods() == 0 || !types.Implements(ptr, i) {
				continue
			}
			for k := range i.NumMethods() {
				m := i.Method(k)
				if o, _, _ := types.LookupFieldOrMethod(ptr, true, m.Pkg(), m.Name()); o != nil {
					f.link(m.Origin(), o.(*types.Func).Origin(), m.Type())
				}
			}
		}
	}
}

// walk adds the flow inside n, which belongs to the function fn with the
// signature sig (nil outside of functions).
func (f *flow) walk(n ast.Node, fn node, sig *types.Signature) {
	ast.Inspect(n, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncDecl:
			if n.Body != nil {
				o := f.pkg.info.Defs[n.Name].(*types.Func)
				f.function(o, o.Signature(), n.Body)
			}
			return false
		case *ast.FuncLit:
			f.function(n, f.typeOf(n).(*types.Signature), n.Body)
			return false
		case *ast.AssignStmt:
			f.assign(n.Lhs, n.Rhs)
		case *ast.ValueSpec:
			lhs := make([]ast.Expr, len(n.Names))
			for i, id := range n.Names {
				lhs[i] = id
			}
			f.assign(lhs, n.Values)
		case *ast.RangeStmt:
			f.ranged(n)
		case *ast.SendStmt:
			f.set(f.place(n.Chan), n.Value)
		case *ast.ReturnStmt:
			f.returned(n, fn, sig)
		case *ast.CompositeLit:
			f.composite(n)
		case *ast.CallExpr:
			f.call(n)
		case *ast.TypeSwitchStmt:
			f.typeSwitch(n)
		}
		if e, ok := n.(ast.Expr); ok && f.pkg.info.Types[e].Value != nil {
			if t := stringType(f.typeOf(e)); t != nil {
				f.set(t, e)
			}
		}
		return true
	})
}

// function connects the parameters and named results of fn and walks it.
func (f *flow) function(fn node, sig *types.Signature, body *ast.BlockStmt) {
	if r := sig.Recv(); r != nil {
		if t := stringType(r.Type()); t != nil {
			f.link(r, t, r.Type())
		} else {
			f.link(r, part{fn, false, receiverPart}, r.Type())
		}
	}
	for i := range sig.Params().Len() {
		v := sig.Params().At(i)
		f.link(v, part{fn, false, i}, v.Type())
	}
	for i := range sig.Results().Len() {
		if v := sig.Results().At(i); v.Name() != "" && v.Name() != "_" {
			f.link(part{fn, true, i}, v, v.Type())
		}
	}
	if o, ok := fn.(*types.Func); ok && o.Name() == "Error" && sig.Recv() != nil && sig.Params().Len() == 0 {
		f.errs = append(f.errs, part{fn, true, 0})
	}
	f.walk(body, fn, sig)
}

// set lets the strings of the expression e flow to dst.
func (f *flow) set(dst node, e ast.Expr) {
	for _, s := range f.sources(e) {
		f.link(dst, s, f.typeOf(e))
	}
}

func (f *flow) assign(lhs, rhs []ast.Expr) {
	if len(lhs) == len(rhs) {
		for i := range lhs {
			f.set(f.place(lhs[i]), rhs[i])
		}
		return
	}
	if len(rhs) != 1 {
		return // a declaration without values
	}
	if c, ok := ast.Unparen(rhs[0]).(*ast.CallExpr); ok {
		for i := range lhs {
			for _, s := range f.results(c, i) {
				f.link(f.place(lhs[i]), s, f.typeOf(lhs[i]))
			}
		}
		return
	}
	f.set(f.place(lhs[0]), rhs[0]) // v, ok := m[k], x.(T), <-c
}

func (f *flow) ranged(n *ast.RangeStmt) {
	if sig, ok := f.typeOf(n.X).Underlying().(*types.Signature); ok { // an iterator
		yield := sig.Params().At(0).Type().Underlying().(*types.Signature)
		for i, v := range []ast.Expr{n.Key, n.Value} {
			if v == nil {
				continue
			}
			for _, s := range f.sources(n.X) {
				t := yield.Params().At(i).Type()
				f.link(f.place(v), part{part{s, false, 0}, false, i}, t)
				f.link(f.place(v), s, t) // an iterator of slices or maps
			}
		}
		return
	}
	if n.Value != nil {
		f.set(f.place(n.Value), n.X)
	} else if _, ok := f.typeOf(n.X).Underlying().(*types.Chan); ok && n.Key != nil {
		f.set(f.place(n.Key), n.X)
	}
}

func (f *flow) returned(n *ast.ReturnStmt, fn node, sig *types.Signature) {
	if len(n.Results) == 1 && sig.Results().Len() > 1 {
		if c, ok := ast.Unparen(n.Results[0]).(*ast.CallExpr); ok {
			for i := range sig.Results().Len() {
				for _, s := range f.results(c, i) {
					f.link(part{fn, true, i}, s, sig.Results().At(i).Type())
				}
			}
		}
		return
	}
	for i, e := range n.Results {
		f.set(part{fn, true, i}, e)
	}
}

// composite sets the fields of a struct; the elements of slices and maps
// are sources of the literal itself.
func (f *flow) composite(n *ast.CompositeLit) {
	st, ok := element(deref(f.typeOf(n))).(*types.Struct)
	if !ok {
		return
	}
	if _, ok := deref(f.typeOf(n)).Underlying().(*types.Struct); !ok {
		return
	}
	for i, e := range n.Elts {
		if kv, ok := e.(*ast.KeyValueExpr); ok {
			f.set(f.place(kv.Key), kv.Value)
		} else {
			f.set(st.Field(i).Origin(), e)
		}
	}
}

func (f *flow) typeSwitch(n *ast.TypeSwitchStmt) {
	a, ok := n.Assign.(*ast.AssignStmt)
	if !ok {
		return
	}
	for _, c := range n.Body.List {
		if o := f.pkg.info.Implicits[c]; o != nil {
			for _, s := range f.sources(a.Rhs[0]) {
				f.link(o, s, o.Type())
			}
		}
	}
}

// call hands the arguments of n to the parameters of the function.
func (f *flow) call(n *ast.CallExpr) {
	if f.pkg.info.Types[n.Fun].IsType() {
		f.converted(n)
		return
	}
	if name := f.builtin(n); name != "" {
		if name == "copy" {
			f.set(f.place(n.Args[0]), n.Args[1])
		}
		return
	}
	sig, ok := f.typeOf(n.Fun).Underlying().(*types.Signature)
	if !ok {
		return
	}
	o := f.callee(n)
	if o != nil && f.external(o) {
		f.externalCall(n, o)
	}
	var tuple *types.Tuple
	if len(n.Args) == 1 {
		tuple, _ = f.typeOf(n.Args[0]).(*types.Tuple)
	}
	for _, fn := range f.functions(n) {
		if o != nil && o.Signature().Recv() != nil {
			f.set(part{fn, false, receiverPart}, receiver(n))
		}
		if tuple != nil { // f(g())
			c := ast.Unparen(n.Args[0]).(*ast.CallExpr)
			for i := range tuple.Len() {
				for _, s := range f.results(c, i) {
					f.link(part{fn, false, min(i, sig.Params().Len()-1)}, s, tuple.At(i).Type())
				}
			}
			continue
		}
		for i, a := range n.Args {
			f.set(part{fn, false, min(i, sig.Params().Len()-1)}, a)
		}
	}
}

// converted connects the fields of two types of structs, and a type of
// strings with methods to its values.
func (f *flow) converted(n *ast.CallExpr) {
	to, from := f.typeOf(n.Fun), f.typeOf(n.Args[0])
	if t := stringType(to); t != nil {
		f.set(t, n.Args[0])
	}
	a, ok := to.Underlying().(*types.Struct)
	b, ok2 := from.Underlying().(*types.Struct)
	if !ok || !ok2 || a == b {
		return
	}
	for i := range a.NumFields() {
		f.link(a.Field(i).Origin(), b.Field(i).Origin(), a.Field(i).Type())
	}
}

// stringType is t if it is a type of strings with methods, such as an error
// made of its text, else nil. It is a node with all its values: its methods
// are called through interfaces outside of the module (error).
func stringType(t types.Type) *types.TypeName {
	n, ok := t.(*types.Named)
	if !ok || n.NumMethods() == 0 {
		return nil
	}
	if b, ok := n.Underlying().(*types.Basic); !ok || b.Info()&types.IsString == 0 {
		return nil
	}
	return n.Obj()
}

// externalCall handles functions outside of the module that keep text for
// later: atomic values and the writers of strings.Builder and the like. It also notes the
// texts of errors.
func (f *flow) externalCall(n *ast.CallExpr, o *types.Func) {
	switch o.FullName() {
	case "errors.New":
		f.plain = append(f.plain, n.Pos())
		f.errs = append(f.errs, part{o, false, 0})
	case "fmt.Errorf":
		f.plain = append(f.plain, n.Pos())
		f.errs = append(f.errs, part{o, false, 0}, part{o, false, 1})
		f.piece(n.Args[0], len(n.Args) > 1)
	case "fmt.Fprintf", "fmt.Fprint", "fmt.Fprintln", "io.WriteString":
		for _, a := range n.Args[1:] {
			f.set(f.place(n.Args[0]), a)
		}
		if o.Name() == "Fprintf" {
			f.piece(n.Args[1], len(n.Args) > 2)
		}
	case "(*strings.Builder).WriteString", "(*bytes.Buffer).WriteString":
		f.set(f.place(receiver(n)), n.Args[0])
		f.piece(n.Args[0], true)
	default:
		if o.Pkg() != nil && o.Pkg().Path() == "sync/atomic" && (o.Name() == "Store" || o.Name() == "Swap") {
			f.set(f.place(receiver(n)), n.Args[0])
		}
	}
}

// piece notes the constants of e as put together with other text.
func (f *flow) piece(e ast.Expr, yes bool) {
	if !yes {
		return
	}
	for _, s := range f.sources(e) {
		if s, ok := s.(site); ok {
			f.pieces[s] = true
		}
	}
}

// place is the node an assignment to e changes, nil for none.
func (f *flow) place(e ast.Expr) node {
	switch e := e.(type) {
	case *ast.Ident:
		return f.variable(e)
	case *ast.SelectorExpr:
		return f.variable(e.Sel)
	case *ast.IndexExpr:
		return f.place(e.X)
	case *ast.SliceExpr:
		return f.place(e.X)
	case *ast.StarExpr:
		return f.place(e.X)
	case *ast.UnaryExpr:
		return f.place(e.X)
	case *ast.ParenExpr:
		return f.place(e.X)
	}
	return nil
}

func (f *flow) variable(id *ast.Ident) node {
	if v, ok := f.pkg.info.ObjectOf(id).(*types.Var); ok && id.Name != "_" {
		return v.Origin()
	}
	return nil
}

// sources are the nodes the strings of e come from.
func (f *flow) sources(e ast.Expr) []node {
	tv := f.pkg.info.Types[e]
	if tv.Value != nil {
		return f.constant(e, tv.Value)
	}
	if b, ok := f.typeOf(e).(*types.Basic); ok && b.Info()&types.IsString == 0 {
		return nil
	}
	switch e := e.(type) {
	case *ast.Ident:
		return f.object(e)
	case *ast.SelectorExpr:
		return f.object(e.Sel)
	case *ast.FuncLit:
		return []node{e}
	case *ast.ParenExpr:
		return f.sources(e.X)
	case *ast.StarExpr:
		return f.sources(e.X)
	case *ast.UnaryExpr:
		return f.sources(e.X)
	case *ast.SliceExpr:
		return f.sources(e.X)
	case *ast.TypeAssertExpr:
		return f.sources(e.X)
	case *ast.IndexExpr: // also a generic function with its types
		return f.sources(e.X)
	case *ast.IndexListExpr:
		return f.sources(e.X)
	case *ast.BinaryExpr:
		f.piece(e.X, true)
		f.piece(e.Y, true)
		return slices.Concat(f.sources(e.X), f.sources(e.Y))
	case *ast.CompositeLit:
		if _, ok := deref(f.typeOf(e)).Underlying().(*types.Struct); ok {
			return nil // its fields have their own nodes
		}
		var out []node
		for _, x := range e.Elts {
			if kv, ok := x.(*ast.KeyValueExpr); ok {
				x = kv.Value
			}
			out = append(out, f.sources(x)...)
		}
		return out
	case *ast.CallExpr:
		return f.results(e, 0)
	}
	return nil
}

// constant is the site of a constant expression: the declaration of a
// named constant, else the expression.
func (f *flow) constant(e ast.Expr, v constant.Value) []node {
	if v.Kind() != constant.String {
		return nil
	}
	pos := e.Pos()
	var id *ast.Ident
	switch e := ast.Unparen(e).(type) {
	case *ast.Ident:
		id = e
	case *ast.SelectorExpr:
		id = e.Sel
	}
	if id != nil {
		o := f.pkg.info.ObjectOf(id)
		if o == nil || o.Pkg() == nil || f.external(o) {
			return nil
		}
		pos = o.Pos()
	}
	return []node{site{pos, constant.StringVal(v)}}
}

func (f *flow) object(id *ast.Ident) []node {
	switch o := f.pkg.info.ObjectOf(id).(type) {
	case *types.Var:
		return []node{o.Origin()}
	case *types.Func:
		return []node{o.Origin()}
	}
	return nil
}

// results are the sources of result i of the call n.
func (f *flow) results(n *ast.CallExpr, i int) []node {
	if f.pkg.info.Types[n.Fun].IsType() {
		return f.sources(n.Args[0])
	}
	switch f.builtin(n) {
	case "":
	case "append", "min", "max":
		var out []node
		for _, a := range n.Args {
			out = append(out, f.sources(a)...)
		}
		return out
	default:
		return nil
	}
	if o := f.callee(n); o != nil {
		if o.Name() == "Error" && o.Signature().Recv() != nil {
			// The texts of errors are counted on their own.
			return []node{errorCall{n.Pos()}}
		}
		if f.external(o) {
			return f.externalResults(n, o)
		}
	}
	var out []node
	for _, fn := range f.functions(n) {
		out = append(out, part{fn, true, i})
	}
	return out
}

// externalResults are the arguments whose text a function outside of the
// module hands on.
func (f *flow) externalResults(n *ast.CallExpr, o *types.Func) []node {
	var out []node
	add := func(args ...ast.Expr) {
		for _, a := range args {
			out = append(out, f.sources(a)...)
			out = append(out, f.stringer(a)...)
		}
	}
	if o.Pkg() == nil {
		return nil
	}
	recv := o.Signature().Recv() != nil
	switch pkg := o.Pkg().Path(); {
	case pkg == "fmt" && strings.HasPrefix(o.Name(), "Sprint"):
		if o.Name() == "Sprintf" {
			f.piece(n.Args[0], len(n.Args) > 1)
		}
		add(n.Args...)
	case (pkg == "strings" || pkg == "bytes") && recv: // Builder, Replacer
		add(receiver(n))
		add(n.Args...)
	case pkg == "strings" || pkg == "bytes":
		switch o.Name() {
		case "Join":
			add(n.Args...)
			f.piece(n.Args[1], true)
		case "Replace", "ReplaceAll":
			add(n.Args[0], n.Args[2])
		case "Map":
			add(n.Args[1])
		case "NewReplacer":
			for i := 1; i < len(n.Args); i += 2 {
				add(n.Args[i])
			}
		default:
			if len(n.Args) > 0 {
				add(n.Args[0])
			}
		}
	case pkg == "slices" || pkg == "maps" || pkg == "cmp":
		add(n.Args...)
	case pkg == "sync" && strings.HasPrefix(o.Name(), "OnceValue"):
		add(n.Args...)
	case pkg == "sync/atomic" && recv:
		add(receiver(n))
	}
	return out
}

// stringer are the texts of the method Error or String of a, which fmt calls.
func (f *flow) stringer(a ast.Expr) []node {
	t := f.typeOf(a)
	if t == nil {
		return nil
	}
	if hasMethod(t, "Error") {
		return []node{errorCall{a.Pos()}}
	}
	o, _, _ := types.LookupFieldOrMethod(t, true, nil, "String")
	if m, ok := o.(*types.Func); ok && !f.external(m) {
		return []node{part{m.Origin(), true, 0}}
	}
	return nil
}

// functions are the nodes of the function n calls: a function by its name
// or the places a function value comes from.
func (f *flow) functions(n *ast.CallExpr) []node {
	return f.sources(ast.Unparen(n.Fun))
}

// callee is the function or method n calls by its name, else nil.
func (f *flow) callee(n *ast.CallExpr) *types.Func {
	e := ast.Unparen(n.Fun)
	switch x := e.(type) {
	case *ast.IndexExpr:
		e = x.X
	case *ast.IndexListExpr:
		e = x.X
	}
	var id *ast.Ident
	switch x := e.(type) {
	case *ast.Ident:
		id = x
	case *ast.SelectorExpr:
		id = x.Sel
	default:
		return nil
	}
	if o, ok := f.pkg.info.Uses[id].(*types.Func); ok {
		return o.Origin()
	}
	return nil
}

func (f *flow) builtin(n *ast.CallExpr) string {
	if id, ok := ast.Unparen(n.Fun).(*ast.Ident); ok {
		if b, ok := f.pkg.info.Uses[id].(*types.Builtin); ok {
			return b.Name()
		}
	}
	return ""
}

// external reports whether o is declared outside of the module, where the
// source is not followed.
func (f *flow) external(o types.Object) bool {
	return o.Pkg() == nil || !strings.HasPrefix(o.Pkg().Path(), modulePath)
}

func (f *flow) typeOf(e ast.Expr) types.Type { return f.pkg.info.TypeOf(e) }

// receiver is x in the call x.f().
func receiver(n *ast.CallExpr) ast.Expr {
	if s, ok := ast.Unparen(n.Fun).(*ast.SelectorExpr); ok {
		return s.X
	}
	return n.Fun
}

func deref(t types.Type) types.Type {
	if p, ok := t.Underlying().(*types.Pointer); ok {
		return p.Elem()
	}
	return t
}

// element is the underlying type of t, for slices, maps and the like that
// of their elements.
func element(t types.Type) types.Type {
	for t != nil {
		u := t.Underlying()
		c, ok := u.(interface{ Elem() types.Type })
		if !ok {
			return u
		}
		t = c.Elem()
	}
	return nil
}

const modulePath = "github.com/waringer/DuxNav"

// A sink is a place in the source by its name: a function ("Label"), method
// ("Hook.SetTitle"), field ("LabelStyle.Text") or variable of a package.
type sink struct {
	pkg, name string
	param     int // a parameter by its index, firstResult or whole
}

const (
	firstResult = -1 // of a function
	whole       = -2 // the field or variable itself
)

// screen are the places all text of the window passes: what Gio draws,
// titles of windows and what Windows shows for DuxNav. drawing adds the
// widgets of Gio.
var screen = []sink{
	{"gioui.org/widget", "Label.Layout", 4},
	{"gioui.org/widget", "Label.LayoutDetailed", 4},
	{"gioui.org/text", "Shaper.LayoutString", 1},
	{"gioui.org/app", "Title", 0},
	{modulePath + "/internal/platform/win", "Hook.SetTitle", 0},
	{modulePath + "/internal/platform/dnd", "dropDesc.msg", whole},
	{modulePath + "/internal/platform/instance", "Alert", 0},
}

// drawing returns the functions of the package pkg of widgets that take a
// text and the fields of its structs that hold one, used or not: a new
// text must not slip through a widget DuxNav has not used before.
func (p *program) drawing(pkg string) ([]sink, error) {
	from, err := p.imports.ImportFrom(pkg, "", 0)
	if err != nil {
		return nil, err
	}
	isString := func(v *types.Var) bool { return types.Identical(v.Type(), types.Typ[types.String]) }
	var out []sink
	for _, name := range from.Scope().Names() {
		o := from.Scope().Lookup(name)
		if !o.Exported() {
			continue
		}
		switch t := o.Type().Underlying().(type) {
		case *types.Signature:
			for i := range t.Params().Len() {
				if v := t.Params().At(i); isString(v) && v.Name() != "key" { // of a RadioButton
					out = append(out, sink{pkg, name, i})
				}
			}
		case *types.Struct:
			for i := range t.NumFields() {
				if v := t.Field(i); v.Exported() && isString(v) && v.Name() != "Key" {
					out = append(out, sink{pkg, name + "." + v.Name(), whole})
				}
			}
		}
	}
	return out, nil
}

const i18nPath = modulePath + "/internal/i18n"

// translated are the places where a text goes into its translation. The
// search for fixed texts ends there; the arguments of Tf and N go on.
var translated = []sink{
	{i18nPath, "T", firstResult},
	{i18nPath, "C", firstResult},
	{i18nPath, "N", 1},
	{i18nPath, "N", 2},
	{i18nPath, "ErrText", firstResult},
	{i18nPath, "Split", 0},
	{i18nPath, "pseudo", firstResult},
}

// formats are the parameters that take a format to translate.
var formats = []sink{{i18nPath, "Tf", 0}, {i18nPath, "Errorf", 0}, {i18nPath, "N", 1}, {i18nPath, "N", 2}}

// nodes finds the sinks in the packages p uses.
func (p *program) nodes(sinks []sink) ([]node, error) {
	var out []node
	for _, s := range sinks {
		n, err := p.node(s)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, nil
}

func (p *program) node(s sink) (node, error) {
	pkg, err := p.imports.ImportFrom(s.pkg, "", 0)
	if err != nil {
		return nil, err
	}
	name, member, isMember := strings.Cut(s.name, ".")
	o := pkg.Scope().Lookup(name)
	if o != nil && isMember {
		o, _, _ = types.LookupFieldOrMethod(types.NewPointer(o.Type()), true, pkg, member)
	}
	if v, ok := o.(*types.Var); ok && s.param == whole {
		return v, nil
	}
	if o != nil {
		if sig, ok := o.Type().Underlying().(*types.Signature); ok {
			if s.param == firstResult && sig.Results().Len() > 0 {
				return part{o, true, 0}, nil
			}
			if s.param >= 0 && s.param < sig.Params().Len() {
				return part{o, false, s.param}, nil
			}
		}
	}
	return nil, fmt.Errorf("no sink %s.%s", s.pkg, s.name)
}

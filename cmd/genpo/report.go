package main

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"io"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// result is what the source shows.
type result struct {
	prog  *program
	flow  *flow
	shown trace       // what the window shows
	errs  trace       // the texts of errors
	plain []token.Pos // calls of errors.New and fmt.Errorf

	msgs  []*message // the texts that are translated
	found []finding  // mistakes in how they are
}

// analyze loads the packages of patterns and follows their strings.
func analyze(dir string, patterns ...string) (*result, error) {
	p, err := load(dir, patterns...)
	if err != nil {
		return nil, err
	}
	widgets, err := p.drawing("gioui.org/widget/material")
	if err != nil {
		return nil, err
	}
	return follow(p, slices.Concat(screen, widgets), names)
}

// follow finds the strings of p that reach the sinks to without passing one
// of stops, and those of errors.
func follow(p *program, sinks, names []sink) (*result, error) {
	to, err := p.nodes(sinks)
	if err != nil {
		return nil, err
	}
	stops, err := p.nodes(names)
	if err != nil {
		return nil, err
	}
	var toFormat []node
	if p.has(i18nPath) {
		done, err := p.nodes(translated)
		if err != nil {
			return nil, err
		}
		stops = append(stops, done...)
		if toFormat, err = p.nodes(formats); err != nil {
			return nil, err
		}
	}
	f := newFlow(p)
	r := &result{prog: p, flow: f, shown: f.reach(to, stops), errs: f.reach(f.errs, stops), plain: f.plain}
	r.collect(f.reach(toFormat, nil))
	return r, nil
}

// stages says which stage of I1 translates the texts of a file: the first
// pattern that matches its name counts.
var stages = []struct{ stage, files string }{
	{"I1b", "menus.go language.go"},
	{"I1d1", "crumbmenu.go groupby.go view.go navbar.go menu.go"},
	{"I1d2", "tabgroups.go presets.go toolbarctx.go"},
	{"I1e", "toolbardefault.go toolbar.go"},
	{"I1i1", "setpanel_defs.go"},
	{"I1i2", "setpanel*.go setsearch.go setlist.go sortlang.go themes.go appearance.go fonts.go settings.go autostart.go explorer.go colors.go file.go theme.go thumbview.go fontlist.go"},
	{"I1j1", "bindings.go keypanel*.go keymap.go mouse.go"},
	{"I1j2", "tool*.go menudoc.go ctxmenudoc.go fav*.go"},
	{"I1k1", "rename*.go conflict.go pattern.go chars.go replace.go"},
	{"I1k2", "filter*.go searchpanel.go search.go advfilter.go commands_search.go commands_filter.go"},
	{"I1l1", "update*.go backup*.go feed.go"},
	{"I1l2", "viewer*.go iconbrowse.go uiicons.go drop*.go dnd*.go about.go version.go hexline.go textpreview.go shellreg*.go instance*.go"},
	{"I1h", "jobwindow*.go commands_jobs.go spec.go"},
	{"I1g1", "jobs*.go admincopy.go grantaccess.go hardlinks.go clipboard.go restore.go"},
	{"I1g2", "prompt.go tabask.go dialog.go configwatch.go ctxmenu.go commands*.go cmdbar.go waiting.go session.go window.go"},
	{"I1f2", "open.go lister_load.go lister_admin.go missing.go loading.go pane*.go tabbar.go inputbar.go filterfield.go hook_windows.go shellmenu_windows.go"},
	{"I1f1", "internal/app/* columns.go tree.go columnlist*.go listmode.go breadcrumb.go pathfield.go completer.go platform.go known_windows.go"},
}

// rest is the stage of the files no pattern matches.
const rest = "I1m"

func stageOf(file string) string {
	for _, s := range stages {
		for _, p := range strings.Fields(s.files) {
			name := path.Base(file)
			if strings.Contains(p, "/") {
				name = file
			}
			if ok, _ := path.Match(p, name); ok {
				return s.stage
			}
		}
	}
	return rest
}

// count sums up places with texts.
type count struct {
	places, pieces int
	texts          map[string]bool
}

func (c *count) add(s site, piece bool) {
	c.places++
	if piece {
		c.pieces++
	}
	if c.texts == nil {
		c.texts = map[string]bool{}
	}
	c.texts[s.text] = true
}

// write prints the report.
func (r *result) write(w io.Writer) {
	shown, errs := r.shown.texts(), r.errs.texts()
	errs = slices.DeleteFunc(errs, func(s site) bool { _, ok := r.shown[s]; return ok })

	var all, errAll count
	byStage, byFile, errFile := map[string]*count{}, map[string]*count{}, map[string]*count{}
	at := func(m map[string]*count, k string) *count {
		if m[k] == nil {
			m[k] = &count{}
		}
		return m[k]
	}
	for _, s := range shown {
		file, piece := r.file(s.pos), r.flow.pieces[s]
		all.add(s, piece)
		at(byStage, stageOf(file)).add(s, piece)
		at(byFile, file).add(s, piece)
	}
	for _, s := range errs {
		errAll.add(s, r.flow.pieces[s])
		at(errFile, r.file(s.pos)).add(s, r.flow.pieces[s])
	}

	fmt.Fprintf(w, "# Texts of the window\n\n")
	fmt.Fprintf(w, "- Shown: %d texts in %d places, %d of them put together in the code\n", len(all.texts), all.places, all.pieces)
	fmt.Fprintf(w, "- Translated: %d texts\n", len(r.msgs))
	fmt.Fprintf(w, "- Only in errors: %d texts in %d places, %d of them put together\n\n", len(errAll.texts), errAll.places, errAll.pieces)

	table := func(head string, m map[string]*count, first func(string) string) {
		fmt.Fprintf(w, "| %s | Texts | Places | Put together |\n%s|---:|---:|---:|\n", head, strings.Repeat("|---", 1+strings.Count(head, "|")))
		for _, k := range slices.Sorted(maps.Keys(m)) {
			c := m[k]
			fmt.Fprintf(w, "| %s | %d | %d | %d |\n", first(k), len(c.texts), c.places, c.pieces)
		}
		fmt.Fprintln(w)
	}
	self := func(k string) string { return k }
	fmt.Fprintf(w, "## Stages\n\nA text of two stages counts in both.\n\n")
	table("Stage", byStage, self)
	fmt.Fprintf(w, "## Files\n\n")
	table("Stage | File", byFile, func(k string) string { return stageOf(k) + " | " + k })
	fmt.Fprintf(w, "## Files with errors\n\n")
	table("File", errFile, self)

	list := func(head string, sites []site) {
		fmt.Fprintf(w, "## %s\n\n`+` is put together with other text.\n\n", head)
		for _, s := range sites {
			mark := " "
			if r.flow.pieces[s] {
				mark = "+"
			}
			fmt.Fprintf(w, "    %s %s:%d %q\n", mark, r.file(s.pos), r.prog.fset.Position(s.pos).Line, s.text)
		}
		fmt.Fprintln(w)
	}
	list("Texts", shown)
	list("Texts of errors", errs)
}

// why prints the ways of the places with text to the screen.
func (r *result) why(w io.Writer, text string) bool {
	var found []site
	for n := range r.shown {
		if s, ok := n.(site); ok && s.text == text {
			found = append(found, s)
		}
	}
	slices.SortFunc(found, func(a, b site) int { return cmp.Compare(a.pos, b.pos) })
	for _, s := range found {
		fmt.Fprintln(w, r.describe(s))
		for n := r.shown[s]; n != nil; n = r.shown[n] {
			fmt.Fprintln(w, "  →", r.describe(n))
		}
	}
	return len(found) > 0
}

func (r *result) describe(n node) string {
	switch n := n.(type) {
	case site:
		return fmt.Sprintf("%q (%s)", n.text, r.line(n.pos))
	case part:
		kind := "parameter"
		if n.result {
			kind = "result"
		}
		return fmt.Sprintf("%s %d of %s", kind, n.i, r.describe(n.fn))
	case errorCall:
		return "the text of an error (" + r.line(n.pos) + ")"
	case *ast.FuncLit:
		return "func (" + r.line(n.Pos()) + ")"
	case types.Object:
		return n.Name() + " (" + r.line(n.Pos()) + ")"
	}
	return "?"
}

func (r *result) line(pos token.Pos) string {
	return fmt.Sprintf("%s:%d", r.file(pos), r.prog.fset.Position(pos).Line)
}

// file is the name of the file of pos from the root of the module, with
// slashes.
func (r *result) file(pos token.Pos) string {
	name := r.prog.fset.Position(pos).Filename
	if rel, err := filepath.Rel(r.prog.root, name); err == nil && filepath.IsLocal(rel) {
		name = rel
	}
	return filepath.ToSlash(name)
}

package main

import (
	"bytes"
	"cmp"
	"fmt"
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

// skipMark begins a comment that lets a mistake pass: the one in its line
// or, if it has a line of its own, those in the statement or declaration
// below it. The reason follows.
const skipMark = "//i18n:skip"

// skip is such a comment.
type skip struct {
	pos      token.Pos
	file     string
	from, to int // lines
	reason   string
	used     bool
}

// skips finds the comments of the source that let mistakes pass.
func (r *result) skips() []*skip {
	var out []*skip
	line := func(p token.Pos) int { return r.prog.fset.Position(p).Line }
	for _, pkg := range r.prog.pkgs {
		for i, f := range pkg.files {
			for _, group := range f.Comments {
				for _, c := range group.List {
					reason, ok := strings.CutPrefix(c.Text, skipMark)
					if !ok || reason != "" && !strings.HasPrefix(reason, " ") {
						continue
					}
					s := &skip{pos: c.Pos(), file: r.file(c.Pos()), reason: strings.TrimSpace(reason)}
					s.from, s.to = line(c.Pos()), line(c.Pos())
					out = append(out, s)
					at := r.prog.fset.Position(c.Pos())
					if len(bytes.TrimSpace(pkg.src[i][at.Offset-at.Column+1:at.Offset])) > 0 {
						continue
					}
					next, found := line(group.End())+1, false
					ast.Inspect(f, func(n ast.Node) bool {
						if n != nil && !found && line(n.Pos()) == next {
							s.from, s.to, found = next, line(n.End()), true
						}
						return !found
					})
				}
			}
		}
	}
	return out
}

// reasonDirs are the packages whose errors the user sees nearly all, as the
// reason a job, the helper or a folder failed for.
var reasonDirs = []string{"internal/job/", "internal/elevate/", "internal/vfs/", "cmd/genpo/testdata/reasons/"}

// plainErrors returns the errors in reasonDirs that have no translation.
func (r *result) plainErrors() []finding {
	var out []finding
	for _, pos := range r.plain {
		file := r.file(pos)
		if slices.ContainsFunc(reasonDirs, func(d string) bool { return strings.HasPrefix(file, d) }) {
			out = append(out, finding{pos, file, r.prog.fset.Position(pos).Line, "an error the user may see, use i18n.Errorf"})
		}
	}
	return out
}

// check returns the mistakes in the source.
func (r *result) check() (found []finding) {
	all := slices.Concat(r.found, r.plainErrors())
	for _, s := range r.shown.texts() {
		all = append(all, finding{s.pos, r.file(s.pos), r.prog.fset.Position(s.pos).Line, fmt.Sprintf("fixed text %q", s.text)})
	}
	for n := range r.shown {
		if e, ok := n.(errorCall); ok {
			all = append(all, finding{e.pos, r.file(e.pos), r.prog.fset.Position(e.pos).Line, "an error in English, use ErrText"})
		}
	}
	skips := r.skips()
next:
	for _, f := range all {
		for _, s := range skips {
			if s.file == f.file && s.from <= f.line && f.line <= s.to {
				s.used = true
				continue next
			}
		}

		found = append(found, f)
	}
	for _, s := range skips {
		switch {
		case s.reason == "":
			found = append(found, finding{s.pos, s.file, r.prog.fset.Position(s.pos).Line, skipMark + " needs a reason"})
		case !s.used:
			found = append(found, finding{s.pos, s.file, r.prog.fset.Position(s.pos).Line, skipMark + " has no effect"})
		}
	}
	slices.SortStableFunc(found, func(a, b finding) int {
		return cmp.Or(cmp.Compare(a.file, b.file), cmp.Compare(a.line, b.line))
	})
	return found
}

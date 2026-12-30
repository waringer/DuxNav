package ui

import (
	"errors"
	"image"
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// cmdHistoryLen is how many command lines the command bar remembers.
const cmdHistoryLen = 20

// showCommandBar opens the command bar of pane p.
func (u *Window) showCommandBar(gtx layout.Context, p paneParts) {
	p.tv.cmdBar.History = u.cmdHistory
	p.tv.cmdBar.Complete = true
	p.tv.cmdBar.Show("")
	p.tv.cmdRun = nil   // an older line runs on, but not for this bar
	p.tv.cmdSug.reset() // list the folders again
	gtx.Execute(op.InvalidateCmd{})
}

// layoutCommandBar draws the command bar of pane p. A submitted line runs
// at the start of the next frame (runCommandBar), with the input handling,
// not in the middle of the layout. Esc cancels the line that runs; when the
// bar loses the focus, the line runs on.
func (u *Window) layoutCommandBar(gtx layout.Context, p paneParts) layout.Dimensions {
	tv := p.tv
	if !tv.cmdBar.Open {
		return layout.Dimensions{}
	}
	if tv.cmdRun.active() { // before the layout: no other frame may follow
		tv.cmdBar.Info = u.runInfo(tv.cmdRun, gtx.Now, tv.cmdBar.Info)
	}
	if s, ok := tv.cmdBar.Layout(gtx, u.th, i18n.T("Command:")); ok {
		tv.cmdLine, tv.cmdPending = s, true
		gtx.Execute(op.InvalidateCmd{})
	}
	if tv.cmdBar.Left() == widget.LeaveEscape {
		tv.cmdPending = false
		if tv.cmdRun.active() {
			u.cancelRun(tv, tv.cmdRun)
		}
	}
	if line, caret, ok := tv.cmdBar.Query(); ok {
		c := u.completeCmd(line, caret)
		tv.cmdQuery = cmdQuery{line: line, caret: caret, seq: tv.cmdBar.Seq(), c: c}
		u.suggestCmdPaths(&tv.cmdSug, c, p.l.Path, u.otherFolder(p.idx), p.l.Visibility())
		gtx.Execute(op.InvalidateCmd{})
	}
	tv.cmdBar.Info = u.runInfo(tv.cmdRun, gtx.Now, commandSyntax(tv.cmdBar.Text()))
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, tv.cmdBar.Height(gtx, u.th))}
}

// cmdQuery is a completion asked for by the command bar.
type cmdQuery struct {
	line  string
	caret int
	seq   int // InputBar.Seq when asked
	c     command.Completion
	dir   bool // for a path field (field Path): folders of line, not c
}

// cmdPathExts are the files to suggest for a path argument: all for one
// that may name files, else none.
func cmdPathExts(files bool) []string {
	if files {
		return app.AllFiles
	}
	return nil
}

// suggestCmdPaths shows completion c with s: with a path value its paths
// follow (relative to folder base, hidden ones as vis allows), listed in
// the background; without one at once.
func (u *Window) suggestCmdPaths(s *pathSuggest, c command.Completion, base, dest string, vis app.Visibility) {
	q := c.Path
	if q == nil {
		s.show(nil)
		return
	}
	if exts := cmdPathExts(q.Files); len(exts) != len(s.exts) {
		s.reset() // another kind of argument: list again
		s.exts = exts
	}
	if q.Var == "" {
		s.base = folderOf(base)
		u.suggest(s, q.Value, vis)
		return
	}
	// After {source} or {dest}: the entries of that folder, with the typed
	// rest as an absolute path (no drives, no base).
	dir := base
	if q.Var == "dest" {
		dir = dest
	}
	v := varValue(q)
	if app.IsPseudo(dir) || !strings.HasPrefix(v, `\`) && !strings.HasPrefix(v, "/") {
		s.show(nil)
		return
	}
	s.base = ""
	u.suggest(s, strings.TrimRight(dir, `\/`)+v, vis)
}

// varValue is the path typed after {source} or {dest}: right after it the
// entries of its folder are asked for.
func varValue(q *command.PathQuery) string {
	if q.Value == "" {
		return `\`
	}
	return q.Value
}

// otherFolder returns the folder of the lister beside pane idx, "" with
// one lister ({dest}).
func (u *Window) otherFolder(idx int) string {
	if !u.ws.Both() {
		return ""
	}
	return u.ws.Panes[1-idx].Lister().Path
}

// showCmdPaths shows the completions of the last query of the command bar
// with paths, the suggestions of cmdSug for its path value.
func (tv *tabView) showCmdPaths(paths []widget.Suggestion) {
	tv.cmdBar.SetCompletions(cmdCompletions(tv.cmdQuery.c, paths))
}

// cmdCompletions returns what the list of a command line shows for
// completion c: its items, then paths (the suggestions for its path
// value), with the part of the line they replace.
func cmdCompletions(c command.Completion, paths []widget.Suggestion) (from, to int, items []widget.Completion) {
	items = make([]widget.Completion, 0, len(c.Items)+len(paths))
	for _, it := range c.Items {
		items = append(items, widget.Completion{Text: it.Text, Label: it.Label})
	}
	from, to = c.From, c.To
	if q := c.Path; q != nil {
		from, to = q.From, q.To
		parent, _ := splitQuery(q.Value)
		if q.Var != "" {
			parent, _ = splitQuery(varValue(q))
		}
		for _, s := range paths {
			p, label := s.Path, s.Path
			if q.Var != "" {
				// Asked for as a full path: back to the part after the
				// placeholder.
				label = p[strings.LastIndexAny(p, `\/`)+1:]
				p = parent + label
			} else if parent != "" && strings.HasPrefix(p, parent) {
				label = p[len(parent):]
			}
			if !s.File && !strings.HasSuffix(p, `\`) && !strings.HasSuffix(p, "/") {
				p, label = p+`\`, label+`\`
			}
			items = append(items, widget.Completion{Text: command.PathValue(p, !s.File), Label: label})
		}
	}
	return from, to, items
}

// cursorLine returns the line of text that byte offset caret is in: its
// start and end (before the "\n").
func cursorLine(text string, caret int) (start, end int) {
	caret = min(max(caret, 0), len(text))
	start = strings.LastIndexByte(text[:caret], '\n') + 1
	end = len(text)
	if i := strings.IndexByte(text[caret:], '\n'); i >= 0 {
		end = caret + i
	}
	return start, end
}

// shiftCompletion returns completion c of a line moved by off bytes: the
// parts it replaces in the text the line starts at off in.
func shiftCompletion(c command.Completion, off int) command.Completion {
	c.From += off
	c.To += off
	if c.Path != nil {
		q := *c.Path
		q.From += off
		q.To += off
		c.Path = &q
	}
	return c
}

// commandSyntax is the syntax of the command that line starts with, "" if
// none is known.
func commandSyntax(line string) string {
	name, _, _ := strings.Cut(strings.TrimSpace(line), " ")
	return commands.Syntax(name)
}

// runCommandBar runs the line submitted in the command bar of pane p. On
// success the bar closes; an error shows below the input, which stays. While
// the last line still runs, Enter does nothing.
func (u *Window) runCommandBar(gtx layout.Context, p paneParts) {
	tv := p.tv
	if !tv.cmdPending {
		return
	}
	tv.cmdPending = false
	if tv.cmdBar.Open && tv.cmdRun.active() {
		return
	}
	line := strings.TrimSpace(tv.cmdLine)
	if line == "" {
		tv.cmdBar.Close()
		u.focusList = true
		return
	}
	if n := len(u.cmdHistory); n == 0 || u.cmdHistory[n-1] != line {
		u.cmdHistory = append(u.cmdHistory, line)
		if len(u.cmdHistory) > cmdHistoryLen {
			u.cmdHistory = slices.Delete(u.cmdHistory, 0, len(u.cmdHistory)-cmdHistoryLen)
		}
	}
	tv.cmdBar.History = u.cmdHistory
	tv.cmdBar.Hint = "" // of the line before
	run := &cmdRun{start: gtx.Now, waiting: true}
	tv.cmdRun = run
	done := func(err error) { u.commandBarDone(tv, p.l, run, line, err) }
	if err := u.runCommandOn(gtx, cmdTarget{p: p, via: viaCommandLine, run: run}, line, done); !errors.Is(err, errPending) {
		done(err) // else the bar stays open until the background check ends
	}
}

// commandBarDone ends line run of the command bar of tv with outcome err: an
// error shows below the input, which stays; success closes the bar. If the
// bar was closed meanwhile (and maybe opened again), an error shows in the
// tab of l, the lister of the bar.
func (u *Window) commandBarDone(tv *tabView, l *app.Lister, run *cmdRun, line string, err error) {
	defer u.invalidate()
	run.waiting = false
	open := tv.cmdBar.Open && tv.cmdRun == run
	if err != nil {
		if open {
			tv.cmdBar.Hint = i18n.ErrText(err)
		} else if !isDisabled(err) { // closed while the check ran
			u.tabError(l, i18n.T("Command failed"), line+"\n"+i18n.ErrText(err))
		}
		return
	}
	if !open {
		return // closed while the check ran: leave the focus where it is
	}
	tv.cmdBar.Close()
	// Back to the list, unless the command moved the focus elsewhere (the
	// rename editor ends when it loses the focus).
	if !tv.crumb.Editing && !u.tree.focusReq && !tv.pattern.Open && !tv.list.Renaming() {
		u.focusList = true
	}
}

package ui

import (
	"image"
	"slices"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// tabQuestion is a question of one tab (U3b): a dialog over that tab only,
// with the questions of the tab waiting behind it. Other tabs and the other
// lister stay usable; the tab can be left and the question waits.
type tabQuestion struct {
	dlg   widget.Dialog
	done  func(widget.DialogResult)
	key   any // the job question shown (U3d), nil for other questions
	queue []queuedDialog
}

// copyDialog sets the fields of dst that a caller of ask fills from d; the
// state of dst (editor, buttons) stays.
func copyDialog(dst *widget.Dialog, d widget.Dialog) {
	dst.Title, dst.Text, dst.Buttons = d.Title, d.Text, d.Buttons
	dst.Cancel, dst.Option, dst.Checked, dst.Input = d.Cancel, d.Option, d.Checked, false
	dst.OptionKey, dst.OnOption, dst.Validate = d.OptionKey, d.OnOption, d.Validate
	dst.AllMods, dst.Options, dst.Body = d.AllMods, d.Options, d.Body
	dst.MarkBlanks = d.MarkBlanks
	dst.OptionColumns, dst.OnOptions, dst.Note = d.OptionColumns, d.OnOptions, d.Note
}

// tabOpen reports whether l is a tab of a pane.
func (u *Window) tabOpen(l *app.Lister) bool {
	for _, p := range u.ws.Panes {
		if p.Index(l) >= 0 {
			return true
		}
	}
	return false
}

// tabAsking reports whether tab l shows a question.
func (u *Window) tabAsking(l *app.Lister) bool {
	if l == nil {
		return false
	}
	tv, ok := u.views[l]
	return ok && tv.ask.dlg.IsOpen()
}

// inFront reports whether a question of tab l may take the focus at once:
// l is the current tab of the active lister, and no panel, window dialog
// or menu has the user's attention.
func (u *Window) inFront(l *app.Lister) bool {
	return u.lister() == l && !u.panelShown() && !u.dlg.IsOpen() && !u.menu.IsOpen()
}

// askTab asks d in tab l with button def selected; done (may be nil) gets
// the result, with the cancel button if the tab is closed first. While the
// tab asks something else, d waits for it. Without the tab it is a window
// dialog.
func (u *Window) askTab(l *app.Lister, d widget.Dialog, def int, done func(widget.DialogResult)) {
	u.askTabKey(l, nil, d, def, done)
}

// askTabKey is askTab for the job question key (U3d): withdrawTab takes it
// back, and closing the tab drops it without an answer (the job asks again
// in the window).
func (u *Window) askTabKey(l *app.Lister, key any, d widget.Dialog, def int, done func(widget.DialogResult)) {
	if l == nil || !u.tabOpen(l) {
		u.ask(d, def, done)
		return
	}
	q := &u.view(l).ask
	if q.dlg.IsOpen() {
		q.queue = append(q.queue, queuedDialog{d: d, def: def, done: done, key: key})
		return
	}
	u.showTabQuestion(l, q, queuedDialog{d: d, def: def, done: done, key: key})
}

// withdrawTab takes the job question key of tab l back without an answer:
// closes it if open (the next question of the tab follows) or drops it
// from the queue.
func (u *Window) withdrawTab(l *app.Lister, key any) {
	tv, ok := u.views[l]
	if !ok || key == nil {
		return
	}
	q := &tv.ask
	if q.dlg.IsOpen() && q.key == key {
		q.dlg.Close()
		q.done, q.key = nil, nil
		if u.lister() == l {
			u.focusList = true
		}
		u.nextTabQuestion(l, q)
		return
	}
	q.queue = slices.DeleteFunc(q.queue, func(n queuedDialog) bool { return n.key == key })
}

// nextTabQuestion shows the next waiting question of tab l, if any and the
// tab shows none.
func (u *Window) nextTabQuestion(l *app.Lister, q *tabQuestion) {
	if !q.dlg.IsOpen() && len(q.queue) > 0 {
		n := q.queue[0]
		q.queue = q.queue[1:]
		u.showTabQuestion(l, q, n)
	}
}

// tabError shows a message with an OK button in tab l (U3c), after the
// questions of the tab; without the tab it is a window dialog (showError).
func (u *Window) tabError(l *app.Lister, title, text string) {
	u.askTab(l, widget.Dialog{Title: title, Text: text, Buttons: []string{i18n.T("OK")}}, 0, nil)
}

// cmdError shows "Command failed" for line on target x: in its tab, from
// the folder tree in the window, as from a button of a panel, which hides
// the tabs.
func (u *Window) cmdError(x cmdTarget, line string, err error) {
	text := line + "\n" + i18n.ErrText(err)
	if x.tree || x.via == viaButton && u.panelShown() {
		u.showError(i18n.T("Command failed"), text)
		return
	}
	u.tabError(x.p.l, i18n.T("Command failed"), text)
}

// showTabQuestion opens n in tab l.
func (u *Window) showTabQuestion(l *app.Lister, q *tabQuestion, n queuedDialog) {
	copyDialog(&q.dlg, n.d)
	q.dlg.NoTab = true // Tab is a key of the list (Focus OTHER)
	q.dlg.NoFocus = !u.inFront(l)
	q.done, q.key = n.done, n.key
	q.dlg.Show(n.def)
}

// tabDialogsUpdate delivers the answers of the questions of the tabs and
// runs the keys that leave a tab (Tab …, Focus …) pressed in a question.
// It polls every open question in every frame: the router only gives the
// focus to tags it has seen before.
func (u *Window) tabDialogsUpdate(gtx layout.Context) {
	pass := u.passBindings()
	for i, pane := range u.ws.Panes {
		for _, l := range pane.Tabs {
			tv, ok := u.views[l]
			if !ok || !tv.ask.dlg.IsOpen() {
				continue
			}
			q := &tv.ask
			r, answered := q.dlg.Update(gtx)
			if !answered {
				u.passKeys(gtx, paneParts{idx: i, l: l, tv: tv, pv: &u.panes[i]}, q, pass)
				continue
			}
			u.answerTab(l, q, r)
		}
	}
}

// answerTab gives result r to the caller of the question of tab l and
// shows the next one of the tab.
func (u *Window) answerTab(l *app.Lister, q *tabQuestion, r widget.DialogResult) {
	done := q.done
	q.done, q.key = nil, nil
	if u.lister() == l {
		u.focusList = true // back to the list, or to the next question
	}
	if done != nil {
		done(r)
	}
	u.nextTabQuestion(l, q) // before jobsChanged: waiting questions first
	u.jobsChanged()
}

// cancelTab ends the questions of tab l with their cancel buttons, the
// open one first; it is called before the tab goes. Job questions end
// without an answer: their jobs ask again in the window (U3d), once the
// tab is gone.
func (u *Window) cancelTab(l *app.Lister) {
	tv, ok := u.views[l]
	if !ok {
		return
	}
	q := &tv.ask
	jobs := false
	for q.dlg.IsOpen() {
		q.dlg.Close()
		done := q.done
		jobs = jobs || q.key != nil
		if q.key != nil {
			done = nil
		}
		q.done, q.key = nil, nil
		if done != nil {
			done(widget.DialogResult{Button: q.dlg.Cancel})
		}
		if len(q.queue) > 0 {
			n := q.queue[0]
			q.queue = q.queue[1:]
			copyDialog(&q.dlg, n.d)
			q.dlg.NoFocus = true
			q.done, q.key = n.done, n.key
			q.dlg.Show(n.def)
		}
	}
	for id, a := range u.jobs.tabAsks {
		if a.l == l {
			delete(u.jobs.tabAsks, id)
		}
	}
	u.jobsChanged()
	if jobs {
		u.post(u.jobsChanged) // after the tab is gone (session.go drops views first)
	}
}

// dropView drops the UI state of tab l, which is closed: its questions end
// with their cancel buttons.
func (u *Window) dropView(l *app.Lister) {
	u.cancelTab(l)
	delete(u.views, l)
}

// passBindings are the bindings of the list that also work while a
// question of the tab has the focus: they leave the tab or the lister.
func (u *Window) passBindings() []binding {
	var out []binding
	for _, b := range u.keys.list {
		c, err := command.Parse(b.line)
		if err != nil {
			continue
		}
		switch strings.ToLower(c.Name) {
		case "tab":
			out = append(out, b)
		case "focus":
			if !hasFlag(c, "PATH") {
				out = append(out, b)
			}
		}
	}
	return out
}

// passKeys runs the keys of pass pressed in question q of the tab of p.
func (u *Window) passKeys(gtx layout.Context, p paneParts, q *tabQuestion, pass []binding) {
	if len(pass) == 0 {
		return
	}
	filters := bindingFilters(q.dlg.Tag(), pass)
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			return
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			if line, ok := lookupBinding(pass, e); ok {
				u.runBinding(gtx, p, line)
			}
		}
	}
}

// layoutTabQuestion draws the question of the tab of p over r (the tab
// without its tab bar and status bar).
func (u *Window) layoutTabQuestion(gtx layout.Context, p paneParts, r image.Rectangle) {
	if !p.tv.ask.dlg.IsOpen() || r.Empty() {
		return
	}
	st := op.Offset(r.Min).Push(gtx.Ops)
	defer st.Pop()
	cl := clip.Rect{Max: r.Size()}.Push(gtx.Ops)
	defer cl.Pop()
	dgtx := gtx
	dgtx.Constraints = layout.Exact(r.Size())
	p.tv.ask.dlg.Layout(dgtx, u.th)
}

// hasFlag reports whether call c has the bare word flag (any case).
func hasFlag(c command.Call, flag string) bool {
	for _, a := range c.Args {
		if a.Key == "" && !a.Quoted && strings.EqualFold(a.Value, flag) {
			return true
		}
	}
	return false
}

// questionBlocked are the commands that work on the folder or the entries
// of their tab: a tab with a question does not run them.
var questionBlocked = map[string]bool{
	"clipboard": true, "column": true, "commandline": true, "contextmenu": true, "copy": true,
	"createfolder": true, "cursor": true, "delete": true, "favorite": true, "filter": true,
	"filterpreset": true, "go": true, "move": true, "open": true, "preset": true, "rename": true,
	"restore": true, "run": true, "search": true, "select": true, "set": true, "sizes": true,
}

// questionFreeSet are the arguments of Set that, given alone, a tab with a
// question runs too: the second lister and the viewer belong to the window.
var questionFreeSet = []string{"DUAL", "VIEWER", "VIEWERMODE"}

// blockedByQuestion reports whether line may not run on x: the tab of x
// shows a question and the command works on its folder or entries.
// Commands of the window (Tab, Focus, Settings, …) stay free, also
// Favorite MANAGE, Set with one of DUAL, VIEWER and VIEWERMODE alone,
// PANEL CLOSE of Search, Filter and Rename, and Focus other than PATH.
func (u *Window) blockedByQuestion(x cmdTarget, line string) bool {
	if !u.tabAsking(x.p.l) {
		return false
	}
	c, err := command.Parse(line)
	if err != nil {
		return false // Run reports it
	}
	name := strings.ToLower(c.Name)
	switch {
	case name == "focus":
		return hasFlag(c, "PATH")
	case name == "favorite" && hasFlag(c, "MANAGE"):
		return false
	case name == "set" && len(c.Args) == 1 && slices.Contains(questionFreeSet, c.Args[0].Key):
		return false
	case (name == "search" || name == "filter" || name == "rename") && hasFlag(c, "PANEL") && hasFlag(c, "CLOSE"):
		return false
	}
	return questionBlocked[name]
}

// nextQuestion returns the next tab with a question after the current tab
// of the active lister, round, then in the other lister if it is shown.
func (u *Window) nextQuestion() (pane, tab int, ok bool) {
	ws := u.ws
	for _, i := range []int{ws.Active, 1 - ws.Active} {
		if !ws.Visible(i) {
			continue
		}
		p := ws.Panes[i]
		n := len(p.Tabs)
		start := 0
		if i == ws.Active {
			start = p.Current + 1
		}
		for k := range n {
			t := (start + k) % n
			if u.tabAsking(p.Tabs[t]) {
				return i, t, true
			}
		}
	}
	return 0, 0, false
}

// gotoQuestion makes the next tab with a question current and active, and
// gives its question the focus.
func (u *Window) gotoQuestion() bool {
	i, t, ok := u.nextQuestion()
	if !ok {
		return false
	}
	u.ws.SelectTab(i, t)
	u.ws.SetActive(i)
	u.focusList = true // the question takes it (Layout)
	return true
}

// askTab is the tab that asks the questions of the jobs the command starts
// (U3d): its target tab; nil from the folder tree (the window asks).
func (c *cmdCtx) askTab() *app.Lister {
	if c.tree {
		return nil
	}
	return c.p.l
}

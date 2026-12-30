package ui

import (
	"errors"
	"fmt"
	"strings"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// searchCmd is the name of the command Search.
const searchCmd = "Search"

// registerSearchCommand registers Search: a recursive search below a
// folder whose hits are listed in a tab (app.SearchFS). The location of the
// tab is the whole search, so F5, Back and Forward and the session run it
// again.
func registerSearchCommand(r *command.Registry[*cmdCtx]) {
	args := flags("NEWTAB", "HERE", "STOP", "PANEL", "CLOSE", "CASE")
	args = append(args, command.ArgSpec{Name: "CONTAINS", Kind: command.String})
	args = append(args, command.ArgSpec{Name: "FROM", Kind: command.Path})
	for _, k := range app.FilterKeys {
		args = append(args, command.ArgSpec{Name: k, Kind: command.String, Suggest: filterSuggest(k)})
	}
	r.Register(command.Spec[*cmdCtx]{
		Name:       searchCmd,
		Args:       args,
		Positional: "NAME",
		CheckArgs: func(a command.Args) error {
			_, err := searchFilter(a, true)
			return err
		},
		Run:     runSearch,
		Enabled: searchEnabled,
	})
}

// searchFilter returns the criteria of Search a and checks the flags. With
// check (CheckArgs), values with placeholders are not parsed.
func searchFilter(a command.Args, check bool) (app.AdvFilter, error) {
	given := a.Has("FROM") || a.Has("CONTAINS") || a.Has("CASE")
	for _, k := range app.FilterKeys {
		given = given || a.Has(k)
	}
	switch {
	case a.Has("PANEL") || a.Has("STOP"):
	case a.Has("CASE") && !a.Has("CONTAINS"):
		return app.AdvFilter{}, fmt.Errorf("%s: CASE needs CONTAINS", searchCmd)
	case a.Has("CONTAINS") && a.String("CONTAINS") == "":
		return app.AdvFilter{}, fmt.Errorf("%s: CONTAINS needs a text", searchCmd)
	}
	switch {
	case a.Has("PANEL"):
		if given || a.Has("NEWTAB") || a.Has("HERE") || a.Has("STOP") {
			return app.AdvFilter{}, fmt.Errorf("%s: PANEL takes only CLOSE", searchCmd)
		}
		return app.AdvFilter{}, nil
	case a.Has("CLOSE"):
		return app.AdvFilter{}, fmt.Errorf("%s: CLOSE needs PANEL", searchCmd)
	case a.Has("STOP"):
		if given || a.Has("NEWTAB") || a.Has("HERE") {
			return app.AdvFilter{}, fmt.Errorf("%s: STOP takes nothing else", searchCmd)
		}
		return app.AdvFilter{}, nil
	case a.Has("NEWTAB") && a.Has("HERE"):
		return app.AdvFilter{}, fmt.Errorf("%s: NEWTAB and HERE exclude each other", searchCmd)
	}
	var f app.AdvFilter
	for _, k := range app.FilterKeys {
		if !a.Has(k) {
			continue
		}
		v := a.String(k)
		if check && strings.Contains(v, "{") {
			continue // a placeholder, expanded when the command runs
		}
		if err := f.Set(k, v); err != nil {
			return app.AdvFilter{}, errors.New(searchCmd + " " + err.Error())
		}
	}
	return f, nil
}

// searchFrom is where Search a starts in the lister l: FROM (relative to
// the folder of l), else the folder of l, the folder of the search it shows.
// "" if there is none (This PC, the recycle bin).
func searchFrom(l *app.Lister, a command.Args) (string, error) {
	return resolveFrom(l, a.Marked("FROM"))
}

// resolveFrom is the folder a search with FROM=from starts in, in the lister
// l (see searchFrom), typed as in the path bar (app.TypedPath, expandIn);
// "" if from is empty and l shows no folder.
func resolveFrom(l *app.Lister, from string) (string, error) {
	base := folderOf(l.Path)
	path := app.TypedPath(expandIn(base, from))
	if path == "" {
		return base, nil
	}
	full, ok := winpath.Resolve(base, path)
	if !ok {
		return "", notFull(from)
	}
	return full, nil
}

// searchEnabled: STOP only while a search runs; without FROM a search
// needs a folder to start in.
func searchEnabled(c *cmdCtx, a command.Args) error {
	l := c.p.l
	if a.Has("PANEL") {
		return nil // the panel takes a folder of its own
	}
	if a.Has("STOP") {
		if !app.IsSearch(l.LoadingPath()) {
			return notHere(searchCmd + " STOP")
		}
		return nil
	}
	if !a.Has("FROM") && folderOf(l.Path) == "" {
		return notHere(searchCmd)
	}
	return nil
}

func runSearch(c *cmdCtx, a command.Args) error {
	l := c.p.l
	f, err := searchFilter(a, false)
	if err != nil {
		return err
	}
	if a.Has("PANEL") {
		if a.Has("CLOSE") {
			c.u.closeSearchPanel(c.p)
		} else {
			c.u.openSearchPanel(c.p)
		}
		return nil
	}
	if a.Has("STOP") {
		l.StopLoading()
		return nil
	}
	from, err := searchFrom(l, a)
	if err != nil {
		return fmt.Errorf("%s: FROM: %w", searchCmd, err)
	}
	if from == "" {
		if a.Has("FROM") {
			return fmt.Errorf("%s: %w", searchCmd, i18n.Errorf("FROM must be a folder: %s", a.String("FROM")))
		}
		return fmt.Errorf("%s: %w", searchCmd, i18n.Errorf("no folder to search in here; give FROM"))
	}
	path, err := searchPath(l, app.SearchQuery{From: from, Filter: f, Contains: a.String("CONTAINS"), Case: a.Has("CASE")})
	if err != nil {
		return err
	}
	newTab := c.u.settings.Tabs.SearchPlace() == app.SearchNewTab
	switch {
	case a.Has("NEWTAB"):
		newTab = true
	case a.Has("HERE"):
		newTab = false
	}
	cur := c.u.ws.Panes[c.p.idx].Current
	if t := c.tabIndex(); t >= 0 {
		cur = t
	}
	c.u.startSearch(c.p.idx, cur, l, path, newTab)
	return nil
}

// searchPath is the location of the search q, with the hidden and system
// entries as l shows them; an error if its FROM is no folder path.
func searchPath(l *app.Lister, q app.SearchQuery) (string, error) {
	q.Vis = l.Visibility()
	path := app.FormatSearchPath(q)
	if _, err := app.ParseSearchPath(path); err != nil {
		return "", err
	}
	return path, nil
}

// startSearch shows the search at path in l, tab t of pane i, or with newTab
// in a new tab after it; it returns the lister that shows the search (nil if
// there is no new tab) and gives it the focus.
func (u *Window) startSearch(i, t int, l *app.Lister, path string, newTab bool) *app.Lister {
	if newTab {
		l = u.duplicateTabAfter(i, t, t)
		if l == nil {
			return nil
		}
		// The new tab shows all hits: the advanced filter of the tab it
		// came from would hide some without being part of the search.
		l.SetAdvFilter(app.AdvFilter{})
	}
	l.Navigate(path)
	u.focusList = true
	return l
}

// skippedText is the status bar text of n folders and files a search
// skipped, files of them files: "folders" while there are no files.
func skippedText(n, files int) string {
	if files > 0 {
		return i18n.Tf("%d skipped", n)
	}
	return i18n.N(n, "%d folder skipped", "%d folders skipped", n)
}

// showSkipped lists the folders and files the search of l could not read.
func (u *Window) showSkipped(l *app.Lister) {
	n, list := l.SearchSkipped()
	if n == 0 {
		return
	}
	lines := make([]string, len(list))
	for i, err := range list {
		lines[i] = i18n.ErrText(err)
	}
	text := strings.Join(lines, "\n")
	if n > len(list) {
		text += "\n" + i18n.Tf("… and %d more", n-len(list))
	}
	files := l.SearchSkippedFiles()
	what := i18n.T("These folders and files could not be read, the search went on without them:")
	switch files {
	case 0:
		what = i18n.T("These folders could not be read, the search went on without them:")
	case n:
		what = i18n.T("These files could not be read, the search went on without them:")
	}
	u.tabError(l, skippedText(n, files), what+"\n\n"+text)
}

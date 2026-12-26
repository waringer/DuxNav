package ui

import (
	"slices"
	"strings"

	"github.com/waringer/DuxNav/internal/command"
)

// Keys of command.ArgSpec.Suggest: the values suggestValues knows.
const (
	suggestSetting  = "setting"  // the options of a setting of Settings
	suggestPreset   = "preset"   // the names of the view presets
	suggestFilter   = "filter"   // the names of the named filters
	suggestRename   = "rename"   // the names of the rename presets
	suggestTabGroup = "tabgroup" // the names of the tab groups
	suggestToolbar  = "toolbar"  // the names of the toolbars
	suggestShow     = "show"     // the values of SHOW of Filter and Search
	suggestJob      = "job"      // the numbers of the jobs (jobCandidates)
)

// showValues are the values of SHOW of Filter and Search.
var showValues = []string{"all", "files", "folders"}

// filterSuggest returns the Suggest key of criterion k of Filter and
// Search: SHOW has fixed values, the others are free.
func filterSuggest(k string) string {
	if k == "SHOW" {
		return suggestShow
	}
	return ""
}

// suggestValues returns the values for q that start with its value (case
// ignored), from what is in memory: never the file system.
func (u *Window) suggestValues(q *command.ValueQuery) []string {
	var all []string
	switch q.Key {
	case suggestSetting:
		i := slices.IndexFunc(settingDefs, func(d settingDef) bool { return strings.EqualFold(d.path, q.Arg) })
		if i < 0 {
			return nil
		}
		d := settingDefs[i]
		values, _ := d.choices(&u.settings)
		all = append(slices.Clone(values), settingNext, settingPrev, settingCycle)
		if d.isBool() {
			all = append(all, switchArg...)
		}
	case suggestPreset:
		for _, p := range u.presets {
			all = append(all, p.Name)
		}
	case suggestFilter:
		for _, p := range u.filterPresets {
			all = append(all, p.name)
		}
	case suggestRename:
		for _, p := range u.renamePresets {
			all = append(all, p.name)
		}
	case suggestTabGroup:
		if u.groupsErr == nil {
			for _, g := range u.groups {
				all = append(all, g.Name)
			}
		}
	case suggestToolbar:
		for _, tb := range u.toolbarsState.bars {
			if tb.err == nil && tb.name != "" && !slices.ContainsFunc(all, func(n string) bool { return strings.EqualFold(n, tb.name) }) {
				all = append(all, tb.name)
			}
		}
	case suggestShow:
		all = showValues
	}
	prefix := strings.ToLower(q.Value)
	var out []string
	for _, v := range all {
		if strings.HasPrefix(strings.ToLower(v), prefix) && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}

// completeCmd returns the completions of commands for line at caret, with
// the values of a Suggest argument as items: quoted where the line needs
// it, followed by a space.
func (u *Window) completeCmd(line string, caret int) command.Completion {
	c := commands.Complete(line, caret)
	q := c.Values
	if q == nil {
		return c
	}
	c.From, c.To = q.From, q.To
	if q.Key == suggestJob {
		c.Items = append(c.Items, u.jobCandidates(line, q.Value)...)
		return c
	}
	for _, v := range u.suggestValues(q) {
		if v != "" {
			c.Items = append(c.Items, command.Candidate{Text: command.PathValue(v, false), Label: v})
		}
	}
	return c
}

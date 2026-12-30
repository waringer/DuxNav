package ui

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
)

// The values of Settings that step through the options of a setting, in the
// order of the panel: next and prev without wrapping around, cycle from
// the last option back to the first (for buttons).
const (
	settingNext  = "next"
	settingPrev  = "prev"
	settingCycle = "cycle"
)

// errSettingsLocked: settings.json could not be read, so nothing is saved.
var errSettingsLocked = errors.New(app.SettingsFile + " cannot be read, so settings cannot be changed")

// settingCmd is the name of the command Settings, which changes settings
// given by their paths (and else opens the panel, registerSettingsCommand).
const settingCmd = "Settings"

// settingPathArgs returns the arguments of Settings for the settings: one
// per setting of the panel, named by its path in settings.json.
func settingPathArgs() []command.ArgSpec {
	args := make([]command.ArgSpec, 0, len(settingDefs))
	for _, d := range settingDefs {
		a := command.ArgSpec{Name: d.path, Kind: command.String}
		switch {
		case d.isSwitch():
			a.Kind, a.Values = command.Enum, switchArg
		case !d.field:
			a.Suggest = suggestSetting
		}
		args = append(args, a)
	}
	return args
}

// settingArg is a setting given to Settings with its value.
type settingArg struct {
	def   settingDef
	value string
}

// settingArgs returns the settings a gives, in the order of settingDefs.
func settingArgs(a command.Args) []settingArg {
	var out []settingArg
	for _, d := range settingDefs {
		if a.Has(d.path) {
			out = append(out, settingArg{d, a.String(d.path)})
		}
	}
	return out
}

// settingItems returns the values of v (one, or a list a,b,c) in the
// spelling of values, the options of d; next and prev only alone.
func settingItems(d settingDef, values []string, v string) ([]string, error) {
	if strings.EqualFold(v, settingNext) || strings.EqualFold(v, settingPrev) || strings.EqualFold(v, settingCycle) {
		return []string{strings.ToLower(v)}, nil
	}
	if d.isBool() && slices.Contains(switchArg, strings.ToLower(v)) {
		return []string{strings.ToLower(v)}, nil
	}
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if i := slices.IndexFunc(values, func(o string) bool { return strings.EqualFold(o, p) }); i >= 0 {
			out = append(out, values[i])
			continue
		}
		if d.free != nil {
			if c, ok := d.free(p); ok {
				out = append(out, c)
				continue
			}
		}
		if d.field {
			return nil, fmt.Errorf(`%s %s: "%s": %s`, settingCmd, d.path, p, d.fieldHint.Error())
		}
		return nil, fmt.Errorf(`%s %s: "%s" is not one of %s`, settingCmd, d.path, p, strings.Join(quoted(values), ", "))
	}
	return out, nil
}

// quoted returns vs, each in quotes.
func quoted(vs []string) []string {
	out := make([]string, len(vs))
	for i, v := range vs {
		out[i] = quoteName(v)
	}
	return out
}

// stepOrder returns the options values in the order next and prev step
// through: as the panel lists them, but a number among other numbers where
// it belongs (a value of the file after the steps, such as 17 pt).
func stepOrder(values []string) []string {
	var out []string
	for _, v := range values {
		n, err := strconv.Atoi(v)
		if err != nil {
			out = append(out, v)
			continue
		}
		pos, last := -1, -1
		for i, o := range out {
			if m, err := strconv.Atoi(o); err == nil {
				last = i
				if m > n && pos < 0 {
					pos = i
				}
			}
		}
		if pos < 0 {
			pos = last + 1
			if last < 0 {
				pos = len(out)
			}
		}
		out = slices.Insert(out, pos, v)
	}
	return out
}

// errSettingEnd: next or prev at the end of the options.
var errSettingEnd = errors.New("at the end of the options")

// settingTarget returns the value setting d gets in s from v: a bool for a
// switch, else the option. errSettingEnd if next or prev has nowhere to go.
func settingTarget(u *Window, d settingDef, v string) (any, error) {
	s := &u.settings
	if d.external() && !d.extReady(u) {
		return nil, notHere(settingCmd + " " + d.path)
	}
	if d.isSwitch() {
		return switched(d.on(u), v), nil
	}
	values, _ := d.choices(s)
	items, err := settingItems(d, values, v)
	if err != nil {
		return nil, err
	}
	cur := d.get(s)
	switch items[0] {
	case "on", "off", "toggle": // only for isBool, see settingItems
		return strconv.FormatBool(switched(cur == "true", items[0])), nil
	case settingCycle:
		order := stepOrder(values)
		return order[(slices.Index(order, cur)+1)%len(order)], nil
	case settingNext, settingPrev:
		order := stepOrder(values)
		i := slices.Index(order, cur)
		if items[0] == settingNext {
			i++
		} else {
			i--
		}
		if i < 0 || i >= len(order) {
			return nil, errSettingEnd
		}
		return order[i], nil
	}
	if len(items) == 1 {
		return items[0], nil
	}
	i := slices.IndexFunc(items, func(o string) bool { return strings.EqualFold(o, cur) })
	return items[(i+1)%len(items)], nil
}

// settingTargets returns the values the settings of a get in s, in the
// order of settingDefs; an error if one of them cannot be set.
func settingTargets(u *Window, a command.Args) ([]settingArg, []any, error) {
	s := &u.settings
	sa := settingArgs(a)
	vs := make([]any, len(sa))
	for i, x := range sa {
		if x.def.enabled != nil && !x.def.enabled(s) || x.def.greyWhen != nil && x.def.greyWhen(u) {
			return nil, nil, notHere(settingCmd + " " + x.def.path)
		}
		v, err := settingTarget(u, x.def, x.value)
		if err != nil {
			return nil, nil, err
		}
		vs[i] = v
	}
	return sa, vs, nil
}

// settingEnabled: Settings with paths is grey where a setting has no effect with the
// others, and where next or prev is at the end of the options.
func settingEnabled(c *cmdCtx, a command.Args) error {
	_, _, err := settingTargets(c.u, a)
	switch {
	case errors.Is(err, errSettingEnd):
		return notHere(settingCmd)
	case errors.Is(err, command.ErrDisabled):
		return err
	}
	return nil // Run reports the others
}

// runSetting gives the settings of a their values, at once, and saves
// settings.json as the panel does; nothing changes if one of them cannot
// be set.
func runSetting(c *cmdCtx, a command.Args) error {
	u := c.u
	sa, vs, err := settingTargets(u, a)
	if err != nil {
		return err
	}
	if u.settingsDoc == nil && slices.ContainsFunc(sa, func(x settingArg) bool { return !x.def.external() }) {
		return errSettingsLocked
	}
	for i, x := range sa {
		switch v := vs[i].(type) {
		case bool:
			// An external switch always runs: on takes over the entries of
			// another copy, off removes what is left of them.
			if !x.def.external() && x.def.on(u) == v {
				continue
			}
		case string:
			if x.def.get(&u.settings) == v {
				continue
			}
		}
		u.setSetting(x.def, vs[i])
	}
	return nil
}

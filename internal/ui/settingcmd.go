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

// The values of Setting that step through the options of a setting, in the
// order of the panel, without wrapping around.
const (
	settingNext = "next"
	settingPrev = "prev"
)

// errSettingsLocked: settings.json could not be read, so nothing is saved.
var errSettingsLocked = errors.New(app.SettingsFile + " cannot be read, so settings cannot be changed")

// settingCmd is the name of the command Setting.
const settingCmd = "Setting"

// registerSettingCommand registers Setting: one argument per setting of the
// panel "Settings", named by its path in settings.json.
func registerSettingCommand(r *command.Registry[*cmdCtx]) {
	args := make([]command.ArgSpec, 0, len(settingDefs))
	for _, d := range settingDefs {
		a := command.ArgSpec{Name: d.path, Kind: command.String}
		if d.isSwitch() {
			a.Kind, a.Values = command.Enum, switchArg
		}
		args = append(args, a)
	}
	r.Register(command.Spec[*cmdCtx]{
		Name:      settingCmd,
		Args:      args,
		CheckArgs: checkSettingArgs,
		Run:       runSetting,
		Enabled:   settingEnabled,
	})
}

// settingArg is a setting given to Setting with its value.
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

// checkSettingArgs checks Setting without a context: a setting is given.
// The values are checked by Run: in Validate (keymap.json, toolbars.json)
// a placeholder stands for an example value, and the options of themes
// and fonts depend on what there is.
func checkSettingArgs(a command.Args) error {
	if len(settingArgs(a)) == 0 {
		return errors.New("a setting is missing, such as appearance.theme=light")
	}
	return nil
}

// settingItems returns the values of v (one, or a list a,b,c) in the
// spelling of values, the options of d; next and prev only alone.
func settingItems(d settingDef, values []string, v string) ([]string, error) {
	if strings.EqualFold(v, settingNext) || strings.EqualFold(v, settingPrev) {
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
			return nil, fmt.Errorf("%s %s: %q: %s", settingCmd, d.path, p, d.fieldHint)
		}
		return nil, fmt.Errorf("%s %s: %q is not one of %s", settingCmd, d.path, p, strings.Join(quoted(values), ", "))
	}
	return out, nil
}

// quoted returns vs, each in quotes.
func quoted(vs []string) []string {
	out := make([]string, len(vs))
	for i, v := range vs {
		out[i] = strconv.Quote(v)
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
func settingTarget(s *app.Settings, d settingDef, v string) (any, error) {
	if d.isSwitch() {
		return switched(d.isOn(s), v), nil
	}
	values, _ := d.choices(s)
	items, err := settingItems(d, values, v)
	if err != nil {
		return nil, err
	}
	cur := d.get(s)
	switch items[0] {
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
func settingTargets(s *app.Settings, a command.Args) ([]settingArg, []any, error) {
	sa := settingArgs(a)
	vs := make([]any, len(sa))
	for i, x := range sa {
		if x.def.enabled != nil && !x.def.enabled(s) {
			return nil, nil, notHere(settingCmd + " " + x.def.path)
		}
		v, err := settingTarget(s, x.def, x.value)
		if err != nil {
			return nil, nil, err
		}
		vs[i] = v
	}
	return sa, vs, nil
}

// settingEnabled: Setting is grey where a setting has no effect with the
// others, and where next or prev is at the end of the options.
func settingEnabled(c *cmdCtx, a command.Args) error {
	_, _, err := settingTargets(&c.u.settings, a)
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
	if u.settingsDoc == nil {
		return errSettingsLocked
	}
	sa, vs, err := settingTargets(&u.settings, a)
	if err != nil {
		return err
	}
	for i, x := range sa {
		switch v := vs[i].(type) {
		case bool:
			if x.def.isOn(&u.settings) == v {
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

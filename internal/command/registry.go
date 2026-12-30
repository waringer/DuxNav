package command

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/waringer/DuxNav/internal/i18n"
)

// Kind is the type of an argument value.
type Kind uint8

const (
	String Kind = iota
	Path        // a non-empty path
	Enum        // one of ArgSpec.Values, case-insensitive
	Int
	Flag // a bare word without value
)

// ArgSpec describes one argument of a command.
type ArgSpec struct {
	Name   string // upper case, e.g. "PATH"
	Kind   Kind
	Values []string // Enum: the allowed values
	Files  bool     // Path: the value may name a file, not only a folder
	// Raw keeps the value as written: its braces are not placeholders of
	// the line (e.g. a rename pattern with placeholders of its own).
	Raw bool
	// Placeholders are what Complete suggests after an open { in a Raw
	// value, instead of the placeholders of the line. It is called each
	// time, as their labels have the language of the interface.
	Placeholders func() []Candidate
	// Suggest names values the owner of the registry knows (e.g. the names
	// of its presets): Complete asks for them through Completion.Values
	// after KEY=. They are not checked; any value is taken.
	Suggest string
}

// Spec describes a command.
type Spec[C Context] struct {
	Name string
	Args []ArgSpec
	// Positional names the argument that takes positional values (they may
	// repeat); empty if the command takes none.
	Positional string
	// CheckArgs reports arguments that do not go together, e.g. two that
	// exclude each other, or nil. It needs no context: Bind, Run, Check
	// and Validate (a line of keymap.json) call it after the arguments are
	// bound. Values with placeholders are unexpanded in Validate, so it
	// checks which arguments are given, not their values.
	CheckArgs func(a Args) error
	Run       func(c C, a Args) error
	// Enabled reports why the command with arguments a has nothing to do in
	// c (an error wrapping ErrDisabled), or nil; a nil Enabled means always.
	// It decides about greying out menu items too, so it must be cheap and
	// never block (no file system).
	Enabled func(c C, a Args) error
	// Checked tells whether the command with arguments a would change
	// nothing in c because what it sets already holds: a menu item or a
	// toolbar button with the line shows a check mark or is drawn on. nil
	// means never. Like Enabled it must be cheap and never block.
	Checked func(c C, a Args) bool
	// Each names the flag that binds the line once per item of the
	// context (e.g. "EACH"): the placeholders of each binding stand for
	// that item alone (Args.Each). Empty if the command has none.
	Each string
}

// Args are the checked arguments of a call, by upper-case name.
type Args struct {
	vals   map[string][]string
	marked map[string][]string // vals with marks (Marked)
	// each are the arguments per item when the Each flag was given; the
	// receiver holds those of the first item.
	each []Args
}

// Each returns the arguments per item if the line has the Each flag of
// its command, else a itself.
func (a Args) Each() []Args {
	if a.each != nil {
		return a.each
	}
	return []Args{a}
}

// Has reports whether argument name was given.
func (a Args) Has(name string) bool { _, ok := a.vals[name]; return ok }

// String returns the (first) value of argument name, "" if not given. Enum
// values come in the spelling of the spec.
func (a Args) String(name string) string {
	if v := a.vals[name]; len(v) > 0 {
		return v[0]
	}
	return ""
}

// Len returns the number of arguments given.
func (a Args) Len() int { return len(a.vals) }

// Values returns all values of argument name (positional values).
func (a Args) Values(name string) []string { return a.vals[name] }

// Int returns the value of Int argument name, 0 if not given.
func (a Args) Int(name string) int {
	n, _ := strconv.Atoi(a.String(name))
	return n
}

// ErrDisabled is returned when a command cannot run in its context.
var ErrDisabled = i18n.Errorf("not available here")

// Registry holds the commands that run in contexts of type C.
type Registry[C Context] struct {
	specs map[string]*Spec[C]
}

// Register adds s; a name registered twice panics.
func (r *Registry[C]) Register(s Spec[C]) {
	if r.specs == nil {
		r.specs = map[string]*Spec[C]{}
	}
	k := strings.ToLower(s.Name)
	if _, dup := r.specs[k]; dup {
		panic("command: " + s.Name + " registered twice")
	}
	r.specs[k] = &s
}

// Lookup returns the command called name, ignoring case.
func (r *Registry[C]) Lookup(name string) (*Spec[C], bool) {
	s, ok := r.specs[strings.ToLower(name)]
	return s, ok
}

// Names returns the names of all commands, sorted.
func (r *Registry[C]) Names() []string {
	out := make([]string, 0, len(r.specs))
	for _, s := range r.specs {
		out = append(out, s.Name)
	}
	slices.Sort(out)
	return out
}

// Bind looks up the command of call, replaces the placeholders from ctx and
// checks the arguments against the spec.
func (r *Registry[C]) Bind(ctx Context, call Call) (*Spec[C], Args, error) {
	return r.bind(ctx, call, false, true)
}

// bind is Bind; lax skips the check of values that contain placeholders
// (Validate: their values are only known when the line runs). With the
// Each flag of the command the line is bound per item of ctx; all false
// binds the first item only (Check, every frame: enough to know whether
// the line runs).
func (r *Registry[C]) bind(ctx Context, call Call, lax, all bool) (*Spec[C], Args, error) {
	s, ok := r.Lookup(call.Name)
	if !ok {
		return nil, Args{}, errAt(call.Line, strings.Index(call.Line, call.Name), `unknown command "%s"`, call.Name)
	}
	if s.Each == "" || !hasFlag(call, s.Each) {
		args, err := bindArgs(s, ctx, call, lax)
		return s, args, err
	}
	items := ctx.Items()
	if len(items) == 0 {
		return nil, Args{}, Disabled(s.Name + " " + s.Each)
	}
	if !all {
		items = items[:1]
	}
	each := make([]Args, len(items))
	for i, item := range items {
		a, err := bindArgs(s, itemCtx{ctx, item}, call, lax)
		if err != nil {
			return nil, Args{}, err
		}
		each[i] = a
	}
	first := each[0]
	first.each = each
	return s, first, nil
}

// hasFlag reports whether call has the bare word flag (any case).
func hasFlag(call Call, flag string) bool {
	for _, a := range call.Args {
		if a.Key == "" && !a.Quoted && strings.EqualFold(a.Value, flag) {
			return true
		}
	}
	return false
}

// itemCtx is the context of one item of a line with the Each flag: its
// items are that one item, the rest comes from the line's context.
type itemCtx struct {
	Context
	item string
}

func (c itemCtx) Items() []string { return []string{c.item} }

// Virtual passes the location of the line's context on.
func (c itemCtx) Virtual() bool { return virtual(c.Context) }

// Answer passes the answers of the line's context on.
func (c itemCtx) Answer(label string) (string, bool) {
	if an, ok := c.Context.(Answerer); ok {
		return an.Answer(label)
	}
	return "", false
}

// bindArgs replaces the placeholders of call from ctx and checks its
// arguments against s (see bind).
func bindArgs[C Context](s *Spec[C], ctx Context, call Call, lax bool) (Args, error) {
	args := Args{vals: map[string][]string{}, marked: map[string][]string{}}
	for _, a := range call.Args {
		key := a.Key
		var spec *ArgSpec
		if key == "" && !a.Quoted {
			if as := s.arg(a.Value); as != nil && as.Kind == Flag {
				spec, key = as, as.Name
			}
		}
		if spec == nil && key != "" {
			if spec = s.arg(key); spec == nil {
				return Args{}, errAt(call.Line, a.Pos, "unknown argument %s for %s", key, s.Name)
			}
			key = spec.Name // in the spelling of the spec, e.g. appearance.theme
		}
		if spec == nil { // positional
			if s.Positional == "" {
				return Args{}, errAt(call.Line, a.Pos, "unknown argument %s for %s", a.Value, s.Name)
			}
			spec, key = s.arg(s.Positional), s.Positional
		} else if args.Has(key) && key != s.Positional {
			// Not for the positional argument: by name it is one more
			// value, in any order ("ARGS=x {sel}" binds as "{sel} ARGS=x").
			return Args{}, errAt(call.Line, a.Pos, "%s given twice", key)
		}
		if spec.Kind == Flag {
			if a.Key != "" {
				return Args{}, errAt(call.Line, a.Pos, "%s takes no value", key)
			}
			args.vals[key] = nil
			continue
		}
		vals := []string{a.Value}
		if !spec.Raw {
			var err error
			if vals, err = expandMarked(ctx, call.Line, a); err != nil {
				return Args{}, err
			}
		}
		args.marked[key] = append(args.marked[key], vals...)
		for _, v := range vals {
			if !spec.Raw {
				v = Unmark(v)
			}
			if lax && !spec.Raw && hasPlaceholder(a.Value) {
				args.vals[key] = append(args.vals[key], v)
				continue
			}
			v, err := check(spec, v)
			if err != nil {
				return Args{}, errAt(call.Line, a.Pos, "%s: %v", key, err)
			}
			args.vals[key] = append(args.vals[key], v)
		}
	}
	if s.CheckArgs != nil {
		if err := s.CheckArgs(args); err != nil {
			return Args{}, err
		}
	}
	return args, nil
}

// Run parses line and runs its command in c.
func (r *Registry[C]) Run(c C, line string) error {
	s, args, err := r.prepare(c, line, true)
	if err != nil {
		return err
	}
	return s.Run(c, args)
}

// Check does what Run does without running the command: it reports a
// syntax or argument error, the error of Enabled (wrapping ErrDisabled), or
// nil if the command would run.
func (r *Registry[C]) Check(c C, line string) error {
	_, _, err := r.prepare(c, line, false)
	return err
}

// Checked tells whether line already holds in c (Spec.Checked); false for
// a line that does not bind (also one waiting for a prompt) and for a
// command without Checked. Enabled is not asked: a disabled item may still
// show what holds.
func (r *Registry[C]) Checked(c C, line string) bool {
	call, err := Parse(line)
	if err != nil {
		return false
	}
	s, args, err := r.bind(c, call, false, false)
	if err != nil || s.Checked == nil {
		return false
	}
	return s.Checked(c, args)
}

// Validate checks line without a lister, e.g. a line of keymap.json: its
// syntax, the command and argument names, the values without placeholders
// and CheckArgs. Placeholders are replaced from fixed example values, so an
// unknown placeholder is reported; what only Run or Enabled checks is not.
func (r *Registry[C]) Validate(line string) error {
	call, err := Parse(line)
	if err != nil {
		return err
	}
	_, _, err = r.bind(validateCtx{}, call, true, true)
	return err
}

// validateCtx is the Context of Validate: example paths and an answer to
// every prompt.
type validateCtx struct{}

func (validateCtx) Source() string                     { return filepath.FromSlash("/source") }
func (validateCtx) Dest() (string, bool)               { return filepath.FromSlash("/dest"), true }
func (validateCtx) Items() []string                    { return []string{filepath.FromSlash("/source/item.txt")} }
func (validateCtx) Answer(label string) (string, bool) { return "answer", true } //i18n:skip an example, never shown

// hasPlaceholder reports whether v contains a placeholder ("{{" is none).
func hasPlaceholder(v string) bool {
	return strings.Contains(strings.ReplaceAll(v, "{{", ""), "{")
}

// prepare parses and binds line and asks Enabled; all is as in bind.
func (r *Registry[C]) prepare(c C, line string, all bool) (*Spec[C], Args, error) {
	call, err := Parse(line)
	if err != nil {
		return nil, Args{}, err
	}
	s, args, err := r.bind(c, call, false, all)
	if err != nil {
		return nil, Args{}, err
	}
	if s.Enabled != nil {
		if err := s.Enabled(c, args); err != nil {
			return nil, Args{}, err
		}
	}
	return s, args, nil
}

// Disabled returns the error of a command that has nothing to do: cmd
// names it, e.g. "Tab CLOSE: not available here".
func Disabled(cmd string) error { return fmt.Errorf("%s: %w", cmd, ErrDisabled) }

// Quote makes s one value of a command line, taken literally: in quotes,
// with " doubled, { doubled (no placeholder) and, where two of them could
// enclose a variable, % as {%}.
func Quote(s string) string {
	if strings.Count(s, "%") < 2 {
		return quoteTyped(s)
	}
	parts := strings.Split(s, "%")
	for i, p := range parts {
		parts[i] = strings.ReplaceAll(strings.ReplaceAll(p, `"`, `""`), "{", "{{")
	}
	return `"` + strings.Join(parts, "{%}") + `"`
}

// quoteTyped is Quote for text that may have variables to expand.
func quoteTyped(s string) string {
	s = strings.ReplaceAll(s, `"`, `""`)
	s = strings.ReplaceAll(s, "{", "{{")
	return `"` + s + `"`
}

// arg returns the argument spec called name, ignoring case.
func (s *Spec[C]) arg(name string) *ArgSpec {
	for i := range s.Args {
		if strings.EqualFold(s.Args[i].Name, name) {
			return &s.Args[i]
		}
	}
	return nil
}

// check validates value v of an argument and returns it normalized.
func check(spec *ArgSpec, v string) (string, error) {
	switch spec.Kind {
	case Path:
		if v == "" {
			return "", errors.New("empty path")
		}
	case Enum:
		for _, e := range spec.Values {
			if strings.EqualFold(e, v) {
				return e, nil
			}
		}
		return "", fmt.Errorf(`"%s" is not one of %s`, v, strings.Join(spec.Values, ", "))
	case Int:
		if _, err := strconv.Atoi(v); err != nil {
			return "", fmt.Errorf(`"%s" is not a number`, v)
		}
	}
	return v, nil
}

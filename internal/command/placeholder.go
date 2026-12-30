package command

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/waringer/DuxNav/internal/i18n"
)

// Context is what placeholders are replaced from.
type Context interface {
	// Source is the folder of the active lister; "" if it shows no folder
	// (search results).
	Source() string
	// Dest is the folder of the other lister; false if there is none.
	Dest() (string, bool)
	// Items are the full paths the command works on: the selection, or the
	// entry under the cursor without one.
	Items() []string
}

// Virtualer is a Context that can be in a virtual location (the recycle
// bin): neither its folder nor its items are paths a program could use,
// so the placeholders naming them fail there.
type Virtualer interface {
	Virtual() bool
}

// virtual reports whether ctx is in a virtual location.
func virtual(ctx Context) bool {
	v, ok := ctx.(Virtualer)
	return ok && v.Virtual()
}

// fileItems returns the items of ctx the placeholders name: none in a
// virtual location.
func fileItems(ctx Context) []string {
	if virtual(ctx) {
		return nil
	}
	return ctx.Items()
}

// Answerer is a Context that knows answers to {prompt:…} placeholders.
type Answerer interface {
	// Answer returns the answer given for the prompt labelled label.
	Answer(label string) (string, bool)
}

// PromptError is returned when a {prompt:Label|Default} placeholder has no
// answer yet: the caller asks for it and runs the line again with the
// answer (Answerer). Default has its placeholders replaced.
type PromptError struct {
	Label, Default string
}

func (e *PromptError) Error() string { return "no answer for {prompt:" + e.Label + "}" }

// listPlaceholders expand to one value per item.
var listPlaceholders = map[string]bool{"sel": true, "selpaths": true}

// Placeholders are the names Expand knows, for help texts.
var Placeholders = []string{"source", "dest", "sel", "selpaths", "file", "name", "ext", "dir", "prompt"}

// placeholderCandidates are the completions of the placeholders, in the
// order of Placeholders: Text is what is inserted, Label adds what it
// stands for.
var placeholderCandidates = []struct {
	Text  string
	Label i18n.Msg
}{
	{Text: "{source}", Label: "{source} – folder of the active lister"},
	{Text: "{dest}", Label: "{dest} – folder of the other lister"},
	{Text: "{sel}", Label: "{sel} – names of the selected items"},
	{Text: "{selpaths}", Label: "{selpaths} – full paths of the selected items"},
	{Text: "{file}", Label: "{file} – full path of the item"},
	{Text: "{name}", Label: "{name} – name of the item without extension"},
	{Text: "{ext}", Label: "{ext} – extension of the item"},
	{Text: "{dir}", Label: "{dir} – folder of the item"},
	{Text: "{prompt:", Label: "{prompt:Label|default} – ask when it runs"},
}

// Expand replaces the placeholders in the value of a and returns the
// resulting values: one, or one per item for {sel} and {selpaths}, which
// must stand alone as a positional value. "{{" is a literal "{", "{%}" a "%"
// that begins or ends no variable. A {prompt:…} without an answer returns a
// *PromptError.
func Expand(ctx Context, line string, a Arg) ([]string, error) {
	out, err := expandMarked(ctx, line, a)
	for i, s := range out {
		out[i] = Unmark(s)
	}
	return out, err
}

// expandMarked is Expand with marks in the text of placeholders (mark).
func expandMarked(ctx Context, line string, a Arg) ([]string, error) {
	v := a.Value
	if !strings.Contains(v, "{") {
		return []string{v}, nil
	}
	if name, ok := strings.CutPrefix(v, "{"); ok && strings.HasSuffix(name, "}") {
		name = strings.ToLower(name[:len(name)-1])
		if listPlaceholders[name] {
			if a.Key != "" {
				return nil, errAt(line, a.Pos, "{%s} cannot be the value of %s", name, a.Key)
			}
			items := fileItems(ctx)
			if len(items) == 0 {
				return nil, atPos(line, a.Pos, i18n.Errorf("no files for {%s}", name))
			}
			out := make([]string, len(items))
			for i, p := range items {
				if name == "sel" {
					p = filepath.Base(p)
				}
				out[i] = mark(p)
			}
			return out, nil
		}
	}
	s, err := expandText(ctx, v, true)
	if err != nil {
		if pe, ok := err.(*PromptError); ok {
			return nil, pe
		}
		return nil, atPos(line, a.Pos, err.(*Error).Err)
	}
	return []string{s}, nil
}

// expandText replaces the single-valued placeholders in v by their text with
// marks; prompts allows {prompt:…}. The error is an *Error without column or
// a *PromptError.
func expandText(ctx Context, v string, prompts bool) (string, error) {
	var b strings.Builder
	for i := 0; i < len(v); i++ {
		c := v[i]
		if c != '{' {
			b.WriteByte(c)
			continue
		}
		if i+1 < len(v) && v[i+1] == '{' {
			b.WriteByte('{')
			i++
			continue
		}
		if body, end, ok := promptAt(v, i); ok {
			if end < 0 {
				return "", &Error{Err: errors.New("unterminated placeholder")}
			}
			if !prompts {
				return "", &Error{Err: errors.New("{prompt} cannot be nested")}
			}
			s, err := prompt(ctx, body)
			if err != nil {
				return "", err
			}
			b.WriteString(s)
			i = end
			continue
		}
		end := strings.IndexByte(v[i:], '}')
		if end < 0 {
			return "", &Error{Err: errors.New("unterminated placeholder")}
		}
		name := strings.ToLower(v[i+1 : i+end])
		s, err := placeholder(ctx, name)
		if err != nil {
			return "", err
		}
		b.WriteString(mark(s))
		i += end
	}
	return b.String(), nil
}

// promptAt reports whether a {prompt…} placeholder starts at v[i] and
// returns what follows "prompt" up to its closing brace, which is found by
// nesting depth ({prompt:X|{name}}); end is the index of that brace, -1 if
// there is none.
func promptAt(v string, i int) (body string, end int, ok bool) {
	const kw = "{prompt"
	if len(v)-i < len(kw)+1 || !strings.EqualFold(v[i:i+len(kw)], kw) {
		return "", 0, false
	}
	start := i + len(kw)
	if c := v[start]; c != ':' && c != '}' && c != '|' {
		return "", 0, false // e.g. {prompts}: an unknown placeholder
	}
	depth := 1
	for j := start; j < len(v); j++ {
		switch v[j] {
		case '{':
			if j+1 < len(v) && v[j+1] == '{' {
				j++
				continue
			}
			depth++
		case '}':
			depth--
			if depth == 0 {
				return v[start:j], j, true
			}
		}
	}
	return "", -1, true
}

// prompt returns the answer of the prompt with body ":Label|Default", or a
// *PromptError if the context has none yet. An answer counts as typed, but
// the default taken as it is keeps the marks of its placeholders.
func prompt(ctx Context, body string) (string, error) {
	label, def, _ := strings.Cut(strings.TrimPrefix(body, ":"), "|")
	if !strings.HasPrefix(body, ":") || strings.TrimSpace(label) == "" {
		return "", &Error{Err: errors.New("prompt needs a label")}
	}
	if strings.ContainsAny(label, "{}") {
		return "", &Error{Err: errors.New("prompt label cannot contain { or }")}
	}
	def, err := expandText(ctx, def, false)
	if err != nil {
		return "", err
	}
	if an, ok := ctx.(Answerer); ok {
		if s, ok := an.Answer(label); ok {
			if s == Unmark(def) {
				return def, nil
			}
			return s, nil
		}
	}
	return "", &PromptError{Label: label, Default: Unmark(def)}
}

// placeholder returns the value of the single-valued placeholder name.
func placeholder(ctx Context, name string) (string, *Error) {
	switch name {
	case "%":
		return "%", nil
	case "source":
		if virtual(ctx) || ctx.Source() == "" {
			return "", &Error{Err: i18n.Errorf("no folder for {source}")}
		}
		return ctx.Source(), nil
	case "dest":
		if d, ok := ctx.Dest(); ok {
			return d, nil
		}
		return "", &Error{Err: i18n.Errorf("no destination lister for {dest}")}
	case "file", "name", "ext", "dir":
		items := fileItems(ctx)
		if len(items) == 0 {
			return "", &Error{Err: i18n.Errorf("no file for {%s}", name)}
		}
		p := items[0]
		base := filepath.Base(p)
		ext := filepath.Ext(base)
		switch name {
		case "file":
			return p, nil
		case "name":
			return strings.TrimSuffix(base, ext), nil
		case "ext":
			return strings.TrimPrefix(ext, "."), nil
		}
		return filepath.Dir(p), nil
	}
	if listPlaceholders[name] {
		return "", &Error{Err: fmt.Errorf("{%s} must stand alone as an argument", name)}
	}
	return "", &Error{Err: fmt.Errorf("unknown placeholder {%s}", name)}
}

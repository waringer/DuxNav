package command

import (
	"strings"

	"github.com/waringer/DuxNav/internal/i18n"
)

// Candidate is one completion: Text replaces the completed part of the
// line, Label is what a list shows.
type Candidate struct {
	Text, Label string
}

// Completion are the candidates for the word at the caret: each replaces
// line[From:To] (byte offsets). Path is set when the caret is in the value
// of a Path argument: the owner adds paths, which only it can list.
type Completion struct {
	From, To int
	Items    []Candidate
	Path     *PathQuery
	Values   *ValueQuery
}

// ValueQuery is the value at the caret of an argument with Suggest: the
// owner adds the values it knows for Key; a candidate (PathValue with dir
// false) replaces line[From:To]. Arg is the name of the argument as the
// spec spells it, Value the part before the caret, unquoted.
type ValueQuery struct {
	Key, Arg, Value string
	From, To        int
}

// PathQuery is the path value at the caret: Value is its part before the
// caret, unquoted; a path candidate (PathValue) replaces line[From:To].
type PathQuery struct {
	Value    string
	From, To int
	Files    bool // files may be suggested too, not only folders
	// Var is "source" or "dest" if the value starts with that placeholder:
	// Value is the part after it, which a candidate replaces (From is
	// after the placeholder), relative to the folder it stands for.
	Var string
}

// PathValue returns path p as a value of a command line: quoted when it
// holds a space or a character the parser would read otherwise. A file
// (not dir) gets a space after it, a folder none: its entries may follow.
// Variables stay, as p may begin with what was typed.
func PathValue(p string, dir bool) string {
	if strings.ContainsAny(p, " \t\"{}=") {
		p = quoteTyped(p)
	}
	if !dir {
		p += " "
	}
	return p
}

// unquote returns raw word text as tokenize reads it: quotes removed, ""
// in quotes a single ". An open quote runs to the end.
func unquote(raw string) string {
	var b strings.Builder
	quoted := false
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if c == '{' && i+1 < len(raw) && raw[i+1] == '{' {
			i++ // a literal {
		}
		if c != '"' {
			b.WriteByte(c)
			continue
		}
		if quoted && i+1 < len(raw) && raw[i+1] == '"' {
			b.WriteByte('"')
			i++
			continue
		}
		quoted = !quoted
	}
	return b.String()
}

// keyOf returns the length of the KEY in raw word text KEY=value, or -1:
// a name followed by = before any quote.
func keyOf(raw string) int {
	eq := strings.IndexByte(raw, '=')
	if eq < 0 || strings.Contains(raw[:eq], `"`) || !isKey(raw[:eq]) {
		return -1
	}
	return eq
}

// word is a whitespace-separated part of a line, raw (quotes kept).
type word struct {
	start, end int
	quoted     bool // has quotes: only a path value is completed
	literal    bool // has placeholders: no completion
}

// words splits line like tokenize but never fails: an open quote or brace
// runs to the end of the line.
func words(line string) []word {
	var ws []word
	i := 0
	for {
		for i < len(line) && isSpace(line[i]) {
			i++
		}
		if i >= len(line) {
			return ws
		}
		w := word{start: i}
		depth, quoted := 0, false
		for i < len(line) && (quoted || depth > 0 || !isSpace(line[i])) {
			switch c := line[i]; {
			case c == '"':
				quoted, w.quoted = !quoted, true
			case c == '{' && i+1 < len(line) && line[i+1] == '{':
				i++ // a literal {
			case c == '{' && quoted:
				w.literal = true // a placeholder, but spaces still in the quote
			case quoted:
			case c == '{':
				depth++
				w.literal = true
			case c == '}' && depth > 0:
				depth--
			}
			i++
		}
		w.end = i
		ws = append(ws, w)
	}
}

// Complete returns the completions for the word at byte offset caret of
// line: command names in the first word, then the flags and KEY= of the
// arguments not given yet, after KEY= the values of an Enum argument, the
// values of a Suggest argument through Values, and
// in a value the placeholders after an open {.
// Matching ignores case; the candidates come in the spelling of the spec.
func (r *Registry[C]) Complete(line string, caret int) Completion {
	caret = min(max(caret, 0), len(line))
	ws := words(line)
	cur, idx := word{start: caret, end: caret}, len(ws)
	for i, w := range ws {
		if w.start <= caret && caret <= w.end {
			cur, idx = w, i
			break
		}
		if w.start > caret {
			idx = i
			break
		}
	}
	if (cur.literal || cur.quoted) && idx == 0 {
		return Completion{}
	}
	// space is appended to a finished candidate unless one follows.
	space := " "
	if cur.end < len(line) && isSpace(line[cur.end]) {
		space = ""
	}
	out := Completion{From: cur.start, To: cur.end}
	prefix := strings.ToLower(line[cur.start:caret])
	if idx == 0 {
		for _, n := range r.Names() {
			if strings.HasPrefix(strings.ToLower(n), prefix) {
				out.Items = append(out.Items, Candidate{Text: n + space, Label: n})
			}
		}
		return out
	}
	if len(ws) == 0 {
		return Completion{}
	}
	s, ok := r.Lookup(line[ws[0].start:ws[0].end])
	if !ok {
		return Completion{}
	}
	if c, ok := completePlaceholder(s, line, caret, cur); ok || cur.literal {
		return c // a word with placeholders: only these completions
	}
	// A value after KEY=: the values of an Enum argument, a Path.
	if eq := keyOf(line[cur.start:caret]); eq >= 0 {
		a := s.arg(line[cur.start : cur.start+eq])
		from := cur.start + eq + 1
		switch {
		case a != nil && a.Kind == Path:
			q := &PathQuery{Value: unquote(line[from:caret]), From: from, To: cur.end, Files: a.Files}
			return Completion{From: from, To: cur.end, Path: q}
		case a != nil && a.Suggest != "":
			q := &ValueQuery{Key: a.Suggest, Arg: a.Name, Value: unquote(line[from:caret]), From: from, To: cur.end}
			return Completion{From: from, To: cur.end, Values: q}
		case a == nil || a.Kind != Enum || cur.quoted:
			return Completion{}
		}
		out.From = from
		prefix = prefix[eq+1:]
		for _, v := range a.Values {
			if strings.HasPrefix(strings.ToLower(v), prefix) {
				out.Items = append(out.Items, Candidate{Text: v + space, Label: v})
			}
		}
		return out
	}
	// A positional value: a path, besides the arguments.
	if a := s.arg(s.Positional); a != nil && a.Kind == Path {
		out.Path = &PathQuery{Value: unquote(line[cur.start:caret]), From: cur.start, To: cur.end, Files: a.Files}
	}
	if cur.quoted {
		out.Items = nil
		return out
	}
	given := map[string]bool{}
	for i, w := range ws[1:] {
		if i+1 == idx && w == cur {
			continue
		}
		t := line[w.start:w.end]
		if eq := strings.IndexByte(t, '='); eq > 0 {
			t = t[:eq]
		} else if a := s.arg(t); a == nil || a.Kind != Flag {
			continue // a positional value
		}
		if a := s.arg(t); a != nil {
			given[a.Name] = true
		}
	}
	for _, a := range s.Args {
		if given[a.Name] || !strings.HasPrefix(strings.ToLower(a.Name), prefix) {
			continue
		}
		if a.Kind == Flag {
			out.Items = append(out.Items, Candidate{Text: a.Name + space, Label: a.Name})
		} else {
			out.Items = append(out.Items, Candidate{Text: a.Name + "=", Label: argSyntax(a)})
		}
	}
	return out
}

// completePlaceholder completes a placeholder in the value at the caret of
// word cur: the placeholders after an open {, or the paths after a
// {source} or {dest} that starts the value of a Path argument (Var). ok
// is false if there is nothing of this kind.
func completePlaceholder[C Context](s *Spec[C], line string, caret int, cur word) (Completion, bool) {
	raw := line[cur.start:caret]
	vstart, positional := cur.start, true
	var a *ArgSpec
	if eq := keyOf(raw); eq >= 0 {
		a, vstart, positional = s.arg(raw[:eq]), cur.start+eq+1, false
	} else {
		a = s.arg(s.Positional)
	}
	if a == nil || a.Kind == Flag {
		return Completion{}, false
	}
	if open, ok := openPlaceholder(line[vstart:caret]); ok {
		from, to := vstart+open, caret
		for to < cur.end && isLetter(line[to]) {
			to++
		}
		if to < cur.end && line[to] == '}' {
			to++
		}
		// An open brace runs to the end of the word: what follows the
		// name decides about the space.
		space := " "
		if to < len(line) && isSpace(line[to]) {
			space = ""
		}
		out := Completion{From: from, To: to}
		prefix := strings.ToLower(line[from:caret])
		if a.Raw { // placeholders of its own
			if a.Placeholders != nil {
				for _, c := range a.Placeholders() {
					if strings.HasPrefix(strings.ToLower(c.Text), prefix) {
						out.Items = append(out.Items, c)
					}
				}
			}
			return out, true
		}
		alone := positional && open == 0 // where {sel} and {selpaths} may stand
		for _, c := range placeholderCandidates {
			it := Candidate{Text: c.Text, Label: i18n.T(c.Label)}
			if listPlaceholders[strings.Trim(c.Text, "{}")] {
				if !alone {
					continue
				}
				it.Text += space
			}
			if strings.HasPrefix(strings.ToLower(it.Text), prefix) {
				out.Items = append(out.Items, it)
			}
		}
		return out, true
	}
	if a.Kind != Path || a.Raw {
		return Completion{}, false
	}
	for _, name := range []string{"source", "dest"} {
		end := vstart + len(name) + 2
		if end <= caret && strings.EqualFold(line[vstart:end], "{"+name+"}") {
			q := &PathQuery{Var: name, Value: unquote(line[end:caret]), From: end, To: cur.end, Files: a.Files}
			return Completion{From: end, To: cur.end, Path: q}, true
		}
	}
	return Completion{}, false
}

// openPlaceholder returns the index of the placeholder still open at the
// end of v, the value up to the caret; false if none is open or it is a
// {prompt:…}, in which nothing is completed. "{{" is a literal {.
func openPlaceholder(v string) (int, bool) {
	open, depth := -1, 0
	for i := 0; i < len(v); i++ {
		switch v[i] {
		case '{':
			if depth == 0 && i+1 < len(v) && v[i+1] == '{' {
				i++
				continue
			}
			if depth == 0 {
				open = i
			}
			depth++
		case '}':
			if depth > 0 {
				depth--
			}
		}
	}
	const prompt = "{prompt:"
	if depth != 1 || len(v)-open >= len(prompt) && strings.EqualFold(v[open:open+len(prompt)], prompt) {
		return -1, false
	}
	return open, true
}

func isLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

// argSyntax is how Syntax shows argument a, without brackets.
//
//i18n:skip the syntax of commands is the same in every language
func argSyntax(a ArgSpec) string {
	switch a.Kind {
	case Flag:
		return a.Name
	case Enum:
		return a.Name + "=" + strings.Join(a.Values, "|")
	case Path:
		return a.Name + "=<path>"
	case Int:
		return a.Name + "=<n>"
	}
	return a.Name + "=<text>"
}

// Syntax returns the arguments of command name as a line shows them, e.g.
// "Favorite [TOGGLE] [MOVE=up|down] [PATH=<path>]"; "" for an unknown
// command.
func (r *Registry[C]) Syntax(name string) string {
	s, ok := r.Lookup(name)
	if !ok {
		return ""
	}
	var b strings.Builder
	b.WriteString(s.Name)
	for _, a := range s.Args {
		b.WriteString(" [" + argSyntax(a) + "]")
	}
	if a := s.arg(s.Positional); a != nil {
		v := strings.TrimPrefix(argSyntax(*a), a.Name+"=")
		b.WriteString(" [" + v + "…]")
	}
	return b.String()
}

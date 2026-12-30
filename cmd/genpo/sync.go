package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/i18n/po"
)

// headerFields are the fields a file keeps. The others are of no use to
// DuxNav, and editors add the name and address of the translator, which
// would end up in the program.
var headerFields = []string{
	"Project-Id-Version", "Language", "MIME-Version", "Content-Type", "Content-Transfer-Encoding", "Plural-Forms",
}

func cleanHeader(s string) string {
	var out strings.Builder
	for l := range strings.Lines(s) {
		name, _, _ := strings.Cut(l, ":")
		if slices.ContainsFunc(headerFields, func(f string) bool { return strings.EqualFold(f, strings.TrimSpace(name)) }) {
			out.WriteString(strings.TrimSuffix(l, "\n") + "\n")
		}
	}
	return out.String()
}

func entryKey(e *po.Entry) messageKey { return messageKey{e.Context, e.ID, e.Plural} }

func translatedEntry(e *po.Entry) bool {
	return slices.ContainsFunc(e.Str, func(s string) bool { return s != "" })
}

// entry returns the entry of m without its translation.
func (r *result) entry(m *message) po.Entry {
	e := po.Entry{Context: m.ctx, HasContext: m.ctx != "", ID: m.text, Plural: m.plural}
	for _, p := range m.places {
		if f := r.file(p); !slices.Contains(e.Refs, f) {
			e.Refs = append(e.Refs, f)
		}
	}
	if strings.Contains(m.text+m.plural, "%") {
		e.Flags = []string{"no-go-format"}
		if m.format {
			e.Flags = []string{"go-format"}
		}
	}
	return e
}

// merge returns old with the messages of r: new ones without a translation,
// those used no more as obsolete at the end.
func (r *result) merge(old *po.File) (*po.File, error) {
	rule, err := old.Rule()
	if err != nil {
		return nil, err
	}
	out := &po.File{Header: old.Header, Trailing: old.Trailing}
	if len(old.Header.Str) == 0 {
		return nil, errors.New("the header is missing")
	}
	out.Header.Flags = nil
	out.Header.Str = []string{cleanHeader(old.Header.Str[0])}

	// An entry in use goes before an obsolete one for the same text.
	have := map[messageKey]*po.Entry{}
	for i := range old.Entries {
		if e := &old.Entries[i]; have[entryKey(e)] == nil || !e.Obsolete {
			have[entryKey(e)] = e
		}
	}
	for _, m := range r.msgs {
		e := r.entry(m)
		if o := have[m.messageKey]; o != nil {
			e.Comments, e.Previous, e.Str, e.Line = o.Comments, o.Previous, o.Str, o.Line
			if o.Fuzzy() {
				e.Flags = append([]string{"fuzzy"}, e.Flags...)
			}
			delete(have, m.messageKey)
		} else {
			e.Str = make([]string, 1)
			if m.plural != "" {
				e.Str = make([]string, rule.Forms())
			}
		}
		out.Entries = append(out.Entries, e)
	}
	for _, wasObsolete := range []bool{true, false} {
		for i := range old.Entries {
			e := old.Entries[i]
			if have[entryKey(&e)] != &old.Entries[i] || e.Obsolete != wasObsolete || !translatedEntry(&e) {
				continue
			}
			fuzzy := e.Fuzzy()
			e.Obsolete, e.Refs, e.Extracted, e.Flags = true, nil, nil, nil
			if fuzzy {
				e.Flags = []string{"fuzzy"}
			}
			out.Entries = append(out.Entries, e)
		}
	}
	return out, nil
}

// checkFile returns what is wrong in the file name with translations: where
// it does not fit the source, and what is not translated.
func (r *result) checkFile(name string, data []byte) (found []finding) {
	report := func(line int, format string, args ...any) {
		found = append(found, finding{file: name, line: line, text: fmt.Sprintf(format, args...)})
	}
	old, err := po.Parse(data)
	var merged *po.File
	if err == nil {
		merged, err = r.merge(old)
	}
	if err != nil {
		if e := (*po.Error)(nil); errors.As(err, &e) {
			report(e.Line, "%s", e.Text)
		} else {
			report(1, "%v", err)
		}
		return found
	}
	rule, _ := old.Rule() // merge has read it
	if old.Header.Str[0] != merged.Header.Str[0] || len(old.Header.Flags) > 0 {
		report(old.Header.Line, "the header has more than the technical fields")
	}
	used := map[messageKey]*po.Entry{}
	for i := range merged.Entries {
		if e := &merged.Entries[i]; !e.Obsolete {
			used[entryKey(e)] = e
		}
	}
	live := map[messageKey]bool{}
	for i := range old.Entries {
		e := &old.Entries[i]
		if e.Obsolete {
			continue
		}
		k := entryKey(e)
		live[k] = true
		if m := used[k]; m == nil {
			report(e.Line, "%q is used no more", e.ID)
		} else if !sameSet(e.Flags, m.Flags) || !sameSet(strings.Fields(strings.Join(e.Refs, " ")), m.Refs) {
			report(e.Line, "%q has old flags or files", e.ID)
		}
	}
	for i := range merged.Entries {
		e := &merged.Entries[i]
		switch {
		case e.Obsolete:
		case !live[entryKey(e)]:
			report(1, "%q is missing", e.ID)
		case !translatedEntry(e):
			report(e.Line, "%q is not translated", e.ID)
		case e.Fuzzy():
			report(e.Line, "%q is marked as fuzzy", e.ID)
		default:
			if err := i18n.CheckEntry(e, rule); err != nil {
				report(e.Line, "%q: %v", e.ID, err)
			}
		}
	}
	return found
}

func sameSet(a, b []string) bool {
	return slices.Equal(slices.Sorted(slices.Values(a)), slices.Sorted(slices.Values(b)))
}

package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

const (
	msgsPath = modulePath + "/cmd/genpo/testdata/msgs"
	msgsDir  = "cmd/genpo/testdata/msgs/"
	header   = "msgid \"\"\nmsgstr \"\"\n\"Language: de\\n\"\n\"Content-Type: text/plain; charset=UTF-8\\n\"\n\"Plural-Forms: nplurals=2; plural=(n != 1);\\n\"\n"
)

var loadMsgs = sync.OnceValues(func() (*result, error) {
	p, err := load(".", "./testdata/msgs")
	if err != nil {
		return nil, err
	}
	return follow(p, []sink{{msgsPath, "Show", 0}}, nil)
})

func msgsResult(t *testing.T) *result {
	t.Helper()
	r, err := loadMsgs()
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// TestFindings compares the mistakes in testdata/msgs with its comments.
func TestFindings(t *testing.T) {
	r := msgsResult(t)
	found := r.check()
	type place struct {
		file string
		line int
	}
	got := map[place][]string{}
	for _, f := range found {
		p := place{f.file, f.line}
		got[p] = append(got[p], f.text)
	}
	quoted := regexp.MustCompile(`"(\\.|[^"\\])*"`)
	n := 0
	for _, name := range []string{"msgs.go", "old.go", "skips.go", "wrong.go"} {
		src, err := os.ReadFile("testdata/msgs/" + name)
		if err != nil {
			t.Fatal(err)
		}
		for i, l := range strings.Split(string(src), "\n") {
			p := place{msgsDir + name, i + 1}
			_, wants, ok := strings.Cut(l, "// want ")
			if !ok {
				if _, wants, ok = strings.Cut(l, "// below "); !ok {
					continue
				}
				p.line++
			}
			for _, w := range quoted.FindAllString(wants, -1) {
				w, err := strconv.Unquote(w)
				if err != nil {
					t.Fatal(err)
				}
				n++
				k := slices.IndexFunc(got[p], func(s string) bool { return strings.Contains(s, w) })
				if k < 0 {
					t.Errorf("%s:%d: no finding %q", p.file, p.line, w)
					continue
				}
				got[p] = slices.Delete(got[p], k, k+1)
			}
		}
	}
	for p, texts := range got {
		for _, s := range texts {
			t.Errorf("%s:%d: unexpected: %s", p.file, p.line, s)
		}
	}
	if n < 40 {
		t.Errorf("only %d findings checked", n)
	}
}

// TestEntries compares the entries for testdata/msgs/msgs.go with want.po.
func TestEntries(t *testing.T) {
	r := *msgsResult(t)
	r.msgs = slices.DeleteFunc(slices.Clone(r.msgs), func(m *message) bool { return r.file(m.places[0]) != msgsDir+"msgs.go" })
	got, err := r.updated([]byte(header))
	if err != nil {
		t.Fatal(err)
	}
	const name = "testdata/msgs/want.po"
	want, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, bytes.ReplaceAll(want, []byte("\r\n"), []byte("\n"))) {
		t.Errorf("the entries differ from %s:\n%s", name, got)
	}
}

// mergeSample is a result with three messages.
func mergeSample(t *testing.T) *result {
	r := msgsResult(t)
	pick := func(k messageKey) *message {
		for _, m := range r.msgs {
			if m.messageKey == k {
				return m
			}
		}
		t.Fatalf("no message %q", k)
		return nil
	}
	return &result{prog: r.prog, msgs: []*message{
		pick(messageKey{"", "Direct", ""}), pick(messageKey{"noun", "Copy", ""}), pick(messageKey{"", "%d item", "%d items"}),
	}}
}

const (
	direct = "\n#: " + msgsDir + "msgs.go\n#: " + msgsDir + "old.go\n#: " + msgsDir + "zsub/z.go\nmsgid \"Direct\"\nmsgstr \"Direkt\"\n"
	copied = "\n#: " + msgsDir + "msgs.go\nmsgctxt \"noun\"\nmsgid \"Copy\"\nmsgstr \"Kopie\"\n"
	items  = "\n#: " + msgsDir + "msgs.go\n#, go-format\nmsgid \"%d item\"\nmsgid_plural \"%d items\"\nmsgstr[0] \"%d Eintrag\"\nmsgstr[1] \"%d Einträge\"\n"
)

func TestMerge(t *testing.T) {
	r := mergeSample(t)
	full := header + direct + copied + items
	replace := func(s string, pairs ...string) string {
		for i := 0; i < len(pairs); i += 2 {
			if !strings.Contains(s, pairs[i]) {
				t.Fatalf("no %q to replace", pairs[i])
			}
			s = strings.Replace(s, pairs[i], pairs[i+1], 1)
		}
		return s
	}
	obsoleteGone := "\n#~ msgid \"Gone\"\n#~ msgstr \"Weg\"\n"
	for _, c := range []struct{ name, old, want string }{
		{"same", full, full},
		{"CRLF", strings.ReplaceAll(full, "\n", "\r\n"), full},
		{"new", header, header + replace(direct, "Direkt", "") + replace(copied, "Kopie", "") + replace(items, "%d Eintrag", "", "%d Einträge", "")},
		{"order", header + items + copied + direct, full},
		{"wrapped", replace(full, "\"Direkt\"", "\"\"\n\"Dir\"\n\"ekt\"", "msgs.go\n#: ", "msgs.go "), full},
		{"gone", full + "\n#. note\n#: x.go\n#, go-format\nmsgid \"Gone\"\nmsgstr \"Weg\"\n", full + obsoleteGone},
		{"gone, fuzzy", full + "\n#, fuzzy, go-format\nmsgid \"Gone\"\nmsgstr \"Weg\"\n", full + replace(obsoleteGone, "\n", "\n#, fuzzy\n")},
		{"gone without a translation", full + "\nmsgid \"Gone\"\nmsgstr \"\"\n", full},
		{"obsolete", full + obsoleteGone, full + obsoleteGone},
		{"obsolete before the new ones", full + "\nmsgid \"Gone 2\"\nmsgstr \"W\"\n" + obsoleteGone, full + obsoleteGone + "\n#~ msgid \"Gone 2\"\n#~ msgstr \"W\"\n"},
		{"back", header + copied + items + "\n#~ msgid \"Direct\"\n#~ msgstr \"Direkt\"\n", full},
		{"obsolete and in use", full + "\n#~ msgid \"Direct\"\n#~ msgstr \"Alt\"\n", full},
		{"obsolete before in use", header + "\n#~ msgid \"Direct\"\n#~ msgstr \"Alt\"\n" + direct + copied + items, full},
		{"other plural", replace(full, "%d items", "%d itemz"),
			header + direct + copied + replace(items, "%d Eintrag", "", "%d Einträge", "") +
				"\n#~ msgid \"%d item\"\n#~ msgid_plural \"%d itemz\"\n#~ msgstr[0] \"%d Eintrag\"\n#~ msgstr[1] \"%d Einträge\"\n"},
		{"fuzzy and comments", replace(full, "\n#: ", "\n# note\n#. gone\n#, fuzzy, c-format\n#: "),
			replace(full, "\n#: ", "\n# note\n#: ", "z.go\n", "z.go\n#, fuzzy\n")},
		{"header", replace(full, "\"Language: de\\n\"", "\"Last-Translator: A <a@example.com>\\n\"\n\"Language: de\\n\"\n\"X-Poedit-Basepath: C:/x\\n\"\n\"PO-Revision-Date: 2026\\n\"", "msgid \"\"", "#, fuzzy\nmsgid \"\""), full},
	} {
		got, err := r.updated([]byte(c.old))
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if string(got) != c.want {
			t.Errorf("%s: got\n%s\nwant\n%s", c.name, got, c.want)
		}
		if again, err := r.updated(got); err != nil || !bytes.Equal(again, got) {
			t.Errorf("%s: a second update changes the file (%v)", c.name, err)
		}
	}
	for _, bad := range []string{"msgid", "msgid \"x\"\nmsgstr \"\"\n", strings.Replace(header, "nplurals=2", "nplurals=0", 1)} {
		if _, err := r.updated([]byte(bad)); err == nil {
			t.Errorf("%q can be updated", bad)
		}
	}
}

func TestCheckFile(t *testing.T) {
	r := mergeSample(t)
	full := header + direct + copied + items
	for _, c := range []struct {
		old, new string // replaced in full
		want     string
	}{
		{"", "", ""},
		{copied, "\n" + copied, ""},
		{"\"Direkt\"", "\"\"\n\"Direkt\"", ""},
		{"msgs.go\n#: ", "msgs.go ", ""},
		{copied, "", `1: "Copy" is missing`},
		{copied, copied + "\nmsgid \"Gone\"\nmsgstr \"\"\n", `18: "Gone" is used no more`},
		{"old.go", "x.go", `10: "Direct" has old flags or files`},
		{"#, go-format\n", "", `19: "%d item" has old flags or files`},
		{"\"Direkt\"", "\"\"", `10: "Direct" is not translated`},
		{"msgid \"Direct\"", "#, fuzzy\nmsgid \"Direct\"", `11: "Direct" is marked as fuzzy`},
		{"%d Eintrag", "Eintrag", `20: "%d item": the placeholder %d of argument 1 is missing`},
		{"msgstr[1] \"%d Einträge\"\n", "", `20: "%d item": 1 plural forms instead of 2`},
		{"\"Language: de", "\"Last-Translator: A\\n\"\n\"Language: de", `1: the header has more than the technical fields`},
		{"msgid \"Direct\"", "msgidd \"Direct\"", `10: unexpected "msgidd"`},
		{"nplurals=2", "nplurals=0", "nplurals has to be"},
	} {
		if !strings.Contains(full, c.old) {
			t.Fatalf("no %q to replace", c.old)
		}
		var got []string
		for _, f := range r.checkFile("de.po", []byte(strings.Replace(full, c.old, c.new, 1))) {
			got = append(got, f.String())
		}
		if all := strings.Join(got, "\n"); c.want == "" && all != "" || !strings.Contains(all, c.want) || len(got) > 1 {
			t.Errorf("%q → %q: got %q, want %q", c.old, c.new, got, c.want)
		}
	}
}

// TestUpdate runs -check and -update on a folder with their files.
func TestUpdate(t *testing.T) {
	sample := mergeSample(t)
	r := &result{prog: &program{fset: sample.prog.fset, root: sample.prog.root}, msgs: sample.msgs}
	root := t.TempDir()
	const de = "internal/i18n/lang/de.po"
	write := func(name, text string) {
		t.Helper()
		name = filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(name), 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(text), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	read := func(name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}

	write(de, header+direct+copied)
	findings := func() string {
		t.Helper()
		found, err := r.repoFindings(root)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, f := range found {
			out = append(out, f.String())
		}
		return strings.Join(out, "\n")
	}
	if got, want := findings(), de+`:1: "%d item" is missing`; got != want {
		t.Errorf("check: got\n%s\nwant\n%s", got, want)
	}

	r.found = []finding{{file: "x.go", line: 1, text: "wrong"}}
	var b bytes.Buffer
	if err := r.runUpdate(&b, root); err == nil || !strings.Contains(b.String(), "x.go:1: wrong") {
		t.Errorf("update with a mistake: %v, %s", err, b.String())
	}
	if read(de) != header+direct+copied {
		t.Error("update writes in spite of a mistake")
	}

	r.found = nil
	b.Reset()
	if err := r.runUpdate(&b, root); err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(b.String(), `"%d item" is not translated`) || !strings.Contains(read(de), "msgid_plural \"%d items\"\nmsgstr[0] \"\"\n") {
		t.Errorf("update: %s\n%s", b.String(), read(de))
	}
	write(de, header+direct+copied+items)
	if got := findings(); got != "" {
		t.Errorf("check after the update: %s", got)
	}
}

// TestPlainErrors: in the packages whose errors the user sees, an error
// without a translation is a mistake unless a comment gives the reason.
func TestPlainErrors(t *testing.T) {
	const file = "testdata/reasons/reasons.go"
	p, err := load(".", "./testdata/reasons")
	if err != nil {
		t.Fatal(err)
	}
	r, err := follow(p, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	for i, l := range strings.Split(string(src), "\n") {
		if strings.Contains(l, "// want") {
			want = append(want, fmt.Sprintf("cmd/genpo/%s:%d: an error the user may see, use i18n.Errorf", file, i+1))
		}
	}
	var got []string
	for _, f := range r.check() {
		// Only the package itself: comments in those it uses may have no
		// effect without the rest of DuxNav.
		if strings.HasPrefix(f.String(), "cmd/genpo/"+file) {
			got = append(got, f.String())
		}
	}
	if len(want) == 0 || !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

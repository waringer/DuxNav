package app

import (
	"fmt"
	"strings"
	"sync"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs"
)

// userLanguage is the language names are sorted by: the user's locale, or
// the neutral Unicode order if it cannot be read.
var userLanguage = sync.OnceValue(func() language.Tag {
	t, err := language.Parse(platform.UserLocale())
	if err != nil {
		return language.Und
	}
	return t
})

// nameCollator computes sort keys of names by the rules of a language
// (Unicode CLDR): digits as numbers, case only for otherwise equal names,
// accents next to their base letter as the language orders them. It is not
// safe for concurrent use; each loading goroutine has its own.
//
// collate.Numeric is not used: it gives the number 0 no weight, so "a0b"
// sorts after "a1b" (x/text v0.32.0). numericForm does the job instead.
type nameCollator struct {
	c   *collate.Collator
	buf collate.Buffer
	sb  strings.Builder
}

// sortLanguage is the language set by SetSortLanguage; unset: the user's.
var sortLanguage struct {
	sync.Mutex
	tag language.Tag
	set bool
}

// SortLanguage returns the language names are sorted by.
func SortLanguage() language.Tag {
	sortLanguage.Lock()
	defer sortLanguage.Unlock()
	if sortLanguage.set {
		return sortLanguage.tag
	}
	return userLanguage()
}

// SystemSortLanguage returns the language of the user's locale, used when
// no other is set.
func SystemSortLanguage() language.Tag { return userLanguage() }

// ParseSortLanguage parses a language of settings.json (BCP 47, such as
// "sv" or "de-u-co-phonebk"); it fails for a tag without collation rules.
func ParseSortLanguage(s string) (language.Tag, error) {
	t, err := language.Parse(s)
	if err != nil {
		return language.Und, err
	}
	if t != language.Und {
		if _, _, c := collateMatcher().Match(t); c == language.No {
			return language.Und, fmt.Errorf(`no sort rules for the language "%s"`, s)
		}
	}
	return t, nil
}

var collateMatcher = sync.OnceValue(func() language.Matcher { return language.NewMatcher(collate.Supported()) })

// SetSortLanguage sets the language names are sorted by from now on: s is
// a tag (see ParseSortLanguage), "" the user's language. Keys computed
// before stay as they are; the caller lists again.
func SetSortLanguage(s string) error {
	var t language.Tag
	if s != "" {
		var err error
		if t, err = ParseSortLanguage(s); err != nil {
			return err
		}
	}
	sortLanguage.Lock()
	sortLanguage.tag, sortLanguage.set = t, s != ""
	sortLanguage.Unlock()
	shared.Lock()
	shared.c = nil // the next one uses the new language
	shared.Unlock()
	return nil
}

func newNameCollator() *nameCollator { return newNameCollatorFor(SortLanguage()) }

func newNameCollatorFor(t language.Tag) *nameCollator {
	return &nameCollator{c: collate.New(t, collate.IgnoreCase)}
}

// key returns the sort key of s; keys compare with strings.Compare.
func (n *nameCollator) key(s string) string {
	k := string(n.c.KeyFromString(&n.buf, n.numericForm(s)))
	n.buf.Reset()
	return k
}

// numericForm rewrites each run of ASCII digits in s so that plain
// collation orders it by value: the leading zeros go, the length of the
// rest comes first as three digits ("file042" → "file00242"). Runs
// longer than 999 digits are cut. Strings without digits are returned
// as they are.
func (n *nameCollator) numericForm(s string) string {
	if !strings.ContainsAny(s, "0123456789") {
		return s
	}
	b := &n.sb
	b.Reset()
	for s != "" {
		if !isDigit(s[0]) {
			i := strings.IndexAny(s, "0123456789")
			if i < 0 {
				i = len(s)
			}
			b.WriteString(s[:i])
			s = s[i:]
			continue
		}
		digits, rest := splitDigits(s)
		digits = trimZeros(digits)
		digits = digits[:min(len(digits), 999)]
		l := len(digits)
		b.WriteByte(byte('0' + l/100))
		b.WriteByte(byte('0' + l/10%10))
		b.WriteByte(byte('0' + l%10))
		b.WriteString(digits)
		s = rest
	}
	return b.String()
}

// NameKey is the sort key of the name of an entry: the key of the name
// without extension (Base), followed by the key of the extension. Keys
// compare with strings.Compare.
type NameKey struct {
	s    string
	base int // length of the key of the name without extension
}

// Base returns the key of the name without extension; sorting by name
// compares it, so a further sort level (type, extension) can decide
// between "a.txt" and "a.zip". The extension only breaks the final tie.
func (k NameKey) Base() string { return k.s[:k.base] }

// entryKey returns the sort key of the name of e. For a file with an
// extension the name without it decides first, then the extension, as in
// Explorer: "a.txt" before "a - b.txt" and "a (2).txt" (whole names would
// put space and punctuation before the dot). Folder names stay whole.
func (n *nameCollator) entryKey(e *vfs.Entry) NameKey {
	ext, name := Extension(e), e.DisplayName()
	if ext == "" {
		k := n.key(name)
		return NameKey{k, len(k)}
	}
	b := n.key(name[:len(name)-len(ext)-1])
	// 0 is below every byte of a key, so a shorter base sorts first.
	return NameKey{b + "\x00" + n.key(ext), len(b)}
}

// keys returns the sort keys of the names of es (see entryKey).
func (n *nameCollator) keys(es []vfs.Entry) []NameKey {
	ks := make([]NameKey, len(es))
	for i := range es {
		ks[i] = n.entryKey(&es[i])
	}
	return ks
}

// shared is the collator for single names (watcher, tree).
var shared struct {
	sync.Mutex
	c *nameCollator
}

// sharedCollator returns the shared collator, locked; the caller unlocks.
func sharedCollator() *nameCollator {
	shared.Lock()
	if shared.c == nil {
		shared.c = newNameCollator()
	}
	return shared.c
}

// EntryKey returns the sort key of the name of e in the sort language
// (see nameCollator.entryKey).
func EntryKey(e *vfs.Entry) NameKey {
	defer shared.Unlock()
	return sharedCollator().entryKey(e)
}

// nameKey returns the sort key of a whole name in the sort language.
func nameKey(name string) string {
	defer shared.Unlock()
	return sharedCollator().key(name)
}

// CompareNames compares two whole names (folders) in the sort language;
// equal keys are ordered by the names themselves, so the order is total.
func CompareNames(a, b string) int { return compareByKey(a, b, nameKey(a), nameKey(b)) }

// compareByKey compares two names by their sort keys, then by the names.
func compareByKey(a, b, ka, kb string) int {
	if c := strings.Compare(ka, kb); c != 0 {
		return c
	}
	return strings.Compare(a, b)
}

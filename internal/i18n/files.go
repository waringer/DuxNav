package i18n

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/text/language"

	"github.com/waringer/DuxNav/internal/i18n/po"
)

// TemplateFile is the name of the file with the texts of DuxNav without
// translations (Template), for editors such as Poedit.
const TemplateFile = "duxnav.pot"

// File is a file with translations of the user, as read.
type File struct {
	Name string // in its folder
	Data []byte
	Err  error // it cannot be read
}

// Files are the files of the user by language, as in Languages. They are in
// memory, so a change of the language reads no disk.
type Files map[string]File

// ReadFiles reads the files <language>.po in the folder dir. skipped are
// those that are left out and why. It touches the disk.
func ReadFiles(dir string) (files Files, skipped []Problem, err error) {
	es, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil, err
	}
	files = Files{}
	for _, e := range es {
		name := e.Name()
		stem, ok := cutExt(name, ".po")
		if !ok || e.IsDir() {
			continue
		}
		skip := func(why string) { skipped = append(skipped, Problem{File: name, Text: why}) }
		t, err := language.Parse(stem)
		if err != nil || t.IsRoot() || strings.HasPrefix(t.String(), "x-") {
			skip("the name is not that of a language, such as fr.po or pt-BR.po")
			continue
		}
		tag := t.String()
		if have, ok := files[tag]; ok {
			skip("left out, " + have.Name + " is for the same language")
			continue
		}
		f := File{Name: name}
		f.Data, f.Err = readPath(filepath.Join(dir, name))
		files[tag] = f
	}
	return files, skipped, nil
}

// cutExt returns name without the extension ext, in upper or lower case.
func cutExt(name, ext string) (string, bool) {
	stem := len(name) - len(ext)
	if stem < 0 || !strings.EqualFold(name[stem:], ext) {
		return name, false
	}
	return name[:stem], true
}

func readPath(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return readMost(f)
}

// readMost reads a file, of a very large one only as much as po needs to
// see that it is too large.
func readMost(r io.Reader) ([]byte, error) { return io.ReadAll(io.LimitReader(r, po.MaxSize+1)) }

// Tags returns the languages of f, sorted.
func (f Files) Tags() []string {
	tags := make([]string, 0, len(f))
	for tag := range f {
		tags = append(tags, tag)
	}
	slices.Sort(tags)
	return tags
}

// Equal reports whether f and g have the same files.
func (f Files) Equal(g Files) bool {
	if len(f) != len(g) {
		return false
	}
	for tag := range f {
		if !f.sameFile(g, tag) {
			return false
		}
	}
	return true
}

// SameFor reports whether f and g have the same translations for the
// language tag, including the more general languages it falls back to.
func (f Files) SameFor(g Files, tag string) bool {
	t, err := language.Parse(tag)
	if err != nil {
		return true
	}
	for _, l := range chain(t) {
		if !f.sameFile(g, l) {
			return false
		}
	}
	return true
}

func (f Files) sameFile(g Files, tag string) bool {
	a, inF := f[tag]
	b, inG := g[tag]
	return inF == inG && a.Name == b.Name && bytes.Equal(a.Data, b.Data) && fmt.Sprint(a.Err) == fmt.Sprint(b.Err)
}

// Problems returns the mistakes in all files of f.
func (f Files) Problems() (problems []Problem) {
	for _, tag := range f.Tags() {
		c := &Catalog{texts: map[key]translation{}}
		problems = append(problems, c.addFile(f[tag])...)
	}
	return problems
}

// addFile is add for a file of the user.
func (c *Catalog) addFile(f File) []Problem {
	if f.Err != nil {
		return []Problem{{File: f.Name, Text: f.Err.Error(), Whole: true}}
	}
	return c.add(f.Name, f.Data)
}

// Template returns the texts of DuxNav as a PO file without translations.
func Template() ([]byte, error) {
	names, err := embedded.ReadDir("lang")
	if err != nil {
		return nil, err
	}
	if len(names) == 0 {
		return nil, errors.New("no translations are built in")
	}
	// Every built-in file has all texts (genpo -check).
	data, err := embedded.ReadFile("lang/" + names[0].Name())
	if err != nil {
		return nil, err
	}
	f, err := po.Parse(data)
	if err != nil {
		return nil, err
	}
	out := po.File{Header: po.Entry{
		Comments: []string{
			"The texts of DuxNav, to translate them into another language.",
			"DuxNav writes this file itself: changes in it are lost. Save a translation",
			"beside it as <language>.po, such as fr.po or pt-BR.po.",
		},
		//i18n:skip the header of a file
		Str: []string{"Project-Id-Version: DuxNav\nLanguage: \nMIME-Version: 1.0\nContent-Type: text/plain; charset=UTF-8\nContent-Transfer-Encoding: 8bit\n"},
	}}
	for _, e := range f.Entries {
		if e.Obsolete {
			continue
		}
		e.Comments, e.Previous = nil, nil
		e.Flags = slices.DeleteFunc(slices.Clone(e.Flags), func(s string) bool { return s == "fuzzy" })
		e.Str = []string{""}
		if e.Plural != "" {
			e.Str = []string{"", ""}
		}
		out.Entries = append(out.Entries, e)
	}
	return out.Bytes(), nil
}

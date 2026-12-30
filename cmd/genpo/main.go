// Command genpo finds the texts of the window in the source of DuxNav and
// keeps its translations up to date (docs/i18n-plan.md).
//
// It type-checks the packages and follows strings back from the places
// that show them (Gio's labels, titles of windows): each constant that can
// arrive there without a translation is a fixed text. The texts to
// translate are the constants of the type i18n.Msg. It needs the go tool,
// but no network. Run from the repository root: go run ./cmd/genpo -check
//
// Flags:
//
//	-check       print all mistakes: fixed texts, formats that do not fit
//	             their arguments, missing translations; the tests of genpo
//	             do the same
//	-update      take the texts over into internal/i18n/lang/*.po
//	-report      print the fixed texts as Markdown: how many per stage and
//	             file, and the full list
//	-why Rename  print how this fixed text comes to be shown
//
// A comment lets a mistake pass, in its line or in the statement below:
//
//	//i18n:skip the reason
package main

import (
	"bufio"
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/waringer/DuxNav/internal/i18n/po"
)

func main() {
	check := flag.Bool("check", false, "print the mistakes in texts and translations")
	update := flag.Bool("update", false, "take the texts over into the translations")
	report := flag.Bool("report", false, "print the fixed texts of the window as Markdown")
	why := flag.String("why", "", "print how this fixed text comes to be shown")
	flag.Parse()
	if flag.NFlag() != 1 || flag.NArg() > 0 {
		flag.Usage()
		os.Exit(2)
	}

	r, err := analyzeRepo(".")
	if err != nil {
		fatal(err)
	}
	w := bufio.NewWriter(os.Stdout)
	switch {
	case *check:
		err = r.runCheck(w)
	case *update:
		err = r.runUpdate(w, r.prog.root)
	case *report:
		r.write(w)
	default:
		if !r.why(w, *why) {
			err = fmt.Errorf("%q is not shown", *why)
		}
	}
	if err := errors.Join(err, w.Flush()); err != nil {
		fatal(err)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "genpo:", err)
	os.Exit(1)
}

// analyzeRepo reads DuxNav; dir is a folder of its module.
func analyzeRepo(dir string) (*result, error) {
	return analyze(dir, modulePath+"/cmd/duxnav", i18nPath)
}

// repoFindings are all mistakes in the source and the translations,
// which are in root, the folder of the module.
func (r *result) repoFindings(root string) ([]finding, error) {
	found := r.check()
	files, err := langFiles(root)
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		data, err := os.ReadFile(filepath.Join(root, f))
		if err != nil {
			return nil, err
		}
		found = append(found, r.checkFile(f, data)...)
	}
	return found, nil
}

// langFiles are the built-in translations, by their names in root.
func langFiles(root string) ([]string, error) {
	const dir = "internal/i18n/lang/"
	entries, err := os.ReadDir(filepath.Join(root, dir))
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if filepath.Ext(e.Name()) == ".po" {
			out = append(out, dir+e.Name())
		}
	}
	return out, nil
}

func (r *result) runCheck(w io.Writer) error {
	found, err := r.repoFindings(r.prog.root)
	if err != nil {
		return err
	}
	for _, f := range found {
		fmt.Fprintln(w, f)
	}
	if len(found) > 0 {
		return fmt.Errorf("%d mistakes; -update brings the translations up to date", len(found))
	}
	return nil
}

func (r *result) runUpdate(w io.Writer, root string) error {
	if found := r.check(); len(found) > 0 {
		for _, f := range found {
			fmt.Fprintln(w, f)
		}
		return fmt.Errorf("%d mistakes in the source, nothing is written", len(found))
	}
	files, err := langFiles(root)
	if err != nil {
		return err
	}
	// All files are read before the first is written.
	write := map[string][]byte{}
	for _, f := range files {
		data, err := os.ReadFile(filepath.Join(root, f))
		if err != nil {
			return err
		}
		merged, err := r.updated(data)
		if err != nil {
			return fmt.Errorf("%s: %w", f, err)
		}
		if !bytes.Equal(merged, bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))) {
			write[f] = merged
		}
	}

	for f, data := range write {
		if err := os.WriteFile(filepath.Join(root, f), data, 0o666); err != nil {
			return err
		}
		fmt.Fprintln(w, "updated", f)
	}
	for _, f := range files {
		data, err := os.ReadFile(filepath.Join(root, f))
		if err != nil {
			return err
		}
		for _, f := range r.checkFile(f, data) {
			fmt.Fprintln(w, f)
		}
	}
	return nil
}

// updated is the file data with the messages of r.
func (r *result) updated(data []byte) ([]byte, error) {
	f, err := po.Parse(data)
	if err != nil {
		return nil, err
	}
	if f, err = r.merge(f); err != nil {
		return nil, err
	}
	return f.Bytes(), nil
}

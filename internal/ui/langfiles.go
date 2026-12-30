package ui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/vfs"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// langDir is the folder of the own translations in the configuration
// directory: files such as fr.po, and the template for them.
//
//i18n:skip a folder
const langDir = "lang"

// ownLanguages are the own translations last read, langReport the mistakes in
// them that are in the log; only on the UI goroutine (applyLangFiles,
// loadSettings).
var (
	ownLanguages i18n.Files
	langReport   string
)

// readLangFiles reads the own translations, creating their folder if there
// is none. The mistakes in all of them are the report, which goes to the log
// unless it is that of last time. It reads the disk: not on the UI goroutine,
// except at start.
func readLangFiles(last string) (files i18n.Files, report string) {
	dir, err := config.Dir()
	if err != nil {
		return nil, ""
	}
	dir = filepath.Join(dir, langDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		dlog.Errorf("language: %v", err)
	}
	files, skipped, err := i18n.ReadFiles(dir)
	if err != nil {
		dlog.Errorf("language: %v", err)
		return nil, ""
	}
	var lines []string
	for _, p := range append(skipped, files.Problems()...) {
		lines = append(lines, "language: "+langDir+"/"+p.String())
	}
	if report = strings.Join(lines, "\n"); report != last {
		for _, l := range lines {
			dlog.Printf("%s", l)
		}
	}
	return files, report
}

// translationMistakes is the text of the dialog about ps, the mistakes in
// the files of the chosen language.
func translationMistakes(ps []i18n.Problem) error {
	const most = 10
	var parts []error
	var lines []string
	n := 0
	for _, p := range ps {
		line := langDir + "/" + p.String()
		if p.Whole {
			parts = append(parts, i18n.Errorf("This file cannot be used, its texts are left out:\n%s", line))
			continue
		}
		if n++; n <= most {
			lines = append(lines, line)
		}
	}
	if n > 0 {
		list := strings.Join(lines, "\n")
		if n > most {
			parts = append(parts, i18n.Errorf("These translations are left out:\n%s\n… and %d more", list, n-most))
		} else {
			parts = append(parts, i18n.Errorf("These translations are left out:\n%s", list))
		}
	}
	all := parts[0]
	for _, p := range parts[1:] {
		all = i18n.Errorf("%v\n\n%v", all, p)
	}
	return all
}

// applyLangFiles takes the own translations as read after a change. The
// texts change only if they are of the chosen language.
func (u *Window) applyLangFiles(files i18n.Files) {
	old, tag := ownLanguages, languageTag(&u.settings, ownLanguages)
	ownLanguages = files
	if now := languageTag(&u.settings, files); now != tag || !old.SameFor(files, now) {
		applyLanguage(u)
	}
	u.invalidate() // the options in Settings
}

// writeLangTemplate writes the template for own translations, if it is not
// there as it is to be. It touches the disk: not on the UI goroutine.
func writeLangTemplate() {
	dir, err := config.Dir()
	if err != nil {
		return
	}
	data, err := i18n.Template()
	if err == nil {
		err = config.WriteIfChanged(filepath.Join(dir, langDir, i18n.TemplateFile), data)
	}
	if err != nil {
		dlog.Errorf("language: %s: %v", i18n.TemplateFile, err)
	}
}

// showLangFolder shows the folder of the own translations in a new tab, the
// cursor on the template.
func (u *Window) showLangFolder() {
	u.showConfigFile(u.pane(u.ws.Active), filepath.Join(filepath.Dir(u.settingsPath), langDir, i18n.TemplateFile))
}

// langSettle is how long changes in the folder lang are collected before it
// is read again.
var langSettle = 200 * time.Millisecond

// watchLang reads the own translations again when their folder changes, until
// the returned stop is called. They are read on the watching goroutine; the
// UI goroutine only applies them.
func (u *Window) watchLang() (stop func()) {
	if u.settingsPath == "" {
		return func() {}
	}
	dir := filepath.Join(filepath.Dir(u.settingsPath), langDir)
	ctx, cancel := context.WithCancel(context.Background())
	changed := make(chan struct{}, 1)
	changed <- struct{}{} // what changed since loadSettings read them
	watching := make(chan struct{})
	go func() {
		defer close(watching)
		err := local.FS{}.Watch(ctx, dir, func(vfs.Changes) {
			select {
			case changed <- struct{}{}:
			default:
			}
		})
		if err != nil && ctx.Err() == nil {
			dlog.Errorf("language: cannot watch %s: %v", dir, err)
		}
	}()
	wait := func(d time.Duration) bool {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(d):
			return true
		}
	}
	done := make(chan struct{})
	last, report := ownLanguages, langReport
	go func() {
		defer close(done)
		for {
			select {
			case <-ctx.Done():
				return
			case <-changed:
			}
			if !wait(langSettle) {
				return
			}
			var files i18n.Files
			files, report = readLangFiles(report)
			if lostLang(last, files) {
				// Maybe only for a moment, while an editor saves it.
				if !wait(configGoneRecheck) {
					return
				}
				files, report = readLangFiles(report)
			}
			if files.Equal(last) {
				continue
			}
			last = files
			u.post(func() { u.applyLangFiles(files) })
		}
	}()
	return func() {
		cancel()
		<-watching
		<-done
	}
}

// lostLang reports whether a file of last is missing in files or one cannot
// be read.
func lostLang(last, files i18n.Files) bool {
	for tag := range last {
		if _, ok := files[tag]; !ok {
			return true
		}
	}
	for _, f := range files {
		if f.Err != nil {
			return true
		}
	}
	return false
}

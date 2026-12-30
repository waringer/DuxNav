package ui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/elevation"
	"github.com/waringer/DuxNav/internal/platform/winpath"
	"github.com/waringer/DuxNav/internal/stage"
	"github.com/waringer/DuxNav/internal/ui/widget"
	"github.com/waringer/DuxNav/internal/vfs"
)

// Making and removing the copies (variables for tests).
var (
	openCopy     = stage.OpenCopy
	removeCopies = stage.RemoveCopies
)

// Finding and starting programs as administrator (variables for tests: the
// real ones show the UAC prompt).
var (
	adminOpener  = platform.AdminOpener
	runAdmin     = platform.RunParams
	startAsAdmin = elevation.StartProgram
)

// openAdminFile opens the file f of tab l, shown as admin (app.Lister.
// OpenAdminFile): programs run with the rights of the user and cannot read
// it, so they run as administrator or, with lister.adminCopies, get a copy,
// as the user says. A program gets no copy, it would lack the files next to
// it. A shortcut is only read to follow it; that needs no question unless it
// wants administrator rights.
func (u *Window) openAdminFile(l *app.Lister, f app.AdminFile) {
	// Dots and spaces at the end do not change what Windows takes a file for:
	// a copy of "x.exe." could run.
	switch name := strings.TrimRight(f.Entry.Name, ". "); {
	case app.IsProgram(name):
		end, _ := l.BeginOpen(f.Path, false) // Activate does not ask again meanwhile
		go func() {
			p := programOf(f)
			u.post(func() {
				end()
				if !f.Left() {
					u.askAdminProgram(l, f, p)
				}
			})
		}()
		return
	case isShortcut(name):
		l.OpenShortcut(f, u.hwnd(), func(link platform.Link, start func()) {
			u.post(func() {
				if !f.Left() {
					u.askAdminShortcut(l, f, link, start)
				}
			})
		})
		return
	}
	end, _ := l.BeginOpen(f.Path, false) // Activate does not ask again meanwhile
	go func() {
		exe, params, err := adminOpener(f.Path)
		o := opener{exe: exe, params: params, err: err}
		if err == nil {
			o.extra, o.err = extraParams(params, f.Path)
		}
		if o.err == nil && platform.RunsFiles(exe) {
			o.runs, o.from = true, programOf(f).from
		}
		u.post(func() {
			end()
			if !f.Left() {
				u.askAdminFile(l, f, o)
			}
		})
	}()
}

// opener is what opens a document as administrator.
type opener struct {
	exe, params string
	extra       string // params as the question shows them (extraParams)
	err         error  // why there is none
	runs        bool   // it runs the file (platform.RunsFiles)
	from        origin // of the file; only read if runs
}

// maxExtraParams is how many characters of parameters the question shows, not
// counting the path of the file. The dialog does not scroll: more would push
// its warnings and buttons out of sight.
const maxExtraParams = 500

// errLongParams: showing only a part could hide what matters.
var errLongParams = i18n.Errorf("its file type passes more parameters than this question can show")

// extraParams returns params, which a file type passes to its program, as the
// question about file shows them: "" if they are only the file. The account
// of the user can change file types, so more than that must be seen.
func extraParams(params, file string) (string, error) {
	params = strings.TrimSpace(params)
	if params == file || params == `"`+file+`"` {
		return "", nil
	}
	s := showHidden(params)
	if utf8.RuneCountInString(s)-utf8.RuneCountInString(file) > maxExtraParams {
		return "", errLongParams
	}
	return s, nil
}

// showHidden returns s with its invisible characters, such as line breaks and
// those that turn the direction of the text, as their code: [U+202E].
func showHidden(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsPrint(r) {
			b.WriteRune(r)
		} else {
			fmt.Fprintf(&b, "[%U]", r)
		}
	}
	return b.String()
}

// origin tells whether a file was downloaded from the internet.
type origin uint8

const (
	originHere origin = iota // no mark of a download
	originInternet
	originUnknown
)

// program is the file a question is about.
type program struct {
	place, id string // vfs.FileRange
	from      origin
	err       error // why place or id is not known
}

// errNoID: the starter could not tell whether it finds the same file.
var errNoID = i18n.Errorf("the file system cannot tell this program from another one that takes its place")

// programOf reads what is to be known of f. It may block.
func programOf(f app.AdminFile) program {
	if winpath.Inexact(f.Path) {
		return program{from: originUnknown, err: winpath.ErrInexact} // the starter refuses it
	}
	r, ok := f.FS.(vfs.ZoneReader)
	if !ok {
		return program{from: originUnknown, err: vfs.ErrUnsupported}
	}
	z, err := r.ReadZone(f.Path)
	p := program{place: z.Place, id: z.ID}
	if p.place == "" || p.id == "" {
		if p.err = err; err == nil {
			p.err = errNoID
		}
	}
	switch {
	case err != nil:
		dlog.Printf("mark of %s as downloaded: %v", f.Path, err)
		p.from = originUnknown
	case len(z.Data) > 0:
		p.from = originInternet
	}
	return p
}

// fileWarning is what the question adds about a file of that origin that
// its program runs, "" for nothing.
func (o origin) fileWarning() string {
	switch o {
	case originInternet:
		return i18n.T("This file was downloaded from the internet. It may run without another warning, so open it only if you trust where it came from.")
	case originUnknown:
		return i18n.T("DuxNav could not find out whether this file was downloaded from the internet. It may run without another warning.")
	}
	return ""
}

// warning is what the question about a program of that origin adds, "" for
// nothing. The shell would warn of a downloaded one, but does not start it here
// (platform.StartProgram).
func (o origin) warning() string {
	switch o {
	case originInternet:
		return i18n.T("This program was downloaded from the internet. Windows does not check it before it starts here, so open it only if you trust where it came from.")
	case originUnknown:
		return i18n.T("DuxNav could not find out whether this program was downloaded from the internet. Windows does not check that before it starts here.")
	}
	return ""
}

// cannotOpenTitle is the title of the message that f was not opened.
func cannotOpenTitle(f app.AdminFile) string {
	return i18n.Tf("Cannot open %s", showHidden(f.Entry.Name))
}

// openTitle is the title of the question whether to open f.
func openTitle(f app.AdminFile) string { return i18n.Tf("Open %s?", showHidden(f.Entry.Name)) }

// hiddenErr is the text of err for a question, see showHidden.
func hiddenErr(err error) string { return showHidden(i18n.ErrText(err)) }

// askAdminProgram asks whether to start the program f, which is p, as
// administrator. Enter alone never does that: Cancel is selected. What starts
// is p, whatever lies at the path of f by then.
func (u *Window) askAdminProgram(l *app.Lister, f app.AdminFile, p program) {
	if p.err != nil {
		u.tabError(l, cannotOpenTitle(f), i18n.Tf("This program cannot be started with your rights, and DuxNav cannot start it as administrator: %s.", hiddenErr(p.err)))
		return
	}
	text := []string{showHidden(f.Path)}
	if p.place != f.Path {
		text = append(text, i18n.Tf("It really lies here:\n%s", showHidden(p.place)))
	}
	if w := p.from.warning(); w != "" {
		text = append(text, w)
	}
	text = append(text,
		i18n.T("This program cannot be started with your rights. As administrator it can change everything on this computer."),
		i18n.T("Windows will ask for DuxNav, which then starts the program."))
	u.askTab(l, widget.Dialog{
		Title:   openTitle(f),
		Text:    strings.Join(text, "\n\n"),
		Buttons: []string{i18n.T("Open as administrator"), i18n.T("Cancel")},
		Cancel:  1,
	}, 1, func(r widget.DialogResult) {
		if r.Button == 0 {
			u.openAsAdmin(l, f, func(owner uintptr) error { return startAsAdmin(owner, p.place, p.id) })
		}
	})
}

// askAdminShortcut asks whether to start link, which the shortcut f holds, as
// administrator, as it wants to; start does it. Enter alone never does.
func (u *Window) askAdminShortcut(l *app.Lister, f app.AdminFile, link platform.Link, start func()) {
	args := showHidden(strings.TrimSpace(link.Args))
	if utf8.RuneCountInString(args) > maxExtraParams {
		u.tabError(l, cannotOpenTitle(f), i18n.T("This shortcut starts a program as administrator, but it passes more parameters than this question can show."))
		return
	}
	text := []string{i18n.Tf("This shortcut starts as administrator:\n%s", showHidden(link.Target))}
	if args != "" {
		text = append(text, i18n.Tf("With these parameters:\n%s", args))
	}
	if !app.SamePath(link.Dir, platform.StartDir(link.Target)) {
		text = append(text, i18n.Tf("In this working folder:\n%s", showHidden(link.Dir)))
	}
	text = append(text, i18n.T("As administrator it can change everything on this computer. Windows will ask too, but does not show all of this."))
	u.askTab(l, widget.Dialog{
		Title:   openTitle(f),
		Text:    strings.Join(text, "\n\n"),
		Buttons: []string{i18n.T("Open as administrator"), i18n.T("Cancel")},
		Cancel:  1,
	}, 1, func(r widget.DialogResult) {
		if r.Button == 0 {
			start()
		}
	})
}

// askAdminFile asks how to open the document f: as a copy if the settings
// allow it, or with its program as administrator unless o.err says why that
// is impossible. Enter alone never does the latter.
func (u *Window) askAdminFile(l *app.Lister, f app.AdminFile, o opener) {
	copies := u.settings.Lister.AdminCopies
	if !copies && o.err != nil {
		u.tabError(l, cannotOpenTitle(f), i18n.Tf("Programs cannot read this file with your rights, and it cannot be opened as administrator: %s.", hiddenErr(o.err))+
			"\n\n"+copiesOffHint())
		return
	}
	// One paragraph for each button, which starts with its label.
	text := []string{i18n.T("Your rights are not enough to open this file.")}
	d := widget.Dialog{Title: openTitle(f)}
	var actions []func() // of the buttons before Cancel
	if copies {
		size := app.FormatSize(f.Entry.Size)
		if o.runs {
			text = append(text, i18n.Tf("Open a copy (%s):\nThe copy is read-only, the original stays as it is. All your programs can read the copy until DuxNav exits. Opening the copy runs it with your rights.", size))
		} else {
			text = append(text, i18n.Tf("Open a copy (%s):\nThe copy is read-only, the original stays as it is. All your programs can read the copy until DuxNav exits.", size))
		}
		d.Buttons = append(d.Buttons, i18n.T("Open a copy"))
		actions = append(actions, func() { l.OpenCopy(f, u.copies.maker(f)) })
	}
	if o.err == nil {
		s := []string{i18n.Tf("Open as administrator, with this program:\n%s", showHidden(o.exe))}
		if o.extra != "" {
			s = append(s, i18n.Tf("Its file type passes these parameters:\n%s", o.extra))
		}
		if o.runs {
			s = append(s, i18n.T("It runs the file, which can then change everything on this computer."))
		} else {
			s = append(s, i18n.T("It can then change the file and everything else on this computer."))
		}
		text = append(text, strings.Join(s, "\n"))
		if w := o.from.fileWarning(); w != "" {
			text = append(text, w)
		}
		d.Buttons = append(d.Buttons, i18n.T("Open as administrator"))
		actions = append(actions, func() {
			u.openAsAdmin(l, f, func(owner uintptr) error {
				return runAdmin(o.exe, o.params, platform.StartDir(o.exe), true, owner)
			})
		})
	} else {
		text = append(text, i18n.Tf("It cannot be opened as administrator: %s.", hiddenErr(o.err)))
	}
	if !copies {
		text = append(text, copiesOffHint())
	}
	d.Text = strings.Join(text, "\n\n")
	d.Cancel = len(d.Buttons)
	d.Buttons = append(d.Buttons, i18n.T("Cancel"))
	def := 0
	if !copies {
		def = d.Cancel
	}
	u.askTab(l, d, def, func(r widget.DialogResult) {
		if r.Button >= 0 && r.Button < len(actions) {
			actions[r.Button]()
		}
	})
}

// copiesOffHint tells where copies are turned on. It names the setting as the
// panel shows it: in English until I1i1.
func copiesOffHint() string {
	return i18n.Tf("To open a copy instead, turn on \"%s\" in the settings, page Lister.", i18n.T(adminCopiesLabel))
}

// errCopiesOff: the setting was turned off after the question.
var errCopiesOff = i18n.Errorf("copies of files opened as admin are off in the settings")

// applyAdminCopies makes copies possible or not (lister.adminCopies);
// turning them off removes those there are, in the background.
func applyAdminCopies(u *Window) { u.copies.allow(u.settings.Lister.AdminCopies) }

// openAsAdmin runs start, which opens f and waits for the UAC prompt, in
// the background. Declining the prompt is no error.
func (u *Window) openAsAdmin(l *app.Lister, f app.AdminFile, start func(owner uintptr) error) {
	owner := u.hwnd()
	go func() {
		err := start(owner)
		if err == nil || errors.Is(err, platform.ErrDeclined) || errors.Is(err, elevation.ErrDeclined) {
			return
		}
		dlog.Errorf("open %s as administrator: %v", f.Path, err)
		u.post(func() { u.tabError(l, cannotOpenTitle(f), hiddenErr(err)) })
	}()
}

// adminCopies are the copies of files opened as admin that this window made.
type adminCopies struct {
	mu     sync.Mutex
	ctx    context.Context // ends on exit and when turned off
	cancel context.CancelFunc
	on     bool // lister.adminCopies
	ended  bool
	used   bool
	wg     sync.WaitGroup // being made

	// making is held for reading while a copy is made and for writing while
	// allow removes them: it must not remove one made after it.
	making sync.RWMutex
}

// allow makes copies possible, or ends those being made and removes all.
func (c *adminCopies) allow(on bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	was := c.on
	c.on = on
	if on || !was || c.ctx == nil || c.ended {
		return
	}
	c.cancel()
	c.ctx, c.cancel = nil, nil
	c.wg.Add(1) // the exit waits for it
	go func() {
		defer c.wg.Done()
		c.making.Lock()
		defer c.making.Unlock()
		if err := removeCopies(); err != nil {
			dlog.Printf("copies of files opened as admin: %v; left for the exit", err)
		}
	}()
}

// maker returns what copies f, for app.Lister.OpenCopy.
func (c *adminCopies) maker(f app.AdminFile) func(context.Context, func(int64)) (string, error) {
	return func(ctx context.Context, progress func(int64)) (string, error) {
		c.making.RLock()
		defer c.making.RUnlock()
		exit, err := c.begin()
		if err != nil {
			return "", err
		}
		defer c.wg.Done()
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		defer context.AfterFunc(exit, cancel)()
		return copyAdminFile(ctx, f, progress)
	}
}

// begin notes a copy (wg) and returns the context that ends on exit or
// when copies are turned off. After the exit it returns context.Canceled,
// while they are off errCopiesOff.
func (c *adminCopies) begin() (context.Context, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ended {
		return nil, context.Canceled
	}
	if !c.on {
		return nil, errCopiesOff
	}
	if c.ctx == nil {
		c.ctx, c.cancel = context.WithCancel(context.Background())
	}
	c.used = true
	c.wg.Add(1)
	return c.ctx, nil
}

// copyAdminFile copies f, read with administrator rights, to the temp folder.
func copyAdminFile(ctx context.Context, f app.AdminFile, progress func(int64)) (string, error) {
	src, ok := f.FS.(vfs.RangeReader)
	zones, ok2 := f.FS.(vfs.ZoneReader)
	if !ok || !ok2 {
		return "", vfs.ErrUnsupported
	}
	r, err := vfs.OpenRange(src, f.Path)
	if err != nil {
		return "", err
	}
	// The copy of a downloaded file must not look like one of this computer.
	zone, err := zones.ReadZone(f.Path)
	if err != nil {
		return "", err
	}
	return openCopy(ctx, stage.Source{
		Name:    f.Entry.Name,
		Data:    io.NewSectionReader(r, 0, r.Size()),
		Size:    r.Size(),
		ModTime: r.ModTime(),
		Zone:    zone.Data,
	}, progress)
}

// stop ends the copies being made, without waiting; no more are made.
func (c *adminCopies) stop() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ended = true
	if c.cancel != nil {
		c.cancel()
	}
}

// remove removes the copies after stop, within exitCopyWait: what is left
// goes at the next start (stage.Sweep).
func (c *adminCopies) remove() {
	c.mu.Lock()
	used := c.used
	c.mu.Unlock()
	if !used {
		return
	}
	done := make(chan error, 1)
	go func() {
		c.wg.Wait()
		done <- removeCopies()
	}()
	select {
	case err := <-done:
		if err != nil {
			dlog.Printf("copies of files opened as admin: %v; left for the next start", err)
		}
	case <-time.After(exitCopyWait):
		dlog.Printf("copies of files opened as admin: not removed after %v; left for the next start", exitCopyWait)
	}
}

package ui

import (
	"context"
	"errors"

	"os"
	"sync/atomic"
	"time"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/ui/widget"
	"github.com/waringer/DuxNav/internal/update"
	"github.com/waringer/DuxNav/internal/version"
)

// Variables for tests: the executable an update replaces, the folder of the
// stage and whether DuxNav was started as administrator, when main installs
// nothing (every program of the account can change the stage).
var (
	updateExe      = os.Executable
	updateStageDir = update.StageDir
	updateAsAdmin  = platform.ElevatedByUAC
)

// adminUpdateText is why nothing is installed then.
const adminUpdateText = i18n.Msg("DuxNav runs as administrator and does not install updates then. " +
	"Start it normally to update, or unpack the new version by hand if only administrators can change its folder.")

// updateTitle is the title of the dialogs about an update and the button.
const updateTitle = i18n.Msg("Update")

// stagedText says in the status when the release ready is installed.
func (u *Window) stagedText() string {
	if updateAsAdmin() {
		return i18n.Tf("%s is ready. Start DuxNav normally to install it", u.upd.inst.staged)
	}
	return i18n.Tf("%s is ready and will be installed at the next start", u.upd.inst.staged)
}

// stagedLine is stagedText for the line below the toolbars.
func (u *Window) stagedLine() string {
	if updateAsAdmin() {
		return i18n.Tf("DuxNav %s is ready. Start DuxNav normally to install it.", u.upd.inst.staged)
	}
	return i18n.Tf("DuxNav %s is ready and will be installed at the next start.", u.upd.inst.staged)
}

// updateInstall is the download of a release and the restart that
// installs it (V1c). The swap itself is done by main, before the window
// opens or after it closed (update.Pending, Stage.Install).
type updateInstall struct {
	dl       *updateDownload // the running download; nil if none
	staged   string          // the release ready to be installed; "" if none
	stagedBy *updateDownload // the download it came with; nil: found at the start
	stage    updateStage     // the folder it lies in
	err      error           // of the last download that ran unasked
	errAt    time.Time

	restart     bool   // the window closes to install and start anew
	updatedFrom string // the version the running one replaced; "" if none
	updatedSeen bool   // its line was closed
}

// updateDownload is a running download.
type updateDownload struct {
	tag         string
	cancel      context.CancelFunc
	manual      bool // asked for: restart once it is done, errors as dialog
	done, total atomic.Int64
	pct         atomic.Int32 // the last percentage drawn, -1 at first
	dropped     atomic.Bool  // its stage must not stay (dropDownload)
}

// percent is how much is loaded, -1 if the size is not known.
func (d *updateDownload) percent() int {
	t := d.total.Load()
	if t <= 0 {
		return -1
	}
	return int(d.done.Load() * 100 / t)
}

// loadUpdateStage reads at the start which release waits to be installed:
// one that failed to install is reported and removed, one for this
// executable that is newer is ready (its line offers Restart now).
func (u *Window) loadUpdateStage() {
	cur := appVersion()
	if !update.IsRelease(cur) {
		return // a dev build leaves the stage of a release alone
	}
	u.upd.inst.stage.start(func(dir string, err error) {
		if err != nil {
			return
		}
		exe, err := updateExe()
		if err != nil {
			return
		}
		st, err := update.Load(dir)
		if err != nil || !update.SamePath(st.Exe, exe) {
			return
		}
		if st.Failed != "" {
			update.Discard(dir)
			u.post(func() {
				// The reason is English in the file; ErrText knows some.
				u.showError(i18n.T(updateTitle), i18n.Tf("DuxNav %s could not be installed: %s", st.Tag, errors.New(st.Failed)))
			})
			return
		}
		if !update.Newer(st.Tag, cur) {
			return
		}
		u.post(func() {
			u.upd.inst.staged = st.Tag
			u.invalidate()
		})
	})
}

// applyUpdateInstall follows update.install: at "start" a release found
// is downloaded at once; at "ask" one downloaded already is dropped.
func applyUpdateInstall(u *Window) {
	c := &u.upd
	if u.settings.Update.InstallMode() == app.InstallAtStart {
		u.downloadFound()
		return
	}
	if c.inst.dl != nil && !c.inst.dl.manual {
		c.inst.dropDownload()
	}
	if c.inst.staged != "" {
		c.inst.dropStaged()
	}
}

// downloadFound starts the download of the release found, unasked, if
// update.install says so and it is not there yet.
func (u *Window) downloadFound() {
	c := &u.upd
	t := c.found.Tag
	if u.settings.Update.InstallMode() != app.InstallAtStart || t == "" || t == c.inst.staged || c.inst.dl != nil {
		return
	}
	u.startDownload(false, false)
}

// startDownload loads the release found on its own goroutine. manual is
// the button Update: once done, the window closes and DuxNav starts anew;
// an error is a dialog, one of the attestation a question (askUnverified).
// unverified loads it although its origin cannot be verified (asked for
// with Install anyway). A download that runs already only becomes manual.
func (u *Window) startDownload(manual, unverified bool) {
	c := &u.upd
	rel := c.found
	if !update.IsRelease(appVersion()) || rel.Tag == "" {
		return
	}
	if d := c.inst.dl; d != nil {
		d.manual = d.manual || manual
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	d := &updateDownload{tag: rel.Tag, cancel: cancel, manual: manual}
	d.pct.Store(-1)
	c.inst.dl = d
	from := appVersion()
	c.inst.stage.start(func(dir string, err error) {
		st, err := c.inst.stage.load(d, dir, func() (update.Stage, error) {
			if err != nil {
				return update.Stage{}, err
			}
			exe, err := updateExe()
			if err != nil {
				return update.Stage{}, err
			}
			return update.Download(ctx, rel, dir, exe, from, unverified, func(done, total int64) {
				d.done.Store(done)
				d.total.Store(total)
				if p := int32(d.percent()); p != d.pct.Load() {
					d.pct.Store(p)
					u.invalidate()
				}
			})
		})
		u.post(func() {
			cancel()
			if c.inst.dl != d { // dropped meanwhile, its stage too
				return
			}
			c.inst.dl = nil
			u.downloaded(d, st, err)
			u.invalidate()
		})
	})
	u.invalidate()
}

// downloaded takes the result of download d.
func (u *Window) downloaded(d *updateDownload, st update.Stage, err error) {
	c := &u.upd
	switch {
	case errors.Is(err, context.Canceled):
		dlog.Printf("update: download of %s cancelled", d.tag)
	case err != nil:
		dlog.Errorf("update: download of %s: %v", d.tag, err)
		if d.manual {
			u.closeAbout() // the dialog would wait behind it
		}
		if d.manual && errors.Is(err, update.ErrUnverified) {
			u.askUnverified(d.tag, err)
		} else if d.manual {
			u.showError(i18n.T(updateTitle), i18n.Tf("DuxNav %s cannot be downloaded: %v", d.tag, err))
		} else {
			c.inst.err, c.inst.errAt = err, time.Now()
		}
	default:
		dlog.Printf("update: %s downloaded and checked", st.Tag)
		c.inst.staged, c.inst.stagedBy, c.inst.err = st.Tag, d, nil
		if d.manual {
			restartUpdate(u)
		}
	}
}

// cancelDownload stops the running download.
func (u *Window) cancelDownload() {
	if u.upd.inst.dl != nil {
		u.upd.inst.dropDownload()
		u.invalidate()
	}
}

// restartForUpdate closes the window; main installs the release ready and
// starts DuxNav anew. Running jobs ask first, as on closing; kept running,
// nothing happens.
func (u *Window) restartForUpdate() { u.restartWith(nil) }

// restartWith is restartForUpdate that puts r (nil for none) in place of the
// configuration before DuxNav starts anew.
func (u *Window) restartWith(r *Restore) {
	restart := func() {
		u.restore = r
		u.upd.inst.restart = true
		if u.closeWindow != nil {
			u.closeWindow()
		}
	}
	if !u.jobs.quitOK && u.queue().Active() > 0 {
		u.closeAbout() // confirmQuit does not ask while a dialog is open
		u.confirmQuit(func() { u.post(restart) })
		return
	}
	restart()
}

// updateAction is the button that installs: its text and whether it does
// something now.
func (u *Window) updateAction() (string, bool) {
	c := &u.upd
	switch {
	case !update.IsRelease(appVersion()):
		return i18n.T(updateTitle), false
	case c.inst.staged != "":
		return i18n.T("Restart now"), true
	case c.inst.dl != nil:
		return i18n.T(updateTitle), !c.inst.dl.manual
	}
	return i18n.T(updateTitle), c.found.Tag != ""
}

// runUpdateAction is the button Update or Restart now. As administrator it
// only says why it does nothing.
func (u *Window) runUpdateAction() {
	if updateAsAdmin() {
		u.closeAbout() // the dialog would wait behind it
		u.showError(i18n.T(updateTitle), i18n.T(adminUpdateText))
		return
	}
	if u.upd.inst.staged != "" {
		restartUpdate(u)
		return
	}
	u.startDownload(true, false)
}

// askUnverified asks whether to install release tag although its origin
// cannot be verified (err); Install anyway loads it again without the
// check, then restarts as Update does. Cancel is the default. A download
// that ran unasked never gets here: it is only reported in the status, and
// Update asks.
func (u *Window) askUnverified(tag string, err error) {
	if ue, ok := errors.AsType[update.UnverifiedError](err); ok {
		err = ue.Reason // the text says the rest
	}
	u.ask(widget.Dialog{
		Title: i18n.T(updateTitle),
		Text: i18n.Tf("DuxNav %s could not be verified:\n%v\n\n"+
			"It may not have been built by the release workflow of DuxNav. Install anyway?", tag, err),
		Buttons: []string{i18n.T("Install anyway"), i18n.T("Cancel")},
		Cancel:  1,
	}, 1, func(r widget.DialogResult) {
		if r.Button == 0 && u.upd.found.Tag == tag {
			u.startDownload(true, true)
		}
	})
}

// releaseTag is the release the lines and What's new are about: the one
// ready, else the one found; "" if none.
func (u *Window) releaseTag() string {
	if t := u.upd.inst.staged; t != "" {
		return t
	}
	return u.upd.found.Tag
}

// releasePage is the page of release tag.
func releasePage(tag string) string { return version.Repo + "/releases/tag/" + tag }

// downloadText is the state of download d.
func downloadText(d *updateDownload) string {
	if p := d.percent(); p >= 0 {
		return i18n.Tf("Downloading DuxNav %s… %d%%", d.tag, p)
	}
	return i18n.Tf("Downloading DuxNav %s…", d.tag)
}

// restartUpdate is restartForUpdate, set in init: the settings lead to it
// and it to the jobs, which lead back to the settings (an initialization
// cycle otherwise).
var restartUpdate func(u *Window)

func init() { restartUpdate = (*Window).restartForUpdate }

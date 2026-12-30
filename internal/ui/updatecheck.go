package ui

import (
	"context"
	"errors"
	"image"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/ui/theme"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
	"github.com/waringer/DuxNav/internal/ui/widget"
	"github.com/waringer/DuxNav/internal/update"
	"github.com/waringer/DuxNav/internal/version"
)

// Variables for tests.
var (
	// appVersion is the version of the running build; only a release
	// asks GitHub.
	appVersion = version.Version
	// updateFirst is the wait after the start (or after switching the
	// check on) before the first check, updateEvery the wait between
	// checks.
	updateFirst = 10 * time.Second
	updateEvery = 24 * time.Hour
)

// releasesURL is the page of all releases, for Update PAGE before a check
// found one.
var releasesURL = version.Repo + "/releases"

// updateCheck is the check for new versions (V1): it runs on a timer
// while update.check is on, and on request ("Check now" in About,
// Update CHECK); one check at a time, each on its own goroutine.
type updateCheck struct {
	on    bool
	timer *time.Timer
	seq   int        // counts starts and stops of the timer: an old one does nothing
	run   *updateRun // the running check; nil if none

	found   update.Release // the newest release found; Tag "" if none
	checked time.Time      // of the last check that got an answer
	err     error          // of the last check, if it failed
	errAt   time.Time

	askLater  bool   // the question of the first start was closed with ×
	dismissed string // the release whose line was closed with × (also without settings.json)
	ask       updateAsk
	news      updateNews
	inst      updateInstall
}

// updateRun is a running check.
type updateRun struct {
	cancel context.CancelFunc
	manual bool // asked for: switching the timer off does not cancel it
}

// updateAsk is the line below the toolbars that asks at the first start
// whether to check for new versions.
type updateAsk struct {
	yes, no, close widget.Button

	// Of the last layout, in the window (tests); empty without.
	text                       string
	yesRect, noRect, closeRect image.Rectangle
}

// updateNews is the line below the toolbars that tells of a newer
// release, its download, that it is ready or that it was installed.
type updateNews struct {
	act, page, close widget.Button // act: Update, Restart now or Cancel

	// Of the last layout, in the window (tests); empty without.
	text                         string
	actText                      string
	actRect, pageRect, closeRect image.Rectangle
}

// Kinds of the line below the toolbars.
const (
	barNone     = iota
	barAsk      // the question of the first start
	barUpdated  // the running version was just installed
	barDownload // the download asked for runs
	barReady    // a release is downloaded, the next start installs it
	barNews     // a newer release is available
)

// applyUpdateCheck starts or stops the timer as update.check says; a
// build that is no release never checks.
func applyUpdateCheck(u *Window) {
	c := &u.upd
	if !u.settings.Update.CheckOn() || !update.IsRelease(appVersion()) {
		c.stop()
		return
	}
	if c.on {
		return
	}
	c.on = true
	c.schedule(u, updateFirst)
}

// preReleases reports whether the checks count pre-releases
// (update.channel).
func (u *Window) preReleases() bool {
	return u.settings.Update.ChannelFor(update.IsPreRelease(appVersion())) == app.ChannelPreRelease
}

// applyUpdateChannel follows update.channel: with releases only, a
// pre-release found is dropped, also its download unless asked for and a
// downloaded pre-release; then the check runs anew, with the timer on.
func applyUpdateChannel(u *Window) {
	c := &u.upd
	if !u.preReleases() {
		drop := c.found.Tag
		if !c.found.Pre {
			drop = ""
		}
		if drop != "" {
			c.found = update.Release{}
		}
		if d := c.inst.dl; d != nil && !d.manual && d.tag == drop {
			c.inst.dropDownload()
		}
		if s := c.inst.staged; s != "" && (s == drop || update.IsPreRelease(s)) {
			c.inst.dropStaged()
		}
	}
	if c.run != nil && !c.run.manual {
		c.run.cancel()
		c.run = nil
	}
	if c.on {
		c.seq++
		c.schedule(u, 0)
	}
}

// stop stops the timer and cancels a running check that was not asked
// for.
func (c *updateCheck) stop() {
	c.on = false
	c.seq++
	if c.timer != nil {
		c.timer.Stop()
		c.timer = nil
	}
	if c.run != nil && !c.run.manual {
		c.run.cancel()
		c.run = nil
	}
}

// close stops everything, at the end; a download stops too (Download
// removes what it loaded). It waits a moment for what still has to go; a
// stage that was completed and not cancelled stays for the next start.
func (c *updateCheck) close() {
	c.stop()
	if c.run != nil {
		c.run.cancel()
		c.run = nil
	}
	if c.inst.dl != nil {
		c.inst.dl.cancel()
		c.inst.dl = nil
	}
	c.inst.stage.wait(stageCloseWait)
}

// schedule runs a check after d, on the UI goroutine.
func (c *updateCheck) schedule(u *Window, d time.Duration) {
	if c.timer != nil {
		c.timer.Stop()
	}
	seq := c.seq
	c.timer = time.AfterFunc(d, func() {
		u.post(func() {
			if seq == c.seq {
				c.timer = nil
				u.startUpdateCheck(false)
			}
		})
	})
}

// startUpdateCheck asks GitHub on its own goroutine; the answer comes
// back with u.post, and while the timer is on, the next check follows
// updateEvery later. manual is a check asked for: it runs also with the
// timer off. A check that runs already is not started twice.
func (u *Window) startUpdateCheck(manual bool) {
	c := &u.upd
	if !update.IsRelease(appVersion()) {
		return
	}
	if c.run != nil {
		c.run.manual = c.run.manual || manual
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	r := &updateRun{cancel: cancel, manual: manual}
	c.run = r
	current, pre := appVersion(), u.preReleases()
	go func() {
		rel, ok, err := update.Check(ctx, current, pre)
		u.post(func() {
			cancel()
			if c.run != r {
				return // cancelled meanwhile
			}
			c.run = nil
			c.record(rel, ok, err, current)
			u.downloadFound()
			if c.on {
				c.schedule(u, updateEvery)
			}
			u.invalidate()
		})
	}()
	u.invalidate()
}

// record keeps the answer of a check. Errors are only logged: the check
// runs unasked, a dialog for each failed connection would annoy; About
// shows the last one.
func (c *updateCheck) record(r update.Release, ok bool, err error, current string) {
	now := time.Now()
	switch {
	case errors.Is(err, context.Canceled):
	case err != nil:
		c.err, c.errAt = err, now
		dlog.Errorf("update check: %v", err)
	case ok:
		c.found, c.checked, c.err = r, now, nil
		dlog.Printf("update check: %s is available", r.Tag)
	default:
		c.found, c.checked, c.err = update.Release{}, now, nil
		dlog.Printf("update check: %s is the newest version", current)
	}
}

// updateCheckNote is the note of update.check on the page Updates.
func updateCheckNote(*Window) (string, bool) {
	if v := appVersion(); !update.IsRelease(v) {
		return i18n.Tf("This build (%s) is no release and never checks.", v), false
	}
	return "", false
}

// clockOf is t for a status line: the time, with the day if not today.
func clockOf(t time.Time) string {
	if y, m, d := t.Date(); y == time.Now().Year() && m == time.Now().Month() && d == time.Now().Day() {
		return t.Format("15:04")
	}
	return t.Format(i18n.T("Jan 2, 15:04"))
}

// updateStatus is the line of About on the check: its text, whether it is
// an error, whether "Check now" goes and whether "What's new" shows.
func (u *Window) updateStatus() (s string, bad, canCheck, news bool) {
	c := &u.upd
	switch {
	case !update.IsRelease(appVersion()):
		return i18n.T("This build never checks for updates."), false, false, false
	case c.inst.dl != nil:
		return downloadText(c.inst.dl), false, c.run == nil, true
	case c.run != nil:
		return i18n.T("Checking for updates…"), false, false, u.releaseTag() != ""
	case c.inst.staged != "":
		return u.stagedText(), false, true, true
	case c.inst.err != nil && !c.inst.errAt.Before(c.checked) && !c.inst.errAt.Before(c.errAt):
		return i18n.Tf("Download failed at %s: %s", clockOf(c.inst.errAt), c.inst.err), true, true, c.found.Tag != ""
	case c.err != nil && !c.errAt.Before(c.checked):
		return i18n.Tf("Check failed at %s: %s", clockOf(c.errAt), c.err), true, true, c.found.Tag != ""
	case c.found.Tag != "":
		return i18n.Tf("%s is available (checked %s)", c.found.Tag, clockOf(c.checked)), false, true, true
	case !c.checked.IsZero():
		return i18n.Tf("Up to date (checked %s)", clockOf(c.checked)), false, true, false
	case u.settings.Update.CheckOn():
		return i18n.T("Not checked yet"), false, true, false
	}
	return i18n.T("Checks for updates are off"), false, true, false
}

// openURL opens url in the browser, off the UI thread (ShellExecute may
// block); an error is a dialog titled title.
func (u *Window) openURL(title, url string) {
	go func() {
		if err := app.OpenURL(url); err != nil {
			u.post(func() { u.showError(title, i18n.ErrText(err)) })
		}
	}()
}

// openReleasePage opens the page of the release found, else the list of
// releases.
func (u *Window) openReleasePage() {
	url := releasesURL
	switch t := u.releaseTag(); {
	case t == "":
	case t == u.upd.found.Tag && u.upd.found.URL != "":
		url = u.upd.found.URL
	default:
		url = releasePage(t)
	}
	u.openURL(i18n.T(whatsNew), url)
}

// updateAskShown reports whether the question of the first start shows:
// a release build whose settings do not say yet, as long as they can be
// saved.
func (u *Window) updateAskShown() bool {
	return u.settings.Update.Check == nil && !u.upd.askLater && u.settingsDoc != nil && update.IsRelease(appVersion())
}

// updateDismissed reports whether the line of release t was closed.
func (u *Window) updateDismissed(t string) bool {
	return t == u.settings.Update.Dismissed || t == u.upd.dismissed
}

// updateBarKind is the line below the toolbars that shows: the question,
// then that this version was installed, the download asked for, the
// release ready, a newer release (the last two until closed).
func (u *Window) updateBarKind() int {
	c := &u.upd
	switch {
	case u.updateAskShown():
		return barAsk
	case c.inst.updatedFrom != "" && !c.inst.updatedSeen:
		return barUpdated
	case c.inst.dl != nil && c.inst.dl.manual:
		return barDownload
	case c.inst.staged != "" && !u.updateDismissed(c.inst.staged):
		return barReady
	case c.found.Tag != "" && c.found.Tag != c.inst.staged && !u.updateDismissed(c.found.Tag):
		return barNews
	}
	return barNone
}

// updateBarEvents handles the buttons of the question and of the line on
// a release, before the layout: the line goes in the same frame.
func (u *Window) updateBarEvents(gtx layout.Context) {
	a, n := &u.upd.ask, &u.upd.news
	kind := u.updateBarKind()
	if kind == barAsk {
		switch {
		case a.yes.Clicked(gtx):
			u.answerUpdateAsk(true)
			u.updateBarDone(gtx)
		case a.no.Clicked(gtx):
			u.answerUpdateAsk(false)
			u.updateBarDone(gtx)
		case a.close.Clicked(gtx):
			u.upd.askLater = true // asked again at the next start
			u.updateBarDone(gtx)
		}
		return
	}
	switch {
	case kind == barNone:
	case n.act.Clicked(gtx):
		if kind == barDownload {
			u.cancelDownload()
			u.updateBarDone(gtx)
		} else {
			u.runButton(gtx, "Update INSTALL")
		}
	case n.page.Clicked(gtx):
		if kind == barUpdated {
			// Not Update PAGE: this version, not a newer one found.
			u.openURL(i18n.T(whatsNew), releasePage(appVersion()))
		} else {
			u.runButton(gtx, "Update PAGE")
		}
	case n.close.Clicked(gtx):
		switch kind {
		case barUpdated:
			u.upd.inst.updatedSeen = true
		case barDownload:
			u.cancelDownload()
		default:
			u.dismissUpdate()
		}
		u.updateBarDone(gtx)
	}
}

// updateBarDone gives the focus back to the list after a button of a line went
// with its line.
func (u *Window) updateBarDone(gtx layout.Context) {
	u.focusList = true
	gtx.Execute(op.InvalidateCmd{})
}

// answerUpdateAsk saves the answer to the question in update.check.
func (u *Window) answerUpdateAsk(on bool) {
	u.upd.askLater = true // also if saving fails
	for _, d := range settingDefs {
		if d.path == "update.check" {
			u.setSetting(d, on)
			return
		}
	}
}

// dismissUpdate hides the line of the release found until a newer one is
// found, saved in update.dismissed.
func (u *Window) dismissUpdate() {
	t := u.releaseTag()
	u.upd.dismissed = t // also if saving fails
	u.settings.Update.Dismissed = t
	u.saveSetting("update.dismissed", t)
}

// updateAskText is the question of the first start.
const updateAskText = i18n.Msg("Should DuxNav check GitHub for new versions once a day? You can change this on the page Updates of the settings.")

// whatsNew is the button to the page of a release.
const whatsNew = i18n.Msg("What's new")

// updateNewsText is the line of a newer release.
func updateNewsText(tag string) string {
	return i18n.Tf("DuxNav %s is available (this is %s).", tag, appVersion())
}

// layoutUpdateBar draws the question or the line of a newer release at y
// in the window, across the whole width, and returns its height; 0 if
// neither shows.
func (u *Window) layoutUpdateBar(gtx layout.Context, y int) int {
	a, n := &u.upd.ask, &u.upd.news
	a.text, a.yesRect, a.noRect, a.closeRect = "", image.Rectangle{}, image.Rectangle{}, image.Rectangle{}
	n.text, n.actText, n.actRect, n.pageRect, n.closeRect = "", "", image.Rectangle{}, image.Rectangle{}, image.Rectangle{}
	c := &u.upd
	kind := u.updateBarKind()
	switch kind {
	case barNone:
		return 0
	case barAsk:
		a.text = i18n.T(updateAskText)
		rs, h := u.layoutBar(gtx, y, a.text, []string{i18n.T("Yes"), i18n.T("No")}, []*widget.Button{&a.yes, &a.no}, &a.close)
		a.yesRect, a.noRect, a.closeRect = rs[0], rs[1], rs[2]
		return h
	case barUpdated:
		n.text = i18n.Tf("DuxNav %s was installed (was %s).", appVersion(), c.inst.updatedFrom)
		rs, h := u.layoutBar(gtx, y, n.text, []string{i18n.T(whatsNew)}, []*widget.Button{&n.page}, &n.close)
		n.pageRect, n.closeRect = rs[0], rs[1]
		return h
	case barDownload:
		n.text, n.actText = downloadText(c.inst.dl), i18n.T("Cancel")
		rs, h := u.layoutBar(gtx, y, n.text, []string{n.actText}, []*widget.Button{&n.act}, &n.close)
		n.actRect, n.closeRect = rs[0], rs[1]
		return h
	}
	if kind == barReady {
		n.text = u.stagedLine()
	} else {
		n.text = updateNewsText(c.found.Tag)
	}
	n.actText, _ = u.updateAction()
	rs, h := u.layoutBar(gtx, y, n.text, []string{n.actText, i18n.T(whatsNew)}, []*widget.Button{&n.act, &n.page}, &n.close)
	n.actRect, n.pageRect, n.closeRect = rs[0], rs[1], rs[2]
	return h
}

// layoutBar draws a line at y in the window, across the whole width: an
// icon, msg, the buttons labels and ×. The buttons that would leave msg
// less than bannerMinText go, the first ones first. It returns where the
// buttons and × went, in the window, and its height.
func (u *Window) layoutBar(gtx layout.Context, y int, msg string, labels []string, btns []*widget.Button, close *widget.Button) ([]image.Rectangle, int) {
	th := u.th
	w, h := gtx.Constraints.Max.X, gtx.Dp(th.BarHeight)
	defer op.Offset(image.Pt(0, y)).Push(gtx.Ops).Pop()
	theme.Fill(gtx, th.Bar, image.Pt(w, h+1))
	at := func(r image.Rectangle, f func(gtx layout.Context)) {
		st := op.Offset(r.Min).Push(gtx.Ops)
		g := gtx
		g.Constraints = layout.Exact(r.Size())
		f(g)
		st.Pop()
	}
	at(image.Rect(0, h, w, h+1), func(gtx layout.Context) { theme.Fill(gtx, th.Border, gtx.Constraints.Max) })

	// From the right: ×, then the buttons from the last, as far as the
	// text keeps its width.
	pad, left, right := gtx.Dp(th.Pad), h, w
	rs := make([]image.Rectangle, len(btns)+1)
	rs[len(btns)] = image.Rect(right-h, 0, right, h)
	right -= h
	for i := len(btns) - 1; i >= 0; i-- {
		bw := widget.ButtonsWidth(gtx, th, []string{labels[i]})
		if right-pad-bw-left < gtx.Dp(bannerMinText) {
			break
		}
		rs[i] = image.Rect(right-pad-bw, 2, right-pad, h-2)
		right = rs[i].Min.X
	}
	at(image.Rect(0, 0, h, h), func(gtx layout.Context) {
		if !widget.UIIcon(gtx, th, uiicons.About, th.Accent, gtx.Dp(th.UIIcon)) {
			th.Text(gtx, "i", text.Middle, th.Accent) //i18n:skip in place of an icon
		}
	})
	at(image.Rect(left, 0, max(right-pad, left), h), func(gtx layout.Context) { th.Text(gtx, msg, text.Start, th.Fg) })
	for i, b := range btns {
		if !rs[i].Empty() {
			at(rs[i], func(gtx layout.Context) { focusButton(gtx, th, b, labels[i], true) })
		}
	}
	at(rs[len(btns)], func(gtx layout.Context) { closeButton(gtx, th, close, false) })
	off := image.Pt(0, y)
	for i := range rs {
		if !rs[i].Empty() {
			rs[i] = rs[i].Add(off)
		}
	}
	return rs, h + 1
}

// errNoUpdate is Update INSTALL without a newer release.
var errNoUpdate = i18n.Errorf("INSTALL: no newer version was found yet; Update CHECK looks for one")

// registerUpdateCommand registers Update: CHECK shows About and checks
// now, PAGE opens the page of the release found (else the list of
// releases), INSTALL is the button Update or Restart now.
func registerUpdateCommand(r *command.Registry[*cmdCtx]) {
	r.Register(command.Spec[*cmdCtx]{
		Name: "Update",
		Args: flags("CHECK", "PAGE", "INSTALL"),
		CheckArgs: func(a command.Args) error {
			_, err := one("Update", a, "CHECK", "PAGE", "INSTALL")
			return err
		},
		Run: func(c *cmdCtx, a command.Args) error {
			if a.Has("PAGE") {
				c.u.openReleasePage()
				return nil
			}
			if a.Has("INSTALL") {
				if _, ok := c.u.updateAction(); !ok {
					if c.u.upd.inst.dl != nil {
						return nil // runs already, asked for
					}
					return errNoUpdate
				}
				c.u.runUpdateAction()
				return nil
			}
			c.u.showAbout()
			c.u.startUpdateCheck(true)
			return nil
		},
	})
}

// updatePending reports whether a newer release was found: buttons and
// items that lead to it show a dot (also after × on its line).
func (u *Window) updatePending() bool { return u.releaseTag() != "" }

// leadsToUpdate reports whether line shows the state of the check: About,
// Update or the page Updates.
func leadsToUpdate(line string) bool {
	name, rest, _ := strings.Cut(strings.TrimSpace(line), " ")
	switch {
	case strings.EqualFold(name, "About"), strings.EqualFold(name, "Update"):
		return true
	case strings.EqualFold(name, "Settings"):
		for _, a := range strings.Fields(rest) {
			if k, v, ok := strings.Cut(a, "="); ok && strings.EqualFold(k, "PAGE") && strings.EqualFold(v, "updates") {
				return true
			}
		}
	}
	return false
}

// buttonNotice reports whether toolbar button (or menu item) b shows the
// dot of a newer release: one of its lines, or of its menu, leads to it.
func (u *Window) buttonNotice(b toolButton) bool {
	if !u.updatePending() {
		return false
	}
	var leads func(b toolButton) bool
	leads = func(b toolButton) bool {
		for _, l := range b.Command {
			if leadsToUpdate(l) {
				return true
			}
		}
		for _, m := range b.Menu {
			if leads(m) {
				return true
			}
		}
		return false
	}
	return leads(b)
}

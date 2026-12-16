package ui

import (
	"image"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/ui/widget"
	"github.com/waringer/DuxNav/internal/update"
)

const (
	testRelease = "Alpha-2026-12-09.01"
	testNewer   = "Alpha-2026-12-20.01"
)

// updateSrv is the local server of updateServer; Load is the number of
// requests.
type updateSrv struct {
	atomic.Int32
	tag  atomic.Pointer[string] // the release it lists
	fail atomic.Bool            // answers 500
	pre  atomic.Bool            // marks the release as pre-release
}

// testPage is the page of the release the server lists with tag.
func testPage(tag string) string { return "https://example.test/releases/" + tag }

// updateServer makes the build a release (testRelease) unless dev, and
// lets the check ask a local server, which answers with testNewer (see
// updateSrv) after handler (if set) returns; it counts the requests. The
// first check comes at once.
func updateServer(t *testing.T, dev bool, handler func(r *http.Request)) *updateSrv {
	t.Helper()
	n := new(updateSrv)
	tag := testNewer
	n.tag.Store(&tag)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		if handler != nil {
			handler(r)
		}
		if n.fail.Load() {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		tag := *n.tag.Load()
		pre := "false"
		if n.pre.Load() {
			pre = "true"
		}
		w.Write([]byte(`[{"tag_name": "` + tag + `", "name": "newer", "html_url": "` + testPage(tag) + `", "prerelease": ` + pre + `}]`))
	}))
	oldVersion, oldAPI, oldFirst, oldEvery := appVersion, update.API, updateFirst, updateEvery
	if !dev {
		appVersion = func() string { return testRelease }
	}
	update.API, updateFirst, updateEvery = srv.URL, 10*time.Millisecond, time.Hour
	t.Cleanup(func() {
		appVersion, update.API, updateFirst, updateEvery = oldVersion, oldAPI, oldFirst, oldEvery
		srv.Close()
	})
	return n
}

// updateDriver is setPanelDriver whose check stops at the end of the
// test (the window is never closed).
func updateDriver(t *testing.T, data string) (*uiDriver, string) {
	t.Helper()
	d, file := setPanelDriver(t, data)
	t.Cleanup(func() { d.u.upd.close() })
	return d, file
}

// idle renders frames for a while.
func (d *uiDriver) idle(dur time.Duration) {
	for end := time.Now().Add(dur); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		d.frame()
	}
}

// savedCheck returns update.check as saved, nil if it is not.
func savedCheck(t *testing.T, d *uiDriver, file string) any {
	t.Helper()
	m, _ := savedSettings(t, d.u, file)["update"].(map[string]any)
	return m["check"]
}

// rectCenter is the middle of r.
func rectCenter(r image.Rectangle) f32.Point {
	return f32.Pt(float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2)
}

// TestUpdateAsk: a release build without update.check asks above the
// panes; Yes and No save the answer, Yes starts the check; × closes the
// question without saving.
func TestUpdateAsk(t *testing.T) {
	click := func(d *uiDriver, which string) {
		t.Helper()
		a := &d.u.upd.ask
		r := map[string]image.Rectangle{"yes": a.yesRect, "no": a.noRect, "close": a.closeRect}[which]
		d.click(rectCenter(r))
		d.frame()
	}
	shown := func(d *uiDriver, what string, want bool) {
		t.Helper()
		d.frame()
		a := &d.u.upd.ask
		if got := a.text != ""; got != want || got && (a.yesRect.Empty() || a.noRect.Empty() || a.closeRect.Empty()) {
			t.Fatalf("%s: question %q, Yes %v, No %v, × %v", what, a.text, a.yesRect, a.noRect, a.closeRect)
		}
		// Without the question the line of a newer release may show.
		if h := d.u.barTop; want && h == 0 || !want && d.u.upd.news.text == "" && h > 0 {
			t.Fatalf("%s: the panes start at %d", what, h)
		}
	}

	t.Run("yes", func(t *testing.T) {
		n := updateServer(t, false, nil)
		d, file := updateDriver(t, `{"version": 1}`)
		shown(d, "start", true)
		click(d, "yes")
		shown(d, "after Yes", false)
		if v := savedCheck(t, d, file); v != true {
			t.Fatalf("saved %v", v)
		}
		d.waitFor("the check", func() bool { return d.u.upd.found.Tag == testNewer })
		if n.Load() != 1 {
			t.Fatalf("%d requests", n.Load())
		}
	})
	t.Run("no", func(t *testing.T) {
		n := updateServer(t, false, nil)
		d, file := updateDriver(t, `{"version": 1}`)
		shown(d, "start", true)
		click(d, "no")
		shown(d, "after No", false)
		if v := savedCheck(t, d, file); v != false {
			t.Fatalf("saved %v", v)
		}
		d.idle(200 * time.Millisecond)
		if n.Load() != 0 || d.u.upd.on {
			t.Fatalf("%d requests, on %v", n.Load(), d.u.upd.on)
		}
	})
	t.Run("close", func(t *testing.T) {
		n := updateServer(t, false, nil)
		d, file := updateDriver(t, `{"version": 1}`)
		shown(d, "start", true)
		click(d, "close")
		shown(d, "after ×", false)
		if v := savedCheck(t, d, file); v != nil {
			t.Fatalf("saved %v", v)
		}
		d.idle(200 * time.Millisecond)
		if n.Load() != 0 {
			t.Fatalf("%d requests", n.Load())
		}
	})
	t.Run("answered", func(t *testing.T) {
		updateServer(t, false, nil)
		d, _ := updateDriver(t, `{"version": 1, "update": {"check": false}}`)
		shown(d, "start", false)
	})
}

// TestUpdateCheckDev: a build that is no release neither asks nor checks,
// also with update.check on.
func TestUpdateCheckDev(t *testing.T) {
	for _, data := range []string{`{"version": 1}`, `{"version": 1, "update": {"check": true}}`} {
		n := updateServer(t, true, nil)
		d, _ := updateDriver(t, data)
		d.idle(200 * time.Millisecond)
		if d.u.upd.ask.text != "" || n.Load() != 0 || d.u.upd.on {
			t.Fatalf("%s: question %q, %d requests, on %v", data, d.u.upd.ask.text, n.Load(), d.u.upd.on)
		}
		if note, _ := updateCheckNote(d.u); note == "" {
			t.Fatal("no note for the dev build")
		}
	}
}

// TestUpdateCheckOff: switching the check off cancels a running check and
// stops the timer; switching it on checks again.
func TestUpdateCheckOff(t *testing.T) {
	asked, cancelled := make(chan struct{}, 4), make(chan struct{}, 4)
	block := atomic.Bool{}
	block.Store(true)
	n := updateServer(t, false, func(r *http.Request) {
		asked <- struct{}{}
		if !block.Load() {
			return
		}
		select {
		case <-r.Context().Done():
			cancelled <- struct{}{}
		case <-time.After(10 * time.Second):
		}
	})
	d, file := updateDriver(t, `{"version": 1, "update": {"check": true}}`)
	if d.u.upd.ask.text != "" || !d.u.upd.on {
		t.Fatalf("question %q, on %v", d.u.upd.ask.text, d.u.upd.on)
	}
	// The timer posts the check to the UI goroutine: render frames while
	// waiting (a slow runner had finished settling before the timer fired,
	// and the posted check never ran).
	d.waitFor("the check", func() bool {
		select {
		case <-asked:
			return true
		default:
			return false
		}
	})
	d.runBar("Settings update.check=off")
	select {
	case <-cancelled:
	case <-time.After(5 * time.Second):
		t.Fatal("the running check was not cancelled")
	}
	if d.u.upd.on || d.u.upd.timer != nil || d.u.upd.run != nil {
		t.Fatalf("on %v, timer %v, running %v", d.u.upd.on, d.u.upd.timer != nil, d.u.upd.run != nil)
	}
	if v := savedCheck(t, d, file); v != false {
		t.Fatalf("saved %v", v)
	}
	d.idle(200 * time.Millisecond)
	if n.Load() != 1 || d.u.upd.found.Tag != "" {
		t.Fatalf("%d requests, found %q", n.Load(), d.u.upd.found.Tag)
	}

	block.Store(false)
	d.runBar("Settings update.check=on")
	d.waitFor("the check", func() bool { return d.u.upd.found.Tag == testNewer })
	if n.Load() != 2 || d.u.upd.timer == nil {
		t.Fatalf("%d requests, timer %v", n.Load(), d.u.upd.timer != nil)
	}
}

// savedUpdate returns update.key as saved, nil if it is not.
func savedUpdate(t *testing.T, d *uiDriver, file, key string) any {
	t.Helper()
	m, _ := savedSettings(t, d.u, file)["update"].(map[string]any)
	return m[key]
}

// clickRect clicks the middle of r.
func (d *uiDriver) clickRect(what string, r image.Rectangle) {
	d.t.Helper()
	if r.Empty() {
		d.t.Fatalf("%s is not shown", what)
	}
	d.click(rectCenter(r))
	d.frame()
}

// TestUpdateNews: a check that finds a newer release shows a line above
// the panes; What's new opens the page of the release, × hides the line
// for this release (saved), a newer release shows it again. While the
// question of the first start shows, the line does not.
func TestUpdateNews(t *testing.T) {
	t.Run("line", func(t *testing.T) {
		srv := updateServer(t, false, nil)
		opener := useFakeOpener(t)
		d, file := updateDriver(t, `{"version": 1, "update": {"check": true}}`)
		n := &d.u.upd.news
		d.waitFor("the line", func() bool { return n.text != "" })
		if n.text != updateNewsText(testNewer) || d.u.barTop == 0 {
			t.Fatalf("line %q, panes at %d", n.text, d.u.barTop)
		}
		d.clickRect("What's new", n.pageRect)
		d.waitFor("the page opened", func() bool { return len(opener.got()) > 0 })
		if o := opener.got(); len(o) != 1 || o[0] != testPage(testNewer) {
			t.Fatalf("opened %v", o)
		}
		d.clickRect("×", n.closeRect)
		d.frame()
		if n.text != "" || d.u.barTop != 0 {
			t.Fatalf("after ×: line %q, panes at %d", n.text, d.u.barTop)
		}
		if v := savedUpdate(t, d, file, "dismissed"); v != testNewer {
			t.Fatalf("saved %v", v)
		}
		// The same release again: no line.
		d.u.startUpdateCheck(true)
		d.waitFor("the check", func() bool { return d.u.upd.run == nil })
		d.frame()
		if n.text != "" || srv.Load() != 2 {
			t.Fatalf("same release: line %q, %d requests", n.text, srv.Load())
		}
		newer := "Alpha-2026-12-21.01"
		srv.tag.Store(&newer)
		d.u.startUpdateCheck(true)
		d.waitFor("the newer line", func() bool { return n.text == updateNewsText(newer) })
	})
	t.Run("question first", func(t *testing.T) {
		updateServer(t, false, nil)
		d, _ := updateDriver(t, `{"version": 1}`)
		d.u.startUpdateCheck(true)
		d.waitFor("the check", func() bool { return d.u.upd.found.Tag == testNewer })
		d.frame()
		if d.u.upd.ask.text == "" || d.u.upd.news.text != "" {
			t.Fatalf("question %q, line %q", d.u.upd.ask.text, d.u.upd.news.text)
		}
		d.clickRect("No", d.u.upd.ask.noRect)
		d.frame()
		if d.u.upd.news.text != updateNewsText(testNewer) {
			t.Fatalf("after No: line %q", d.u.upd.news.text)
		}
	})
}

// TestUpdateAbout: About tells how the check stands; Check now checks
// also with the check off (without starting the timer), What's new opens
// the release, an error is red in the line; a dev build has no Check
// now.
func TestUpdateAbout(t *testing.T) {
	click := func(d *uiDriver, what string, r image.Rectangle) {
		t.Helper()
		d.clickRect(what, r.Add(d.u.dlg.BodyOrigin()))
	}
	t.Run("release", func(t *testing.T) {
		srv := updateServer(t, false, nil)
		opener := useFakeOpener(t)
		d, _ := updateDriver(t, `{"version": 1, "update": {"check": false}}`)
		v := &d.u.about
		d.runBar("About")
		d.dialogIs(aboutTip)
		if v.status != "Checks for updates are off" || v.checkAt.Empty() || !v.newsAt.Empty() {
			t.Fatalf("status %q, Check now %v, What's new %v", v.status, v.checkAt, v.newsAt)
		}
		click(d, "Check now", v.checkAt)
		d.waitFor("the answer", func() bool { return v.status == testNewer+" is available (checked "+clockOf(d.u.upd.checked)+")" })
		if srv.Load() != 1 || d.u.upd.timer != nil || v.newsAt.Empty() || !d.u.dlg.IsOpen() {
			t.Fatalf("%d requests, timer %v, What's new %v, open %v", srv.Load(), d.u.upd.timer != nil, v.newsAt, d.u.dlg.IsOpen())
		}
		click(d, "What's new", v.newsAt)
		d.waitFor("the page opened", func() bool { return len(opener.got()) > 0 })
		if o := opener.got(); o[0] != testPage(testNewer) {
			t.Fatalf("opened %v", o)
		}
		srv.fail.Store(true)
		click(d, "Check now", v.checkAt)
		d.waitFor("the error", func() bool { return v.statusBad })
		if !strings.Contains(v.status, "500") || !strings.HasPrefix(v.status, "Check failed at ") {
			t.Fatalf("status %q", v.status)
		}
	})
	t.Run("dev", func(t *testing.T) {
		srv := updateServer(t, true, nil)
		d, _ := updateDriver(t, `{"version": 1, "update": {"check": true}}`)
		v := &d.u.about
		d.runBar("About")
		d.dialogIs(aboutTip)
		if v.status != "This build never checks for updates." || !v.checkAt.Empty() || srv.Load() != 0 {
			t.Fatalf("status %q, Check now %v, %d requests", v.status, v.checkAt, srv.Load())
		}
	})
}

// TestUpdateCommand: Update CHECK shows About and checks; Update PAGE
// opens the release found, before that the list of releases.
func TestUpdateCommand(t *testing.T) {
	srv := updateServer(t, false, nil)
	opener := useFakeOpener(t)
	d, _ := updateDriver(t, `{"version": 1, "update": {"check": false}}`)
	d.runBar("Update PAGE")
	d.waitFor("the list opened", func() bool { return len(opener.got()) == 1 })
	if o := opener.got(); o[0] != releasesURL {
		t.Fatalf("opened %v", o)
	}
	d.runBar("Update CHECK")
	d.dialogIs(aboutTip)
	d.waitFor("the check", func() bool { return d.u.upd.found.Tag == testNewer })
	if srv.Load() != 1 {
		t.Fatalf("%d requests", srv.Load())
	}
	d.key(key.NameEscape, 0)
	d.settle()
	d.runBar("Update PAGE")
	d.waitFor("the page opened", func() bool { return len(opener.got()) == 2 })
	if o := opener.got(); o[1] != testPage(testNewer) {
		t.Fatalf("opened %v", o)
	}
}

// TestUpdateCheckOnce: a check asked for while one runs starts none, and
// switching the check off does not cancel a check asked for.
func TestUpdateCheckOnce(t *testing.T) {
	release := make(chan struct{})
	srv := updateServer(t, false, func(r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		case <-time.After(10 * time.Second):
		}
	})
	updateFirst = time.Hour // the timer runs, but does not check
	d, _ := updateDriver(t, `{"version": 1, "update": {"check": true}}`)
	if !d.u.upd.on {
		t.Fatal("the check is off")
	}
	d.u.startUpdateCheck(true)
	d.waitFor("the request", func() bool { return srv.Load() == 1 })
	d.u.startUpdateCheck(true)
	d.runBar("Settings update.check=off")
	close(release)
	d.waitFor("the answer", func() bool { return d.u.upd.found.Tag == testNewer })
	if d.u.upd.run != nil || srv.Load() != 1 {
		t.Fatalf("running %v, %d requests", d.u.upd.run != nil, srv.Load())
	}
}

// buttonOf returns the index in setActions of the button labelled label.
func buttonOf(t *testing.T, label string) int {
	t.Helper()
	for k, a := range setActions {
		if a.button == label {
			return k
		}
	}
	t.Fatalf("no button %q", label)
	return -1
}

// updatesPage opens the panel at the page Updates.
func (d *uiDriver) updatesPage() {
	d.t.Helper()
	d.openSettings()
	if err := d.u.runCommandOn(d.gtx(), d.u.toolbarTarget(), "Settings PAGE=updates", nil); err != nil {
		d.t.Fatal(err)
	}
	d.settleFocus()
}

// TestUpdateSettingsPage: the page Updates shows how the check stands,
// Check now checks (also with the check off), What's new opens the
// release once one is found, a failed check is red; the page has the dot
// while a release is found. A dev build cannot check.
func TestUpdateSettingsPage(t *testing.T) {
	check, news := buttonOf(t, "Check now"), buttonOf(t, "What's new")
	t.Run("release", func(t *testing.T) {
		srv := updateServer(t, false, nil)
		opener := useFakeOpener(t)
		d, _ := updateDriver(t, `{"version": 1, "update": {"check": false}}`)
		p := &d.u.setPanel
		d.updatesPage()
		if p.actionNote[check] != "Checks for updates are off" || p.actionOff[check] || !p.actionOff[news] || p.pages.Notices[setPageUpdates] {
			t.Fatalf("note %q, Check now off %v, What's new off %v, dot %v", p.actionNote[check], p.actionOff[check], p.actionOff[news], p.pages.Notices[setPageUpdates])
		}
		d.clickAction(check)
		d.waitFor("the answer", func() bool { return strings.HasPrefix(p.actionNote[check], testNewer+" is available") })
		d.frame()
		if srv.Load() != 1 || d.u.upd.timer != nil || p.actionOff[news] || !p.show || !p.pages.Notices[setPageUpdates] {
			t.Fatalf("%d requests, timer %v, What's new off %v, shown %v, dot %v", srv.Load(), d.u.upd.timer != nil, p.actionOff[news], p.show, p.pages.Notices[setPageUpdates])
		}
		// × on the line above the panel (clickAction counts without it):
		// the dot stays.
		if d.u.upd.news.text == "" {
			t.Fatal("no line of the newer release")
		}
		d.clickRect("×", d.u.upd.news.closeRect)
		d.frame()
		if d.u.barTop != 0 || !p.pages.Notices[setPageUpdates] {
			t.Fatalf("after ×: panel at %d, dot %v", d.u.barTop, p.pages.Notices[setPageUpdates])
		}
		d.clickAction(news)
		d.waitFor("the page opened", func() bool { return len(opener.got()) > 0 })
		if o := opener.got(); o[0] != testPage(testNewer) {
			t.Fatalf("opened %v", o)
		}
		srv.fail.Store(true)
		d.clickAction(check)
		d.waitFor("the error", func() bool { return strings.HasPrefix(p.actionNote[check], "Check failed at ") })
	})
	t.Run("dev", func(t *testing.T) {
		srv := updateServer(t, true, nil)
		d, _ := updateDriver(t, `{"version": 1, "update": {"check": true}}`)
		p := &d.u.setPanel
		d.updatesPage()
		if p.actionNote[check] != "This build never checks for updates." || !p.actionOff[check] || srv.Load() != 0 {
			t.Fatalf("note %q, Check now off %v, %d requests", p.actionNote[check], p.actionOff[check], srv.Load())
		}
	})
	t.Run("search", func(t *testing.T) {
		updateServer(t, true, nil)
		d, _ := updateDriver(t, `{"version": 1}`)
		d.openSettings()
		d.search("github")
		var found bool
		for _, i := range d.u.setPanel.formItems() {
			found = found || i >= 0 && i < len(settingDefs) && settingDefs[i].path == "update.check"
		}
		if !found {
			t.Fatal("the search does not find the check")
		}
	})
}

// TestUpdateNotice: once a newer release is found, the buttons and menu
// items that lead to it (About, Update, Settings PAGE=updates) show a
// dot, also after × on the line; in the default toolbars the settings
// button and its item About.
func TestUpdateNotice(t *testing.T) {
	updateServer(t, false, nil)
	d := toolbarDriver(t, "", "a.txt")
	t.Cleanup(func() { d.u.upd.close() })
	x := d.u.toolbarTarget()
	gear := func() (bar, k int, b widget.ToolButton) {
		for i := range d.u.toolbars {
			for k, it := range d.u.toolbarItems(i, x) {
				if strings.HasPrefix(it.Tip, "Settings") {
					return i, k, it
				}
			}
		}
		t.Fatal("no settings button")
		return
	}
	if _, _, b := gear(); b.Notice {
		t.Fatal("dot before a check")
	}
	d.u.startUpdateCheck(true)
	d.waitFor("the check", func() bool { return d.u.upd.found.Tag == testNewer })
	d.u.dismissUpdate()
	bar, k, b := gear()
	if !b.Notice || !strings.HasSuffix(b.Tip, " – DuxNav "+testNewer+" is available") {
		t.Fatalf("settings button: dot %v, tip %q", b.Notice, b.Tip)
	}
	tv := &d.u.toolbars[bar]
	d.u.toolbarMenu(tv, bar, k, x, image.Rect(0, 0, 10, 10))
	d.frame()
	for _, it := range d.u.menu.Menu(0).Items {
		if it.Notice != (it.Label == "About") {
			t.Errorf("menu item %q: dot %v", it.Label, it.Notice)
		}
	}
	for line, want := range map[string]bool{
		"Update CHECK": true, "about": true, "Settings PAGE=updates": true,
		"Settings PAGE=lister": false, "Settings": false, "Go PATH=C:\\": false,
	} {
		if got := d.u.buttonNotice(toolButton{Command: cmdLines{line}}); got != want {
			t.Errorf("%q: dot %v, want %v", line, got, want)
		}
	}
}

// TestUpdateChannel: with releases only, a newer pre-release is not
// offered; switching to pre-releases checks at once and finds it,
// switching back drops it and checks again. Without update.channel an
// Alpha build looks for pre-releases.
func TestUpdateChannel(t *testing.T) {
	n := updateServer(t, false, nil)
	n.pre.Store(true)
	d, file := updateDriver(t, `{"version": 1, "update": {"check": true, "channel": "release"}}`)
	d.waitFor("the first check", func() bool { return n.Load() == 1 && d.u.upd.run == nil && !d.u.upd.checked.IsZero() })
	if d.u.upd.found.Tag != "" {
		t.Fatalf("releases only found %q", d.u.upd.found.Tag)
	}

	d.runBar("Settings update.channel=prerelease")
	d.waitFor("the check with pre-releases", func() bool { return d.u.upd.found.Tag == testNewer })
	if v := savedUpdate(t, d, file, "channel"); v != "prerelease" || n.Load() != 2 {
		t.Fatalf("saved %v, %d requests", v, n.Load())
	}

	d.runBar("Settings update.channel=release")
	if d.u.upd.found.Tag != "" {
		t.Fatalf("the pre-release %q stays", d.u.upd.found.Tag)
	}
	d.waitFor("the check with releases only", func() bool { return n.Load() == 3 && d.u.upd.run == nil })
	d.idle(100 * time.Millisecond)
	if d.u.upd.found.Tag != "" {
		t.Fatalf("found %q", d.u.upd.found.Tag)
	}

	d.u.settings.Update.Channel = ""
	if !d.u.preReleases() {
		t.Fatal("an Alpha build without update.channel looks for releases only")
	}
}

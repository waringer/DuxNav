package ui

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/update"
)

// installSrv serves testNewer with a ZIP for this system and its
// checksum and an attestation by updateSigner; the ZIP waits while gate is
// set, and fails with 404 when missing is set.
type installSrv struct {
	gate     atomic.Pointer[chan struct{}]
	missing  atomic.Bool
	unsigned atomic.Bool // the attestation is missing (404)
	zips     atomic.Int32
}

// open lets a waiting download go on.
func (s *installSrv) open() {
	if g := s.gate.Swap(nil); g != nil {
		close(*g)
	}
}

// installServer makes the build a release (testRelease) whose check finds
// testNewer at once, with a download; the executable to replace is a file
// in a temporary folder, the stage lies in the configuration of the test.
// It returns the server and the stage folder.
func installServer(t *testing.T) (*installSrv, string) {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	w, _ := z.Create(update.ExeName)
	w.Write([]byte("new exe"))
	z.Close()
	data := b.Bytes()
	sum := sha256.Sum256(data)
	bundle := updateSigner.Bundle(testNewer, update.AssetName(testNewer), hex.EncodeToString(sum[:]))
	s := new(installSrv)
	var base string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/sums":
			w.Write([]byte(hex.EncodeToString(sum[:]) + "  " + update.AssetName(testNewer) + "\n"))
		case "/bundle":
			if s.unsigned.Load() {
				http.NotFound(w, r)
				return
			}
			w.Write(bundle)
		case "/zip":
			s.zips.Add(1)
			if g := s.gate.Load(); g != nil {
				select {
				case <-*g:
				case <-r.Context().Done():
					return
				}
			}
			if s.missing.Load() {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Length", strconv.Itoa(len(data)))
			w.Write(data)
		default:
			w.Write([]byte(`[{"tag_name": "` + testNewer + `", "name": "newer", "html_url": "` + testPage(testNewer) + `", "assets": [
				{"name": "` + update.AssetName(testNewer) + `", "browser_download_url": "` + base + `/zip"},
				{"name": "` + update.SumsName + `", "browser_download_url": "` + base + `/sums"},
				{"name": "` + update.BundleName(update.AssetName(testNewer)) + `", "browser_download_url": "` + base + `/bundle"}]}]`))
		}
	}))
	base = srv.URL
	exe := filepath.Join(t.TempDir(), update.ExeName)
	os.WriteFile(exe, []byte("old exe"), 0o755)
	// Never the real configuration: the stage lies in a folder of the
	// test, set before any driver (which sets the configuration later).
	dir := filepath.Join(t.TempDir(), "update")
	oldVersion, oldFirst, oldEvery := appVersion, updateFirst, updateEvery
	appVersion = func() string { return testRelease }
	updateFirst, updateEvery = 10*time.Millisecond, time.Hour
	updateAPIHook.use(t, srv.Config.Handler.ServeHTTP)
	updateExeHook.use(t, func() (string, error) { return exe, nil })
	updateStageDirHook.use(t, func() (string, error) { return dir, nil })
	t.Cleanup(func() {
		s.open()
		appVersion, updateFirst, updateEvery = oldVersion, oldFirst, oldEvery
		srv.Close()
	})
	return s, dir
}

// gated makes the next download wait for s.open.
func (s *installSrv) gated() {
	g := make(chan struct{})
	s.gate.Store(&g)
}

// installDriver is updateDriver for the server of installServer; closing
// the window only counts.
func installDriver(t *testing.T, data string) (*uiDriver, *atomic.Int32) {
	t.Helper()
	d, _ := updateDriver(t, data)
	closes := new(atomic.Int32)
	d.u.closeWindow = func() { closes.Add(1) }
	return d, closes
}

// staged reports the tag of the stage in dir, "" if none.
func staged(dir string) string {
	st, err := update.Load(dir)
	if err != nil {
		return ""
	}
	return st.Tag
}

// TestUpdateInstallAsk: with update.install "ask" the line of a newer
// release offers Update; it downloads with its progress in the line,
// then the window closes to restart. Cancel stops the download and
// leaves nothing; a failed download is a dialog, without a restart.
func TestUpdateInstallAsk(t *testing.T) {
	t.Run("update", func(t *testing.T) {
		s, dir := installServer(t)
		d, closes := installDriver(t, `{"version": 1, "update": {"check": true}}`)
		n := &d.u.upd.news
		d.waitFor("the line", func() bool { return n.text != "" })
		d.idle(150 * time.Millisecond) // "ask" downloads nothing unasked
		if n.actText != "Update" || n.text != updateNewsText(testNewer) || s.zips.Load() != 0 {
			t.Fatalf("line %q, button %q, %d downloads before Update", n.text, n.actText, s.zips.Load())
		}
		s.gated()
		d.clickRect("Update", n.actRect)
		d.waitFor("the download", func() bool { return s.zips.Load() == 1 })
		d.frame()
		if !strings.HasPrefix(n.text, "Downloading DuxNav "+testNewer+"…") || n.actText != "Cancel" {
			t.Fatalf("while loading: line %q, button %q", n.text, n.actText)
		}
		if closes.Load() != 0 || d.u.upd.inst.restart {
			t.Fatal("restart before the download is done")
		}
		s.open()
		d.waitFor("the restart", func() bool { return closes.Load() == 1 })
		if !d.u.upd.inst.restart || d.u.upd.inst.staged != testNewer || staged(dir) != testNewer {
			t.Fatalf("restart %v, staged %q, stage %q", d.u.upd.inst.restart, d.u.upd.inst.staged, staged(dir))
		}
	})
	t.Run("cancel", func(t *testing.T) {
		s, dir := installServer(t)
		d, closes := installDriver(t, `{"version": 1, "update": {"check": true}}`)
		n := &d.u.upd.news
		d.waitFor("the line", func() bool { return n.text != "" })
		s.gated()
		d.clickRect("Update", n.actRect)
		d.waitFor("the download", func() bool { return s.zips.Load() == 1 })
		d.frame()
		d.clickRect("Cancel", n.actRect)
		if d.u.upd.inst.dl != nil || n.text != updateNewsText(testNewer) {
			t.Fatalf("after Cancel: download %v, line %q", d.u.upd.inst.dl, n.text)
		}
		s.open()
		d.waitFor("the stage dropped", func() bool { _, err := os.Stat(dir); return errors.Is(err, os.ErrNotExist) })
		d.idle(100 * time.Millisecond)
		if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) || closes.Load() != 0 || d.u.dlg.IsOpen() {
			t.Fatalf("stage %v, %d closes, dialog %q", err, closes.Load(), d.u.dlg.Text)
		}
	})
	// Cancel when the stage is complete but the window has not heard of it.
	t.Run("cancel when done", func(t *testing.T) {
		s, dir := installServer(t)
		d, closes := installDriver(t, `{"version": 1, "update": {"check": true}}`)
		n := &d.u.upd.news
		d.waitFor("the line", func() bool { return n.text != "" })
		s.gated()
		d.clickRect("Update", n.actRect)
		d.waitFor("the download", func() bool { return s.zips.Load() == 1 })
		s.open()
		// No frame here: it would take the result of the download.
		for end := time.Now().Add(20 * time.Second); staged(dir) == ""; time.Sleep(time.Millisecond) {
			if time.Now().After(end) {
				t.Fatal("timeout waiting for the stage")
			}
		}
		d.u.cancelDownload()
		d.waitFor("the stage dropped", func() bool { _, err := os.Stat(dir); return errors.Is(err, os.ErrNotExist) })
		d.idle(100 * time.Millisecond)
		if closes.Load() != 0 || d.u.dlg.IsOpen() || d.u.upd.inst.staged != "" {
			t.Fatalf("%d closes, dialog %q, staged %q", closes.Load(), d.u.dlg.Text, d.u.upd.inst.staged)
		}
	})
	t.Run("error", func(t *testing.T) {
		s, _ := installServer(t)
		s.missing.Store(true)
		d, closes := installDriver(t, `{"version": 1, "update": {"check": true}}`)
		n := &d.u.upd.news
		d.waitFor("the line", func() bool { return n.text != "" })
		d.clickRect("Update", n.actRect)
		d.waitFor("the dialog", func() bool { return d.u.dlg.IsOpen() })
		if d.u.dlg.Title != "Update" || !strings.Contains(d.u.dlg.Text, "cannot be downloaded") || closes.Load() != 0 {
			t.Fatalf("dialog %q %q, %d closes", d.u.dlg.Title, d.u.dlg.Text, closes.Load())
		}
	})
}

// TestUpdateInstallUnverified: Update of a release whose attestation is
// missing asks, with Cancel as default; Cancel loads nothing, Install
// anyway loads it and restarts. A download that runs unasked does not ask
// and installs nothing: the status has the reason, and Update asks.
func TestUpdateInstallUnverified(t *testing.T) {
	ask := func(t *testing.T, d *uiDriver) {
		t.Helper()
		d.waitFor("the question", func() bool { return d.u.dlg.IsOpen() })
		if d.u.dlg.Title != "Update" || !strings.Contains(d.u.dlg.Text, "DuxNav "+testNewer+" could not be verified:\nthe attestation cannot be loaded") ||
			strings.Contains(d.u.dlg.Text, "origin") || d.u.dlg.Buttons[0] != "Install anyway" || d.u.dlg.Selected() != 1 {
			t.Fatalf("dialog %q %q %v, selected %d", d.u.dlg.Title, d.u.dlg.Text, d.u.dlg.Buttons, d.u.dlg.Selected())
		}
	}
	t.Run("cancel", func(t *testing.T) {
		s, dir := installServer(t)
		s.unsigned.Store(true)
		d, closes := installDriver(t, `{"version": 1, "update": {"check": true}}`)
		n := &d.u.upd.news
		d.waitFor("the line", func() bool { return n.text != "" })
		d.clickRect("Update", n.actRect)
		ask(t, d)
		d.key(key.NameReturn, 0) // Cancel
		d.idle(100 * time.Millisecond)
		if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) || s.zips.Load() != 0 || closes.Load() != 0 || d.u.dlg.IsOpen() {
			t.Fatalf("stage %v, %d downloads, %d closes, dialog %v", err, s.zips.Load(), closes.Load(), d.u.dlg.IsOpen())
		}
	})
	t.Run("install anyway", func(t *testing.T) {
		s, dir := installServer(t)
		s.unsigned.Store(true)
		d, closes := installDriver(t, `{"version": 1, "update": {"check": true}}`)
		n := &d.u.upd.news
		d.waitFor("the line", func() bool { return n.text != "" })
		d.clickRect("Update", n.actRect)
		ask(t, d)
		d.key(key.NameLeftArrow, 0)
		d.key(key.NameReturn, 0) // Install anyway
		d.waitFor("the restart", func() bool { return closes.Load() == 1 })
		if s.zips.Load() != 1 || staged(dir) != testNewer || !d.u.upd.inst.restart {
			t.Fatalf("%d downloads, stage %q, restart %v", s.zips.Load(), staged(dir), d.u.upd.inst.restart)
		}
	})
	t.Run("unasked", func(t *testing.T) {
		s, dir := installServer(t)
		s.unsigned.Store(true)
		d, closes := installDriver(t, `{"version": 1, "update": {"check": true, "install": "start"}}`)
		n := &d.u.upd.news
		d.waitFor("the failed download", func() bool { return d.u.upd.inst.err != nil })
		d.idle(100 * time.Millisecond)
		if d.u.dlg.IsOpen() || s.zips.Load() != 0 || staged(dir) != "" || closes.Load() != 0 {
			t.Fatalf("dialog %q, %d downloads, stage %q, %d closes", d.u.dlg.Text, s.zips.Load(), staged(dir), closes.Load())
		}
		if st, _, _, _ := d.u.updateStatus(); !strings.Contains(st, "cannot be verified") {
			t.Errorf("status %q", st)
		}
		d.frame()
		if n.actText != "Update" {
			t.Fatalf("button %q", n.actText)
		}
		d.clickRect("Update", n.actRect)
		ask(t, d)
	})
}

// TestUpdateInstallAtStart: with "start" a release found downloads
// unasked; the line says it is ready and offers Restart now, which
// closes the window. Switching to "ask" drops the stage.
func TestUpdateInstallAtStart(t *testing.T) {
	s, dir := installServer(t)
	d, closes := installDriver(t, `{"version": 1, "update": {"check": true, "install": "start"}}`)
	n := &d.u.upd.news
	d.waitFor("the stage", func() bool { return d.u.upd.inst.staged != "" })
	d.frame()
	if s.zips.Load() != 1 || staged(dir) != testNewer || closes.Load() != 0 {
		t.Fatalf("%d downloads, stage %q, %d closes", s.zips.Load(), staged(dir), closes.Load())
	}
	if n.text != "DuxNav "+testNewer+" is ready and will be installed at the next start." || n.actText != "Restart now" {
		t.Fatalf("line %q, button %q", n.text, n.actText)
	}
	if st, _, _, _ := d.u.updateStatus(); !strings.Contains(st, "ready") {
		t.Errorf("status %q", st)
	}
	d.clickRect("Restart now", n.actRect)
	if closes.Load() != 1 || !d.u.upd.inst.restart {
		t.Fatalf("%d closes, restart %v", closes.Load(), d.u.upd.inst.restart)
	}
	d.u.upd.inst.restart = false
	d.u.setSetting(settingDefs[defIndex(t, "update.install")], app.InstallAsk)
	d.waitFor("the stage dropped", func() bool { _, err := os.Stat(dir); return errors.Is(err, os.ErrNotExist) })
	d.frame()
	if d.u.upd.inst.staged != "" || n.actText != "Update" {
		t.Fatalf("staged %q, button %q", d.u.upd.inst.staged, n.actText)
	}
}

// TestUpdateStageAtStart: a stage left for this executable shows as ready
// from the start, one whose installing failed is a dialog and goes, one
// for another executable stays; a dev build leaves all alone.
func TestUpdateStageAtStart(t *testing.T) {
	stage := func(t *testing.T, failed string, other bool) string {
		t.Helper()
		_, dir := installServer(t)
		exe, _ := updateExe()
		if other {
			exe += "2"
		}
		rel, ok, err := update.Check(t.Context(), testRelease, true)
		if err != nil || !ok {
			t.Fatal(ok, err)
		}
		st, err := update.Download(t.Context(), rel, dir, exe, testRelease, false, nil)
		if err != nil {
			t.Fatal(err)
		}
		if failed != "" {
			st.MarkFailed(errors.New(failed))
		}
		return dir
	}
	t.Run("ready", func(t *testing.T) {
		stage(t, "", false)
		d, _ := installDriver(t, `{"version": 1, "update": {"check": false}}`)
		d.waitFor("ready", func() bool { return d.u.upd.inst.staged == testNewer })
		d.frame()
		if n := &d.u.upd.news; n.actText != "Restart now" || !d.u.updatePending() {
			t.Fatalf("line %q, button %q", n.text, n.actText)
		}
	})
	t.Run("failed", func(t *testing.T) {
		dir := stage(t, "access denied", false)
		d, _ := installDriver(t, `{"version": 1, "update": {"check": false}}`)
		d.waitFor("the dialog", func() bool { return d.u.dlg.IsOpen() })
		if !strings.Contains(d.u.dlg.Text, testNewer+" could not be installed: access denied") || d.u.upd.inst.staged != "" {
			t.Fatalf("dialog %q, staged %q", d.u.dlg.Text, d.u.upd.inst.staged)
		}
		d.waitFor("the stage dropped", func() bool { _, err := os.Stat(dir); return errors.Is(err, os.ErrNotExist) })
	})
	t.Run("other exe", func(t *testing.T) {
		dir := stage(t, "", true)
		d, _ := installDriver(t, `{"version": 1, "update": {"check": false}}`)
		d.idle(100 * time.Millisecond)
		if d.u.upd.inst.staged != "" || staged(dir) != testNewer {
			t.Fatalf("staged %q, stage %q", d.u.upd.inst.staged, staged(dir))
		}
	})
	t.Run("dev", func(t *testing.T) {
		dir := stage(t, "access denied", false)
		appVersion = func() string { return "dev" }
		d, _ := installDriver(t, `{"version": 1, "update": {"check": false}}`)
		d.idle(100 * time.Millisecond)
		if d.u.dlg.IsOpen() || d.u.upd.inst.staged != "" || staged(dir) != testNewer {
			t.Fatalf("dialog %q, staged %q, stage %q", d.u.dlg.Text, d.u.upd.inst.staged, staged(dir))
		}
	})
}

// TestUpdateInstalled: after an update a line says so once; What's new
// opens the page of the running version, × closes the line.
func TestUpdateInstalled(t *testing.T) {
	opener := useFakeOpener(t)
	installServer(t)
	d, _ := installDriver(t, `{"version": 1, "update": {"check": false}}`)
	d.u.upd.inst.updatedFrom = "Alpha-2026-12-01.01"
	d.frame()
	n := &d.u.upd.news
	if n.text != "DuxNav "+testRelease+" was installed (was Alpha-2026-12-01.01)." {
		t.Fatalf("line %q", n.text)
	}
	d.clickRect("What's new", n.pageRect)
	d.waitFor("the page", func() bool { return len(opener.got()) > 0 })
	if o := opener.got(); o[0] != releasePage(testRelease) {
		t.Fatalf("opened %v", o)
	}
	d.clickRect("×", n.closeRect)
	if n.text != "" || !d.u.upd.inst.updatedSeen {
		t.Fatalf("after ×: line %q", n.text)
	}
}

// TestUpdateInstallCommand: Update INSTALL without a release found is an
// error; with one it downloads and restarts.
func TestUpdateInstallCommand(t *testing.T) {
	installServer(t)
	d, closes := installDriver(t, `{"version": 1}`)
	if err := d.u.runCommandOn(d.gtx(), d.u.toolbarTarget(), "Update INSTALL", nil); !errors.Is(err, errNoUpdate) {
		t.Fatalf("without a release: %v", err)
	}
	d.u.startUpdateCheck(true)
	d.waitFor("the release", func() bool { return d.u.upd.found.Tag != "" })
	if err := d.u.runCommandOn(d.gtx(), d.u.toolbarTarget(), "Update INSTALL", nil); err != nil {
		t.Fatal(err)
	}
	d.waitFor("the restart", func() bool { return closes.Load() == 1 })
}

// TestUpdateRestartJobs: Restart now while a job runs asks as closing
// does; kept running, nothing happens.
func TestUpdateRestartJobs(t *testing.T) {
	d := newFileDriver(t, "a.txt")
	rec := &fakeRecycle{block: true}
	d.useQueue(rec)
	d.settleFocus()
	closes := new(atomic.Int32)
	d.u.closeWindow = func() { closes.Add(1) }
	l := d.u.lister()
	d.u.remove(l, []string{l.Join("a.txt")}, false)
	d.waitFor("job running", func() bool { return d.u.queue().Active() == 1 })
	oldVersion := appVersion
	appVersion = func() string { return testRelease }
	t.Cleanup(func() { appVersion = oldVersion })
	d.u.upd.inst.staged = testNewer

	d.u.runUpdateAction()
	d.frame()
	if !d.u.dlg.IsOpen() || closes.Load() != 0 || d.u.upd.inst.restart {
		t.Fatalf("question %v, %d closes, restart %v", d.u.dlg.IsOpen(), closes.Load(), d.u.upd.inst.restart)
	}
	d.key(key.NameReturn, 0) // default: keep running
	d.idle(100 * time.Millisecond)
	if closes.Load() != 0 || d.u.upd.inst.restart {
		t.Fatalf("kept running: %d closes, restart %v", closes.Load(), d.u.upd.inst.restart)
	}
	d.u.runUpdateAction()
	d.frame()
	d.key(key.NameLeftArrow, 0)
	d.key(key.NameReturn, 0)
	d.waitFor("the restart", func() bool { d.frame(); return closes.Load() == 1 })
	if !d.u.upd.inst.restart {
		t.Fatal("no restart")
	}
}

// TestUpdateInstallFromAbout: what follows from Update or Restart now in
// the About dialog takes its place at once instead of waiting behind it,
// where each further click queued one more.
func TestUpdateInstallFromAbout(t *testing.T) {
	// about opens About once the release is found and clicks its link.
	about := func(t *testing.T, d *uiDriver, staged bool) {
		t.Helper()
		d.waitFor("the line", func() bool { return d.u.upd.news.text != "" })
		if staged {
			d.u.upd.inst.staged = testNewer
		}
		d.runBar("About")
		d.dialogIs(i18n.T(aboutTip))
		d.clickRect("the link", d.u.about.installAt.Add(d.u.dlg.BodyOrigin()))
	}
	const ask = `{"version": 1, "update": {"check": true}}`
	t.Run("unverified", func(t *testing.T) {
		s, _ := installServer(t)
		s.unsigned.Store(true)
		d, closes := installDriver(t, ask)
		about(t, d, false)
		d.waitFor("the question", func() bool { return d.u.dlg.IsOpen() && d.u.dlg.Title == "Update" })
		if len(d.u.dlgQueue) != 0 || !strings.Contains(d.u.dlg.Text, "could not be verified") {
			t.Fatalf("%d queued, dialog %q", len(d.u.dlgQueue), d.u.dlg.Text)
		}
		d.frame()
		d.key(key.NameLeftArrow, 0)
		d.key(key.NameReturn, 0) // Install anyway
		d.waitFor("the restart", func() bool { return closes.Load() == 1 })
	})
	t.Run("error", func(t *testing.T) {
		s, _ := installServer(t)
		s.missing.Store(true)
		d, _ := installDriver(t, ask)
		about(t, d, false)
		d.waitFor("the error", func() bool { return d.u.dlg.IsOpen() && d.u.dlg.Title == "Update" })
		if len(d.u.dlgQueue) != 0 || !strings.Contains(d.u.dlg.Text, "cannot be downloaded") {
			t.Fatalf("%d queued, dialog %q", len(d.u.dlgQueue), d.u.dlg.Text)
		}
	})
	t.Run("jobs running", func(t *testing.T) {
		installServer(t)
		d, closes := installDriver(t, ask)
		d.useQueue(&fakeRecycle{block: true})
		l := d.u.lister()
		d.u.remove(l, []string{l.Join("a.txt")}, false)
		d.waitFor("job running", func() bool { return d.u.queue().Active() == 1 })
		about(t, d, true)
		d.waitFor("the question", func() bool { return d.u.dlg.IsOpen() && d.u.dlg.Title == "Jobs are running" })
		d.frame()
		d.key(key.NameLeftArrow, 0)
		d.key(key.NameReturn, 0) // Cancel jobs and quit
		d.waitFor("the restart", func() bool { return closes.Load() == 1 })
	})
}

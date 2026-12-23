package ui

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/update"
)

// doneUnheard starts a download, asked for unless unasked, and returns once
// its stage is complete but the window has not heard of it: no frame since.
func doneUnheard(t *testing.T, settings string) (*installSrv, string, *uiDriver) {
	t.Helper()
	s, dir := installServer(t)
	s.gated()
	d, _ := installDriver(t, settings)
	d.waitFor("the release", func() bool { return d.u.upd.found.Tag != "" })
	d.u.startDownload(false, false)
	d.waitFor("the download", func() bool { return s.zips.Load() == 1 })
	s.open()
	for end := time.Now().Add(20 * time.Second); staged(dir) == ""; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("timeout waiting for the stage")
		}
	}
	return s, dir, d
}

func noStage(t *testing.T, dir string) {
	t.Helper()
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("stage %q is left: %v", staged(dir), err)
	}
}

const askInstall = `{"version": 1, "update": {"check": true}}`

// TestUpdateCancelThenFail: a stage cancelled stays dropped if the next
// download, started at once, fails before it replaces it.
func TestUpdateCancelThenFail(t *testing.T) {
	s, dir, d := doneUnheard(t, askInstall)
	s.unsigned.Store(true)
	d.u.cancelDownload()
	d.u.startDownload(true, false)
	d.waitFor("the question", func() bool { return d.u.dlg.IsOpen() })
	d.idle(100 * time.Millisecond)
	noStage(t, dir)
}

// TestUpdateCancelThenLoad: a download started right after Cancel is not
// disturbed by what still drops the one before.
func TestUpdateCancelThenLoad(t *testing.T) {
	_, dir, d := doneUnheard(t, askInstall)
	d.u.cancelDownload()
	d.u.startDownload(false, false)
	d.waitFor("the stage", func() bool { return d.u.upd.inst.staged == testNewer })
	d.idle(100 * time.Millisecond)
	if staged(dir) != testNewer || d.u.dlg.IsOpen() {
		t.Fatalf("stage %q, dialog %q", staged(dir), d.u.dlg.Text)
	}
}

// TestUpdateCancelThenClose: closing the window right after Cancel leaves
// no stage for the next start. Without Cancel a complete one stays.
func TestUpdateCancelThenClose(t *testing.T) {
	_, dir, d := doneUnheard(t, askInstall)
	d.u.cancelDownload()
	d.u.upd.close()
	noStage(t, dir)

	_, dir, d = doneUnheard(t, `{"version": 1, "update": {"check": true, "install": "start"}}`)
	d.u.upd.close()
	if staged(dir) != testNewer {
		t.Fatal("a complete stage nobody cancelled is gone")
	}
}

// TestUpdateStageOwner: dropping a stage late leaves the one a later
// download put in its place; its own goes.
func TestUpdateStageOwner(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "update")
	updateStageDirHook.use(t, func() (string, error) { return dir, nil })
	var s updateStage
	load := func(d *updateDownload) {
		s.start(func(dir string, _ error) {
			s.load(d, dir, func() (update.Stage, error) { return update.Stage{}, os.MkdirAll(dir, 0o755) })
		})
		s.wait(10 * time.Second)
	}
	first, second := new(updateDownload), new(updateDownload)
	load(first)
	load(second)
	for _, d := range []*updateDownload{first, nil} {
		s.discard(d)
		s.wait(10 * time.Second)
		if _, err := os.Stat(dir); err != nil {
			t.Fatalf("the stage of the later download is gone: %v", err)
		}
	}
	s.discard(second)
	s.wait(10 * time.Second)
	noStage(t, dir)
}

package ui

import (
	"context"
	"image"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/stage"
	"github.com/waringer/DuxNav/internal/update"
	"github.com/waringer/DuxNav/internal/update/attesttest"
)

// testHook is the function behind a package variable that background
// goroutines call. The variable itself is set only once, in TestMain: a
// goroutine that outlives its test may read it at any time, so a test that
// assigned it, or put it back at its end, would race with it.
type testHook[F any] struct{ f atomic.Pointer[F] }

func (h *testHook[F]) get() F { return *h.f.Load() }

// use makes f the function until the end of the test.
func (h *testHook[F]) use(t *testing.T, f F) {
	t.Helper()
	old := h.f.Swap(&f)
	t.Cleanup(func() { h.f.Store(old) })
}

// The hooks of the variables of the same name.
var (
	statPathHook       testHook[func(string) (os.FileInfo, error)]
	favStatHook        testHook[func(string) (os.FileInfo, error)]
	viewerDecodeHook   testHook[func(viewerFile, int, int) (*image.RGBA, image.Point, error)]
	viewerReadTextHook testHook[func(viewerFile, int, bool) (app.TextPreview, error)]
	viewerReadAtHook   testHook[func(viewerFile, int64, int) ([]byte, error)]
	updateExeHook      testHook[func() (string, error)]
	updateStageDirHook testHook[func() (string, error)]
	updateAsAdminHook  testHook[func() bool] // false, however the tests run
	openCopyHook       testHook[func(context.Context, stage.Source, func(int64)) (string, error)]
	removeCopiesHook   testHook[func() error]
)

// updateAPIHook answers the requests to update.API, which is one local server
// for all tests; without a test that uses it, there is no release.
var updateAPIHook testHook[http.HandlerFunc]

// updateSigner signs the releases of the tests; it is the trust in all of them.
var updateSigner = attesttest.New("https://github.com/waringer/DuxNav", ".github/workflows/release.yml")

// installHooks puts the hooks behind their variables; from TestMain only.
func installHooks() {
	stat, fav, decode, text, at := statPath, favStat, viewerDecode, viewerReadText, viewerReadAt
	statPathHook.f.Store(&stat)
	favStatHook.f.Store(&fav)
	viewerDecodeHook.f.Store(&decode)
	viewerReadTextHook.f.Store(&text)
	viewerReadAtHook.f.Store(&at)
	exe, stageDir, api := updateExe, updateStageDir, http.HandlerFunc(http.NotFound)
	updateExeHook.f.Store(&exe)
	updateStageDirHook.f.Store(&stageDir)
	updateAPIHook.f.Store(&api)
	statPath = func(p string) (os.FileInfo, error) { return statPathHook.get()(p) }
	favStat = func(p string) (os.FileInfo, error) { return favStatHook.get()(p) }
	viewerDecode = func(p viewerFile, w, h int) (*image.RGBA, image.Point, error) {
		return viewerDecodeHook.get()(p, w, h)
	}
	viewerReadText = func(p viewerFile, limit int, force bool) (app.TextPreview, error) {
		return viewerReadTextHook.get()(p, limit, force)
	}
	viewerReadAt = func(p viewerFile, off int64, n int) ([]byte, error) {
		return viewerReadAtHook.get()(p, off, n)
	}
	updateExe = func() (string, error) { return updateExeHook.get()() }
	updateStageDir = func() (string, error) { return updateStageDirHook.get()() }
	normal := func() bool { return false }
	updateAsAdminHook.f.Store(&normal)
	updateAsAdmin = func() bool { return updateAsAdminHook.get()() }
	copyOne, removeAll := openCopy, removeCopies
	openCopyHook.f.Store(&copyOne)
	removeCopiesHook.f.Store(&removeAll)
	openCopy = func(ctx context.Context, src stage.Source, progress func(int64)) (string, error) {
		return openCopyHook.get()(ctx, src, progress)
	}
	removeCopies = func() error { return removeCopiesHook.get()() }
	// The server runs until the process ends.
	update.API = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		updateAPIHook.get()(w, r)
	})).URL
	update.AllowHTTP = true
	update.SetTrust(update.Trust{Roots: updateSigner.Roots, Intermediates: updateSigner.Intermediates,
		Rekor: updateSigner.Rekor, Repo: updateSigner.Repo, Workflow: updateSigner.Workflow})
}

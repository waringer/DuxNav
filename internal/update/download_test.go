package update

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/waringer/DuxNav/internal/update/attesttest"
)

const newTag = "Alpha-2026-12-20.01"

// zipOf packs files (name → content) into a ZIP.
func zipOf(t *testing.T, files ...[2]string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, f := range files {
		w, err := z.Create(f[0])
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(f[1]))
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func sumOf(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// serveRelease serves zip as the download of newTag for this system, a
// SHA256SUMS.txt with sums (the right one if empty) and a bundle that
// attests zip, signed by a test signer that is the trust meanwhile; it
// counts requests.
type served struct {
	Release
	hits    *atomic.Int32
	zip     *atomic.Int32 // requests of the ZIP
	bundle  *atomic.Pointer[[]byte]
	signer  *attesttest.Signer
	cleanup func() // set by a test case, run after it
}

func serveRelease(t *testing.T, data []byte, sums string) served {
	t.Helper()
	name := AssetName(newTag)
	if sums == "" {
		sums = sumOf(data) + "  " + name + "\n" + strings.Repeat("0", 64) + "  other.zip\n"
	}
	s := testSigner(t)
	bundle := new(atomic.Pointer[[]byte])
	b := s.Bundle(newTag, name, sumOf(data))
	bundle.Store(&b)
	hits, zips := new(atomic.Int32), new(atomic.Int32)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		switch r.URL.Path {
		case "/sums":
			w.Write([]byte(sums))
		case "/bundle":
			w.Write(*bundle.Load())
		case "/zip":
			zips.Add(1)
			w.Write(data)
		case "/redirect":
			http.Redirect(w, r, "/zip", http.StatusFound)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	AllowHTTP = true
	t.Cleanup(func() { AllowHTTP = false })
	return served{Release{Tag: newTag, Assets: map[string]string{
		name: srv.URL + "/redirect", SumsName: srv.URL + "/sums", BundleName(name): srv.URL + "/bundle",
	}}, hits, zips, bundle, s, nil}
}

// testSigner makes a signer for DuxNav and sets it as the trust for t.
func testSigner(t *testing.T) *attesttest.Signer {
	s := attesttest.New("https://github.com/waringer/DuxNav", ".github/workflows/release.yml")
	t.Cleanup(SetTrust(Trust{Roots: s.Roots, Intermediates: s.Intermediates, Rekor: s.Rekor, Repo: s.Repo, Workflow: s.Workflow}))
	return s
}

// Download unpacks the executable and the known files, skips others and
// those with a folder, and describes the stage.
func TestDownload(t *testing.T) {
	data := zipOf(t, [2]string{ExeName, "new exe"}, [2]string{"README.md", "readme"},
		[2]string{"sub/" + ExeName, "evil"}, [2]string{"../LICENSE", "evil"}, [2]string{`..\LICENSE`, "evil"},
		[2]string{"other.txt", "x"}, [2]string{"README.md", "evil"})
	r := serveRelease(t, data, "")
	dir := filepath.Join(t.TempDir(), "update")
	var last [2]int64
	st, err := Download(context.Background(), r.Release, dir, `C:\app\duxnav.exe`, "Alpha-2026-12-09.01", false,
		func(done, total int64) { last = [2]int64{done, total} })
	if err != nil {
		t.Fatal(err)
	}
	if last[0] != int64(len(data)) {
		t.Errorf("progress %v, want %d", last, len(data))
	}
	if st.Tag != newTag || st.From != "Alpha-2026-12-09.01" || st.Sum != sumOf([]byte("new exe")) ||
		fmt.Sprint(st.Files) != "[duxnav.exe README.md]" {
		t.Fatalf("stage %+v", st)
	}
	got, err := os.ReadDir(filepath.Join(dir, newTag))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range got {
		names = append(names, e.Name())
	}
	if fmt.Sprint(names) != "[README.md duxnav.exe]" {
		t.Errorf("files %v", names)
	}
	// The first entry of a name counts; a later one does not overwrite it.
	if b, _ := os.ReadFile(filepath.Join(dir, newTag, "README.md")); string(b) != "readme" {
		t.Errorf("README.md is %q", b)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "LICENSE")); err == nil {
		t.Error("an entry with a folder was written")
	}
	loaded, err := Load(dir)
	if err != nil || loaded.Tag != newTag || loaded.Exe != `C:\app\duxnav.exe` || loaded.Sum != st.Sum {
		t.Errorf("Load: %+v, %v", loaded, err)
	}
}

// Download fails without leaving anything for a wrong checksum, a release
// without a file for this system, a ZIP without the executable, http
// (outside tests) and when cancelled.
func TestDownloadErrors(t *testing.T) {
	good := zipOf(t, [2]string{ExeName, "new exe"})
	for _, c := range []struct {
		name string
		data []byte
		sums string
		edit func(*Release)
		ctx  func() context.Context
		want string
	}{
		{name: "damaged", data: good, sums: strings.Repeat("ab", 32) + "  " + AssetName(newTag), want: "damaged"},
		{name: "no line", data: good, sums: strings.Repeat("ab", 32) + "  other.zip", want: "no line"},
		{name: "no asset", data: good, edit: func(r *Release) { delete(r.Assets, AssetName(newTag)) }, want: "no download"},
		{name: "no sums", data: good, edit: func(r *Release) { delete(r.Assets, SumsName) }, want: "no download"},
		{name: "no exe", data: zipOf(t, [2]string{"README.md", "x"}), want: "has no duxnav.exe"},
		{name: "no zip", data: []byte("not a zip"), want: "cannot be unpacked"},
		{name: "cancelled", data: good, ctx: func() context.Context {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			return ctx
		}, want: "canceled"},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := serveRelease(t, c.data, c.sums)
			if c.edit != nil {
				c.edit(&r.Release)
			}
			if c.name == "damaged" {
				// The attestation is about the sum in the list, as from a
				// release whose ZIP was damaged after it was attested.
				b := r.signer.Bundle(newTag, AssetName(newTag), strings.Repeat("ab", 32))
				r.bundle.Store(&b)
			}
			ctx := context.Background()
			if c.ctx != nil {
				ctx = c.ctx()
			}
			dir := filepath.Join(t.TempDir(), "update")
			_, err := Download(ctx, r.Release, dir, "x.exe", "Alpha-2026-12-09.01", false, nil)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err %v, want %q", err, c.want)
			}
			if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("the stage is left: %v", err)
			}
		})
	}
	// Limits: the ZIP by its size, a file in it by its size; the list of
	// checksums by its length.
	for _, c := range []struct {
		name  string
		limit *int64
		to    int64
		want  string
	}{
		{name: "zip too large", limit: &maxZip, to: 10, want: "too large"},
		{name: "exe too large", limit: &maxEntry, to: 3, want: "duxnav.exe in the download is too large"},
		{name: "sums too large", limit: &maxSums, to: 10, want: "SHA256SUMS.txt is too large"},
	} {
		t.Run(c.name, func(t *testing.T) {
			old := *c.limit
			*c.limit = c.to
			t.Cleanup(func() { *c.limit = old })
			r := serveRelease(t, good, "")
			dir := filepath.Join(t.TempDir(), "update")
			_, err := Download(context.Background(), r.Release, dir, "x.exe", "Alpha-2026-12-09.01", false, nil)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err %v, want %q", err, c.want)
			}
			if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("the stage is left: %v", err)
			}
		})
	}
	t.Run("http", func(t *testing.T) {
		r := serveRelease(t, good, "")
		AllowHTTP = false
		_, err := Download(context.Background(), r.Release, filepath.Join(t.TempDir(), "u"), "x.exe", "Alpha-2026-12-09.01", false, nil)
		if err == nil || !strings.Contains(err.Error(), "not https") || r.hits.Load() != 0 {
			t.Fatalf("err %v, %d requests", err, r.hits.Load())
		}
	})
}

// Cancelled once the last byte is there, Download still fails and leaves
// nothing: a stage left would be installed at the next start.
func TestDownloadCancelledLate(t *testing.T) {
	r := serveRelease(t, zipOf(t, [2]string{ExeName, "new exe"}), "")
	dir := filepath.Join(t.TempDir(), "update")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, err := Download(ctx, r.Release, dir, "x.exe", "Alpha-2026-12-09.01", false, func(done, total int64) {
		if done == total {
			cancel()
		}
	})
	if ctx.Err() == nil {
		t.Fatal("never cancelled")
	}
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err %v, want %v", err, context.Canceled)
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the stage is left: %v", err)
	}
}

// stageFor downloads a stage for exe in a temporary folder.
func stageFor(t *testing.T, exe string, files ...[2]string) (Stage, string) {
	t.Helper()
	r := serveRelease(t, zipOf(t, files...), "")
	dir := filepath.Join(t.TempDir(), "update")
	st, err := Download(context.Background(), r.Release, dir, exe, "Alpha-2026-12-09.01", false, nil)
	if err != nil {
		t.Fatal(err)
	}
	return st, dir
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		return "<" + err.Error() + ">"
	}
	return string(b)
}

// Install swaps the executable, keeps the old one as .old, replaces only
// the files that lie next to it and removes the stage; Cleanup removes the
// old one.
func TestInstall(t *testing.T) {
	app := t.TempDir()
	exe := filepath.Join(app, ExeName)
	os.WriteFile(exe, []byte("old exe"), 0o755)
	os.WriteFile(filepath.Join(app, "README.md"), []byte("old readme"), 0o644)
	os.WriteFile(exe+".old", []byte("older exe"), 0o755)
	st, dir := stageFor(t, exe, [2]string{ExeName, "new exe"}, [2]string{"README.md", "new readme"}, [2]string{"LICENSE", "license"})
	if p, ok := Pending(dir, exe, "Alpha-2026-12-09.01"); !ok || p.Tag != newTag {
		t.Fatalf("Pending: %+v, %v", p, ok)
	}
	if err := st.Install(exe); err != nil {
		t.Fatal(err)
	}
	if readFile(t, exe) != "new exe" || readFile(t, exe+".old") != "old exe" || readFile(t, filepath.Join(app, "README.md")) != "new readme" {
		t.Errorf("exe %q, old %q, readme %q", readFile(t, exe), readFile(t, exe+".old"), readFile(t, filepath.Join(app, "README.md")))
	}
	if _, err := os.Stat(filepath.Join(app, "LICENSE")); err == nil {
		t.Error("LICENSE was added")
	}
	if _, err := os.Stat(exe + ".new"); err == nil {
		t.Error("exe.new is left")
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the stage is left: %v", err)
	}
	Cleanup(exe)
	if _, err := os.Stat(exe + ".old"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Cleanup left exe.old: %v", err)
	}
	if readFile(t, exe) != "new exe" {
		t.Error("Cleanup touched the exe")
	}
}

// Install refuses a changed executable in the stage and leaves exe alone.
func TestInstallDamaged(t *testing.T) {
	app := t.TempDir()
	exe := filepath.Join(app, ExeName)
	os.WriteFile(exe, []byte("old exe"), 0o755)
	st, dir := stageFor(t, exe, [2]string{ExeName, "new exe"})
	os.WriteFile(filepath.Join(dir, newTag, ExeName), []byte("changed"), 0o755)
	if err := st.Install(exe); !errors.Is(err, ErrDamaged) {
		t.Fatalf("err %v", err)
	}
	if readFile(t, exe) != "old exe" {
		t.Errorf("exe %q", readFile(t, exe))
	}
	for _, p := range []string{exe + ".old", exe + ".new"} {
		if _, err := os.Stat(p); err == nil {
			t.Errorf("%s exists", p)
		}
	}
}

// Pending skips a stage for another executable or a failed one, keeping
// it, and removes one that is not newer or cannot be read.
func TestPending(t *testing.T) {
	exe := filepath.Join(t.TempDir(), ExeName)
	t.Run("other exe", func(t *testing.T) {
		_, dir := stageFor(t, exe+"2", [2]string{ExeName, "x"})
		if _, ok := Pending(dir, exe, "Alpha-2026-12-09.01"); ok {
			t.Fatal("pending for another exe")
		}
		if _, err := Load(dir); err != nil {
			t.Errorf("removed: %v", err)
		}
	})
	t.Run("case", func(t *testing.T) {
		_, dir := stageFor(t, strings.ToUpper(exe), [2]string{ExeName, "x"})
		_, ok := Pending(dir, exe, "Alpha-2026-12-09.01")
		if want := os.PathSeparator == '\\'; ok != want {
			t.Fatalf("pending %v, want %v", ok, want)
		}
	})
	t.Run("failed", func(t *testing.T) {
		st, dir := stageFor(t, exe, [2]string{ExeName, "x"})
		if err := st.MarkFailed(errors.New("access denied")); err != nil {
			t.Fatal(err)
		}
		if _, ok := Pending(dir, exe, "Alpha-2026-12-09.01"); ok {
			t.Fatal("pending though failed")
		}
		if l, err := Load(dir); err != nil || l.Failed != "access denied" {
			t.Errorf("Load: %+v, %v", l, err)
		}
	})
	for _, cur := range []string{newTag, "Alpha-2026-12-21.01"} {
		t.Run("not newer "+cur, func(t *testing.T) {
			_, dir := stageFor(t, exe, [2]string{ExeName, "x"})
			if _, ok := Pending(dir, exe, cur); ok {
				t.Fatal("pending though not newer")
			}
			if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("kept: %v", err)
			}
		})
	}
	t.Run("broken", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "update")
		os.MkdirAll(dir, 0o755)
		os.WriteFile(filepath.Join(dir, stageFile), []byte("{"), 0o644)
		if _, ok := Pending(dir, exe, "Alpha-2026-12-09.01"); ok {
			t.Fatal("pending though broken")
		}
		if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("kept: %v", err)
		}
	})
	t.Run("none", func(t *testing.T) {
		if _, ok := Pending(filepath.Join(t.TempDir(), "update"), exe, "Alpha-2026-12-09.01"); ok {
			t.Fatal("pending without a stage")
		}
	})
}

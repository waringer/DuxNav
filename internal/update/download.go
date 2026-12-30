package update

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/i18n"
)

// DownloadTimeout bounds one download of a release.
const DownloadTimeout = 10 * time.Minute

// Limits of a download: the list of checksums, the ZIP and each file in it
// (variables for tests).
var (
	maxSums  int64 = 64 << 10
	maxZip   int64 = 200 << 20
	maxEntry int64 = 200 << 20
)

// SumsName is the file of a release with the SHA256 of its ZIPs.
const SumsName = "SHA256SUMS.txt"

// ExeName is the executable in the ZIP of a release.
const ExeName = "duxnav.exe"

// docFiles are the other files of the ZIP; an update replaces them only
// where they lie next to the executable.
var docFiles = []string{"LICENSE", "THIRD_PARTY_LICENSES", "README.md", "CHANGELOG.md"}

// knownFiles are the names a stage may hold: the executable and docFiles.
func knownFiles() []string { return append([]string{ExeName}, docFiles...) }

// AllowHTTP lets downloads use http; for tests, which serve on localhost.
var AllowHTTP bool

// ErrNoDownload is returned for a release without a ZIP for this system or
// without SumsName.
var ErrNoDownload = i18n.Errorf("this release has no download for this system")

// ErrDamaged is returned when a file does not match its SHA256.
var ErrDamaged = i18n.Errorf("the download is damaged (SHA256 does not match)")

// AssetName is the name of the ZIP of release tag for this system.
func AssetName(tag string) string {
	return fmt.Sprintf("duxnav-%s-%s-%s.zip", tag, runtime.GOOS, runtime.GOARCH)
}

// client follows redirects only to https (GitHub sends downloads on to
// another host).
var client = &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return i18n.Errorf("too many redirects")
	}
	return checkURL(req.URL)
}}

// checkURL refuses anything but https, unless AllowHTTP.
func checkURL(u *url.URL) error {
	if u.Scheme == "https" || AllowHTTP && u.Scheme == "http" {
		return nil
	}
	return i18n.Errorf("refused to load %s: not https", u.Redacted())
}

// open starts the download of raw; the caller closes the body.
func open(ctx context.Context, raw, agent string) (*http.Response, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	if err := checkURL(u); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "DuxNav/"+agent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, failed(raw, err)
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, i18n.Errorf("GitHub answered %s", resp.Status)
	}
	return resp, nil
}

// sumFor returns the SHA256 that list (lines "<hex>  <name>") has for name.
func sumFor(list []byte, name string) (string, error) {
	sc := bufio.NewScanner(bytes.NewReader(list))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name && len(f[0]) == 64 {
			if _, err := hex.DecodeString(f[0]); err == nil {
				return strings.ToLower(f[0]), nil
			}
		}
	}
	return "", i18n.Errorf("%s has no line for %s", SumsName, name)
}

// Download loads the ZIP of r for this system into dir, checks it against
// SumsName and unpacks it there as the stage for exe, the executable to
// replace; from is the running version. Before the ZIP it verifies the
// attestation of the release for its tag, the name of the ZIP and the
// checksum (attest); if that fails, the error is an ErrUnverified, unless unverified, which loads anyway and only
// logs it. progress, if not nil, gets the bytes loaded and the size (-1 if
// unknown). A stage dir already had is replaced; on an error dir is
// removed. ctx cancels it; it takes at most DownloadTimeout.
func Download(ctx context.Context, r Release, dir, exe, from string, unverified bool, progress func(done, total int64)) (st Stage, err error) {
	name := AssetName(r.Tag)
	zipURL, sumsURL := r.Assets[name], r.Assets[SumsName]
	if !IsRelease(r.Tag) || zipURL == "" || sumsURL == "" {
		return Stage{}, ErrNoDownload
	}
	ctx, cancel := context.WithTimeout(ctx, DownloadTimeout)
	defer cancel()

	resp, err := open(ctx, sumsURL, from)
	if err != nil {
		return Stage{}, err
	}
	list, err := io.ReadAll(io.LimitReader(resp.Body, maxSums+1))
	resp.Body.Close()
	if err != nil {
		return Stage{}, failed(sumsURL, err)
	}
	if int64(len(list)) > maxSums {
		return Stage{}, i18n.Errorf("%s is too large", SumsName)
	}
	want, err := sumFor(list, name)
	if err != nil {
		return Stage{}, err
	}
	// The ZIP is checked against want below, so the attestation, the list
	// and the download all hang on the same SHA256.
	switch err := attest(ctx, r, name, want, from); {
	case err == nil:
		dlog.Printf("update: the attestation of %s holds", name)
	case ctx.Err() != nil:
		return Stage{}, ctx.Err()
	case unverified:
		dlog.Printf("update: %s loaded although: %v", name, err)
	default:
		return Stage{}, err
	}

	if err := Discard(dir); err != nil {
		return Stage{}, err
	}
	defer func() {
		if err != nil {
			os.RemoveAll(dir)
		}
	}()
	files := filepath.Join(dir, r.Tag)
	if err := os.MkdirAll(files, 0o755); err != nil {
		return Stage{}, err
	}
	zipPath := filepath.Join(files, name+".part")
	if err := fetch(ctx, zipURL, from, zipPath, want, progress); err != nil {
		return Stage{}, err
	}
	sum, names, err := unpack(zipPath, files)
	if err != nil {
		return Stage{}, err
	}
	if err := os.Remove(zipPath); err != nil {
		return Stage{}, err
	}
	// Cancelled late, the ZIP may still have loaded without an error: the
	// HTTP client prefers an answer that is there already.
	if err := ctx.Err(); err != nil {
		return Stage{}, err
	}
	st = Stage{Tag: r.Tag, From: from, Exe: exe, Sum: sum, Files: names, dir: dir}
	return st, st.save()
}

// fetch loads raw into path, at most maxZip bytes, and checks its SHA256
// against want.
func fetch(ctx context.Context, raw, agent, path, want string, progress func(done, total int64)) error {
	resp, err := open(ctx, raw, agent)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.ContentLength > maxZip {
		return i18n.Errorf("the download is too large (%d bytes)", resp.ContentLength)
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	h := sha256.New()
	pw := &progressWriter{total: resp.ContentLength, report: progress}
	n, err := io.Copy(io.MultiWriter(f, h, pw), io.LimitReader(resp.Body, maxZip+1))
	err = failed(raw, err) // an error of the file has its own text
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if n > maxZip {
		return i18n.Errorf("the download is larger than %d MB", maxZip>>20)
	}
	if hex.EncodeToString(h.Sum(nil)) != want {
		return ErrDamaged
	}
	return nil
}

// progressWriter reports the bytes written so far.
type progressWriter struct {
	done, total int64
	report      func(done, total int64)
}

func (w *progressWriter) Write(p []byte) (int, error) {
	w.done += int64(len(p))
	if w.report != nil {
		w.report(w.done, w.total)
	}
	return len(p), nil
}

// unpack writes ExeName and docFiles from the ZIP at path into dir; other
// entries and any with a folder are skipped. It returns the SHA256 of the
// executable and the names written.
func unpack(path, dir string) (sum string, names []string, err error) {
	z, err := zip.OpenReader(path)
	if err != nil {
		return "", nil, i18n.Errorf("the download cannot be unpacked: %w", err)
	}
	defer z.Close()
	known := knownFiles()
	done := make([]bool, len(known))
	for _, f := range z.File {
		i := slices.Index(known, f.Name)
		if i < 0 || done[i] || f.FileInfo().IsDir() {
			continue
		}
		done[i] = true // only the first of a name
		// The path is built from our own name, never from the entry's:
		// nothing in the archive decides where a file goes (Zip Slip).
		name := known[i]
		s, err := unpackFile(f, filepath.Join(dir, name))
		if err != nil {
			return "", nil, err
		}
		if name == ExeName {
			sum = s
		}
		names = append(names, name)
	}
	if sum == "" {
		return "", nil, i18n.Errorf("the download has no %s", ExeName)
	}
	return sum, names, nil
}

// unpackFile writes f to path and returns its SHA256.
func unpackFile(f *zip.File, path string) (string, error) {
	if f.UncompressedSize64 > uint64(maxEntry) {
		return "", i18n.Errorf("%s in the download is too large", f.Name)
	}
	rc, err := f.Open()
	if err != nil {
		return "", err
	}
	defer rc.Close()
	out, err := os.Create(path)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(out, h), io.LimitReader(rc, maxEntry+1))
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil && n > maxEntry {
		err = i18n.Errorf("%s in the download is too large", f.Name)
	}
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

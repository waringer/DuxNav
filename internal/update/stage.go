package update

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// stageFile describes the stage in its folder.
const stageFile = "stage.json"

// Stage is a release downloaded and checked, ready to replace an
// executable: its files lie in <dir>/<Tag>.
type Stage struct {
	Tag    string   `json:"tag"`
	From   string   `json:"from"`   // the version that loaded it
	Exe    string   `json:"exe"`    // the executable to replace
	Sum    string   `json:"sha256"` // of ExeName
	Files  []string `json:"files"`
	Failed string   `json:"failed,omitempty"` // why installing it failed

	dir string
}

// save writes the description of st into its folder.
func (st Stage) save() error {
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(st.dir, stageFile+".tmp")
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(st.dir, stageFile))
}

// Load reads the stage in dir; an error wrapping os.ErrNotExist if there
// is none.
func Load(dir string) (Stage, error) {
	data, err := os.ReadFile(filepath.Join(dir, stageFile))
	if err != nil {
		return Stage{}, err
	}
	var st Stage
	if err := json.Unmarshal(data, &st); err != nil {
		return Stage{}, fmt.Errorf("%s: %w", stageFile, err)
	}
	if !IsRelease(st.Tag) || st.Exe == "" || st.Sum == "" {
		return Stage{}, fmt.Errorf("%s: incomplete", stageFile)
	}
	// Only names the download writes: Install joins them to paths, so
	// anything else (a folder, "..", a drive) could reach other files.
	known := knownFiles()
	for _, name := range st.Files {
		if !slices.Contains(known, name) {
			return Stage{}, fmt.Errorf("%s: unknown file %q", stageFile, name)
		}
	}
	st.dir = dir
	return st, nil
}

// Discard removes the stage in dir, if any.
func Discard(dir string) error { return os.RemoveAll(dir) }

// SamePath reports whether a and b name the same file (on Windows without
// regard to case).
func SamePath(a, b string) bool {
	return winpath.Same(filepath.Clean(a), filepath.Clean(b))
}

// Pending returns the stage in dir that is ready to replace exe, which
// runs version current: not failed and newer than current. A stage that
// cannot be read or is not newer is removed; one for another executable
// or a failed one is left (the window reports a failed one).
func Pending(dir, exe, current string) (Stage, bool) {
	st, err := Load(dir)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return Stage{}, false
	case err != nil:
		dlog.Printf("update: %v; removed", err)
		Discard(dir)
		return Stage{}, false
	case !SamePath(st.Exe, exe) || st.Failed != "":
		return Stage{}, false
	case !Newer(st.Tag, current):
		Discard(dir)
		return Stage{}, false
	}
	return st, true
}

// afterCopy, if set, runs after Install copied the executable to path;
// tests change the copy with it.
var afterCopy func(path string)

// MarkFailed notes in the stage why installing it failed, so it is not
// tried again.
func (st Stage) MarkFailed(err error) error {
	st.Failed = err.Error()
	return st.save()
}

// fileSum returns the SHA256 of the file at path.
func fileSum(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// copyFile copies src to dst, replacing dst.
func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if serr := out.Sync(); err == nil {
		err = serr
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(dst)
	}
	return err
}

// Install replaces exe with the executable of st: it checks its SHA256,
// copies it next to exe as exe.new, checks the copy, renames exe to
// exe.old (Windows allows that for a running program) and exe.new to exe.
// The other files of the release replace those next to exe that exist; a
// failure there is only logged. The stage is removed afterwards.
func (st Stage) Install(exe string) error {
	src := filepath.Join(st.dir, st.Tag)
	sum, err := fileSum(filepath.Join(src, ExeName))
	if err != nil {
		return err
	}
	if sum != st.Sum {
		return ErrDamaged
	}
	newExe, oldExe := exe+".new", exe+".old"
	if err := copyFile(filepath.Join(src, ExeName), newExe); err != nil {
		return err
	}
	if afterCopy != nil {
		afterCopy(newExe)
	}
	// Check the copy too: it is what runs from now on.
	if sum, err := fileSum(newExe); err != nil || sum != st.Sum {
		os.Remove(newExe)
		if err == nil {
			err = ErrDamaged
		}
		return err
	}
	if err := clearOld(exe); err != nil {
		os.Remove(newExe)
		return err
	}
	if err := os.Rename(exe, oldExe); err != nil {
		os.Remove(newExe)
		return err
	}
	if err := os.Rename(newExe, exe); err != nil {
		if rerr := os.Rename(oldExe, exe); rerr != nil {
			dlog.Errorf("update: %s cannot be put back: %v", exe, rerr)
		}
		os.Remove(newExe)
		return err
	}
	for _, name := range st.Files {
		if name == ExeName {
			continue
		}
		dst := filepath.Join(filepath.Dir(exe), name)
		if _, err := os.Stat(dst); err != nil {
			continue
		}
		if err := copyFile(filepath.Join(src, name), dst+".new"); err != nil {
			dlog.Printf("update: %s: %v", name, err)
			continue
		}
		if err := os.Rename(dst+".new", dst); err != nil {
			dlog.Printf("update: %s: %v", name, err)
			os.Remove(dst + ".new")
		}
	}
	if err := Discard(st.dir); err != nil {
		dlog.Printf("update: %v", err)
	}
	return nil
}

// maxOld bounds the old executables kept because they still run.
const maxOld = 9

// oldNames are the names of old executables of exe: exe.old, then exe.old2
// and so on for those clearOld moved out of the way.
func oldNames(exe string) []string {
	names := []string{exe + ".old"}
	for n := 2; n <= maxOld; n++ {
		names = append(names, fmt.Sprintf("%s.old%d", exe, n))
	}
	return names
}

// clearOld makes the name exe.old free. A second DuxNav started before the
// last update still runs from that file: Windows does not remove it then, but
// renames it.
func clearOld(exe string) error {
	names := oldNames(exe)
	err := removeFile(names[0])
	if err == nil {
		return nil
	}
	for _, name := range names[1:] {
		if removeFile(name) == nil && os.Rename(names[0], name) == nil {
			return nil
		}
	}
	return err
}

// removeFile removes path; that there is none is no error.
func removeFile(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// Cleanup tries to remove the old executable again after cleanupPause,
// doubled each time up to cleanupMaxPause, for cleanupTimeout in all.
// Variables for tests.
var (
	cleanupPause    = 100 * time.Millisecond
	cleanupMaxPause = 2 * time.Second
	cleanupTimeout  = 30 * time.Second
)

// Cleanup removes what an update left next to exe: a copy that was not
// renamed, and the old executables once they no longer run. After Update the
// old process still ends while the new one starts, and Windows does not
// remove a running program, so Cleanup waits for it (call it on a goroutine
// of its own). What is left then goes at the next start.
func Cleanup(exe string) {
	// Only once: later it could be the copy of the next update.
	if err := os.Remove(exe + ".new"); err != nil && !errors.Is(err, os.ErrNotExist) {
		dlog.Printf("update: %v", err)
	}
	deadline := time.Now().Add(cleanupTimeout)
	for pause := cleanupPause; ; pause = min(2*pause, cleanupMaxPause) {
		var err error
		for _, name := range oldNames(exe) {
			if rerr := removeFile(name); err == nil {
				err = rerr
			}
		}
		if err == nil {
			return
		}
		left := time.Until(deadline)
		if left <= 0 {
			dlog.Printf("update: %v; tried for %v", err, cleanupTimeout)
			return
		}
		time.Sleep(min(pause, left))
	}
}

// StageDir is the folder of the stage: "update" in the configuration
// directory.
func StageDir() (string, error) {
	dir, err := config.Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "update"), nil
}

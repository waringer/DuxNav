package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/update"
)

// TestInstallUpdateAsAdmin: started with UAC, DuxNav leaves its executable
// alone, whatever waits in the stage, and the stage as well: the next normal
// start installs it.
func TestInstallUpdateAsAdmin(t *testing.T) {
	const old, tag = "Alpha-2026-12-09.01", "Alpha-2026-12-10.01"
	oldVersion, oldExe, oldUAC := runningVersion, runningExe, elevatedByUAC
	t.Cleanup(func() {
		runningVersion, runningExe, elevatedByUAC = oldVersion, oldExe, oldUAC
		config.SetDir("")
	})
	for _, admin := range []bool{true, false} {
		conf, exe := t.TempDir(), filepath.Join(t.TempDir(), update.ExeName)
		config.SetDir(conf)
		runningVersion = func() string { return old }
		runningExe = func() (string, error) { return exe, nil }
		elevatedByUAC = func() bool { return admin }

		dir, err := update.StageDir()
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(dir, tag), 0o755); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256([]byte("new"))
		data, err := json.Marshal(update.Stage{Tag: tag, From: old, Exe: exe, Sum: hex.EncodeToString(sum[:]), Files: []string{update.ExeName}})
		if err != nil {
			t.Fatal(err)
		}
		for p, s := range map[string]string{exe: "old", filepath.Join(dir, tag, update.ExeName): "new", filepath.Join(dir, "stage.json"): string(data)} {
			if err := os.WriteFile(p, []byte(s), 0o755); err != nil {
				t.Fatal(err)
			}
		}

		_, _, ok := installUpdate()
		now, err := os.ReadFile(exe)
		if err != nil {
			t.Fatal(err)
		}
		if want := map[bool]string{true: "old", false: "new"}[admin]; ok == admin || string(now) != want {
			t.Errorf("as administrator %v: installed %v, the executable is %q", admin, ok, now)
		}
		if admin {
			if st, err := update.Load(dir); err != nil || st.Failed != "" {
				t.Errorf("stage %+v, %v", st, err)
			}
			elevatedByUAC = func() bool { return false }
			if _, from, ok := installUpdate(); !ok || from != old {
				t.Errorf("the normal start after it: installed %v over %q", ok, from)
			}
		}
	}
}

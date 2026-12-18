package update

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// writeStage writes a stage.json with files into a new stage folder.
func writeStage(t *testing.T, files []string) string {
	t.Helper()
	dir := t.TempDir()
	data, err := json.Marshal(Stage{Tag: newTag, Exe: `C:\x\duxnav.exe`, Sum: "00", Files: files})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, stageFile), data, 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// Load accepts only the names the download writes, so Install never joins
// a path, ".." or a drive to the executable's folder.
func TestLoadRejectsFiles(t *testing.T) {
	for _, name := range []string{`..\x`, `../x`, `C:\x`, `sub\README.md`, `evil.dll`, ``} {
		t.Run(name, func(t *testing.T) {
			if _, err := Load(writeStage(t, []string{ExeName, name})); err == nil {
				t.Errorf("%q was accepted", name)
			}
		})
	}
	if _, err := Load(writeStage(t, knownFiles())); err != nil {
		t.Errorf("known files: %v", err)
	}
}

// Install checks the copy next to exe as well: a changed exe.new is
// removed and exe stays.
func TestInstallRechecksCopy(t *testing.T) {
	app := t.TempDir()
	exe := filepath.Join(app, ExeName)
	os.WriteFile(exe, []byte("old exe"), 0o755)
	st, _ := stageFor(t, exe, [2]string{ExeName, "new exe"})
	afterCopy = func(p string) { os.WriteFile(p, []byte("changed"), 0o755) }
	t.Cleanup(func() { afterCopy = nil })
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

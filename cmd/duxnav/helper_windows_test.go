package main

import (
	"errors"
	"os"
	"os/exec"
	"testing"

	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/platform/elevation"
)

// helperDirEnv makes the test binary run main as the elevated helper, with
// that configuration directory.
const helperDirEnv = "DUXNAV_TEST_HELPER_DIR"

func TestMain(m *testing.M) {
	if dir := os.Getenv(helperDirEnv); dir != "" {
		config.SetDir(dir)
		os.Args = []string{os.Args[0], elevation.HelperFlag, "no pipe", "token"}
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// TestHelperWritesNoFiles: the helper creates nothing in the configuration
// directory, which belongs to the user and may be a junction; that it failed
// is told by its exit code.
func TestHelperWritesNoFiles(t *testing.T) {
	dir := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), helperDirEnv+"="+dir)
	var ee *exec.ExitError
	if err := cmd.Run(); !errors.As(err, &ee) || ee.ExitCode() != 10 {
		t.Errorf("helper with bad arguments: %v, want exit code 10", err)
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		t.Errorf("the helper created %s", f.Name())
	}
}

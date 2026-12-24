package platform

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

// dllEnv makes TestOnlySystemDLLsChild load the DLL next to the test binary:
// "plain" as Windows does it, "system" after OnlySystemDLLs, "child" in a
// plain process started after it.
const dllEnv = "DUXNAV_TEST_DLL"

const (
	testDLL    = "duxnav-test.dll"
	dllLoaded  = 41 // exit codes
	dllMissing = 42
)

func TestOnlySystemDLLsChild(t *testing.T) {
	mode := os.Getenv(dllEnv)
	if mode == "" {
		t.Skip("only for TestOnlySystemDLLs")
	}
	if mode != "plain" {
		if err := OnlySystemDLLs(); err != nil {
			t.Fatal(err)
		}
	}
	if mode == "child" {
		os.Exit(runDLLChild(t, os.Args[0], "plain"))
	}
	_, err := windows.LoadLibrary(testDLL)
	switch {
	case err == nil:
		os.Exit(dllLoaded)
	case errors.Is(err, windows.ERROR_MOD_NOT_FOUND):
		os.Exit(dllMissing)
	}
	t.Fatal(err)
}

// runDLLChild runs exe as TestOnlySystemDLLsChild and returns its exit code.
func runDLLChild(t *testing.T, exe, mode string) int {
	t.Helper()
	cmd := exec.Command(exe, "-test.run=^TestOnlySystemDLLsChild$")
	cmd.Env = append(os.Environ(), dllEnv+"="+mode)
	cmd.Dir = os.Getenv("SystemRoot") // Windows looks in the current folder, too
	out, err := cmd.CombinedOutput()
	var ee *exec.ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("%s: %v\n%s", mode, err, out)
	}
	return ee.ExitCode()
}

// TestOnlySystemDLLs: a DLL next to the executable is not loaded any more. A
// program started then finds its own as ever.
func TestOnlySystemDLLs(t *testing.T) {
	dir := t.TempDir()
	sys, err := windows.GetSystemDirectory()
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dir, "p.exe")
	for from, to := range map[string]string{os.Args[0]: exe, filepath.Join(sys, "version.dll"): filepath.Join(dir, testDLL)} {
		data, err := os.ReadFile(from)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(to, data, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for mode, want := range map[string]int{"plain": dllLoaded, "system": dllMissing, "child": dllLoaded} {
		if got := runDLLChild(t, exe, mode); got != want {
			t.Errorf("%s: exit code %d, want %d", mode, got, want)
		}
	}
}

// Rights the other programs of the account lack are administrator rights.
func TestElevatedByUAC(t *testing.T) {
	if ElevatedByUAC() && !IsElevated() {
		t.Error("elevated by UAC, but without administrator rights")
	}
}

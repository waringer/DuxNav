package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestMain removes the configuration directory the tests got from Dir (the
// package cannot use testtemp, which imports it).
func TestMain(m *testing.M) {
	code := m.Run()
	RemoveTestDir()
	os.Exit(code)
}

// In a test binary the default directory is a folder of its own in the temp
// folder, never the user's configuration: a test that goes back with
// SetDir("") and a file saved late in the background stay there.
func TestDirInTests(t *testing.T) {
	SetDir(t.TempDir())
	SetDir("")
	t.Cleanup(RemoveTestDir)
	dir, err := Dir()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(filepath.Base(dir), sandboxPrefix) {
		t.Fatalf("Dir() = %q, want a folder %s*", dir, sandboxPrefix)
	}
	if user, err := os.UserConfigDir(); err == nil && strings.HasPrefix(strings.ToLower(dir), strings.ToLower(user)) {
		t.Fatalf("Dir() = %q is in the user's configuration %q", dir, user)
	}
	if again, _ := Dir(); again != dir {
		t.Errorf("Dir() again = %q, want %q", again, dir)
	}
	if err := Save("probe.json", &sample{Version: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "probe.json")); err != nil {
		t.Fatal(err)
	}
	RemoveTestDir()
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("after RemoveTestDir: %v", err)
	}
}

// Outside a test binary the default directory is the user's (or the
// portable one next to the executable).
func TestDirOutsideTests(t *testing.T) {
	SetDir("")
	old := isTest
	isTest = func() bool { return false }
	t.Cleanup(func() { isTest = old })
	user, err := os.UserConfigDir()
	if err != nil {
		t.Skip(err)
	}
	dir, err := Dir()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(dir, user) && filepath.Base(dir) != "config" {
		t.Errorf("Dir() = %q, want one in %q", dir, user)
	}
}

// The cache folder of a test binary is in its configuration directory,
// never below the user's cache folder (%LOCALAPPDATA%); with SetDir in
// that one.
func TestCacheDirInTests(t *testing.T) {
	SetDir("")
	t.Cleanup(RemoveTestDir)
	dir, err := CacheDir()
	if err != nil {
		t.Fatal(err)
	}
	cfg, _ := Dir()
	if dir != filepath.Join(cfg, "cache") {
		t.Fatalf("CacheDir() = %q, want the folder cache in %q", dir, cfg)
	}
	// The temp folder itself is below %LOCALAPPDATA%: the sandbox folder
	// is what keeps it apart.
	if !strings.HasPrefix(filepath.Base(cfg), sandboxPrefix) {
		t.Fatalf("CacheDir() = %q is not in a sandbox folder", dir)
	}
	own := t.TempDir()
	SetDir(own)
	t.Cleanup(func() { SetDir("") })
	if dir, _ := CacheDir(); dir != filepath.Join(own, "cache") {
		t.Fatalf("with SetDir: %q", dir)
	}
}

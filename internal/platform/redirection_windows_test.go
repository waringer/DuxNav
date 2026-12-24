//go:build windows

package platform_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// The policy cannot be taken back, so a process of its own tries it:
// TestRedirectionChild in the folder redirDirEnv, with the policy if
// redirBlockEnv is set. It writes the error code of each step to codes.json.
const (
	redirDirEnv   = "DUXNAV_TEST_REDIRECTION_DIR"
	redirBlockEnv = "DUXNAV_TEST_REDIRECTION_BLOCK"
)

func TestRedirectionChild(t *testing.T) {
	dir := os.Getenv(redirDirEnv)
	if dir == "" {
		t.Skip("only as a process of TestBlockForeignJunctions")
	}
	codes := map[string]uint32{}
	note := func(name string, err error) {
		var en windows.Errno
		switch {
		case err == nil:
			codes[name] = 0
		case errors.As(err, &en):
			codes[name] = uint32(en)
		default:
			codes[name] = ^uint32(0)
			t.Logf("%s: %v", name, err)
		}
	}
	if os.Getenv(redirBlockEnv) != "" {
		note("policy", platform.BlockForeignJunctions())
	}
	fs := local.FS{}
	ctx := context.Background()
	in := func(link string) {
		p := func(name string) string { return filepath.Join(dir, link, name) }
		note(link+" list", fs.List(ctx, filepath.Join(dir, link), func([]vfs.Entry) {}))
		platform.WithBackup(func() { // impersonates
			note(link+" list with backup", fs.List(ctx, filepath.Join(dir, link), func([]vfs.Entry) {}))
		})
		note(link+" final", second(platform.FinalPath(p("v.txt"))))
		note(link+" copy from", fs.CopyFile(ctx, p("v.txt"), filepath.Join(dir, link+"-out.txt"), false, nil))
		note(link+" copy to", fs.CopyFile(ctx, filepath.Join(dir, "src.txt"), p(link+"-in.txt"), false, nil))
		note(link+" create", fs.Create(p(link+"-new.txt"), nil))
		note(link+" mkdir", fs.Mkdir(p(link+"-dir")))
		note(link+" rename", fs.Rename(p("r-"+link+".txt"), p("r2-"+link+".txt")))
		note(link+" remove", fs.Remove(p("d-"+link+".txt")))
	}
	in("j")
	if _, err := os.Lstat(filepath.Join(dir, "s")); err == nil {
		in("s")
	}
	// The junction itself.
	j := filepath.Join(dir, "own")
	note("own stat", second(fs.Stat(dir, "own")))
	note("own readlink", second(os.Readlink(j)))
	note("own copy", fs.CopyDirLink(j, j+"-copy"))
	note("own rename", fs.Rename(j, j+"2"))
	note("own remove", fs.Remove(j+"2"))
	// One the system made.
	note("system", second(platform.FinalPath(os.Getenv("SystemDrive")+`\Documents and Settings`)))
	b, _ := json.Marshal(codes)
	if err := os.WriteFile(filepath.Join(dir, "codes.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func second[T any](_ T, err error) error { return err }

// redirection runs TestRedirectionChild and returns its codes and the folder
// its links lead to.
func redirection(t *testing.T, block bool) (codes map[string]uint32, target string) {
	t.Helper()
	dir := t.TempDir()
	target = filepath.Join(dir, "target")
	os.Mkdir(target, 0o755)
	for _, p := range []string{"src.txt", `target\v.txt`, `target\r-j.txt`, `target\d-j.txt`, `target\r-s.txt`, `target\d-s.txt`} {
		if err := os.WriteFile(filepath.Join(dir, p), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, j := range []string{"j", "own"} {
		if err := (local.FS{}).Junction(target, filepath.Join(dir, j)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(target, filepath.Join(dir, "s")); err != nil {
		t.Logf("no symbolic links here: %v", err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestRedirectionChild$", "-test.v")
	cmd.Env = append(os.Environ(), redirDirEnv+"="+dir)
	if block {
		cmd.Env = append(cmd.Env, redirBlockEnv+"=1")
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	b, err := os.ReadFile(filepath.Join(dir, "codes.json"))
	if err == nil {
		err = json.Unmarshal(b, &codes)
	}
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	t.Logf("block %v: %v", block, codes)
	return codes, target
}

// TestBlockForeignJunctions: with the policy a process follows no junction
// created without administrator rights, but can still work with the junction
// itself and follows those of the system. Without it, it follows them.
func TestBlockForeignJunctions(t *testing.T) {
	if windows.GetCurrentProcessToken().IsElevated() {
		t.Skip("junctions made here would be trusted")
	}
	ops := []string{"list", "list with backup", "final", "copy from", "copy to", "create", "mkdir", "rename", "remove"}
	own := []string{"stat", "readlink", "copy", "rename", "remove"}
	const untrusted = 448 // ERROR_UNTRUSTED_MOUNT_POINT

	codes, _ := redirection(t, false)
	for _, op := range ops {
		if c := codes["j "+op]; c != 0 {
			t.Errorf("without the policy: %s = %d", op, c)
		}
	}
	codes, target := redirection(t, true)
	if c := codes["policy"]; c != 0 {
		t.Skipf("not supported here: error %d", c)
	}
	for _, op := range ops {
		if c := codes["j "+op]; c != untrusted {
			t.Errorf("%s through a junction = %d, want %d", op, c, untrusted)
		}
	}
	for _, op := range own {
		if c := codes["own "+op]; c != 0 {
			t.Errorf("%s of the junction = %d", op, c)
		}
	}
	if c := codes["system"]; c == untrusted {
		t.Error("a junction of the system is not followed")
	}
	es, err := os.ReadDir(target)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range es {
		switch e.Name() {
		case "j-in.txt", "j-new.txt", "j-dir", "r2-j.txt":
			t.Errorf("%s was made behind the junction", e.Name())
		}
	}
}

package elevate

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

func mklink(t *testing.T, link, target string) {
	t.Helper()
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
		t.Skipf("mklink: %v %s", err, out)
	}
}

// realLease leases roots from a helper with the real file system.
func realLease(t *testing.T, roots ...string) *Lease {
	t.Helper()
	a, b := net.Pipe()
	served := make(chan struct{})
	go func() { defer close(served); Serve(b, local.FS{}, testAccount); b.Close() }()
	c := NewClient(a)
	t.Cleanup(func() { c.Close(); <-served })
	l, err := c.Lease(FixRoots(nil, roots))
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// TestHelperResolvesLinks: what a junction or symbolic link in the folders
// of the job leads to is not part of the job; the link itself is.
func TestHelperResolvesLinks(t *testing.T) {
	dir := t.TempDir()
	job, out := filepath.Join(dir, "job"), filepath.Join(dir, "out")
	for _, d := range []string{job, filepath.Join(out, "sub"), filepath.Join(job, "in")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	victim := filepath.Join(out, "v.txt")
	os.WriteFile(victim, []byte("keep"), 0o644)
	// The message has the long path; the temp folder may be a short one.
	long, err := platform.FinalPath(victim)
	if err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(job, "src.txt")
	os.WriteFile(src, []byte("new"), 0o644)
	j := filepath.Join(job, "j")
	mklink(t, j, out)
	mklink(t, filepath.Join(job, "ji"), filepath.Join(job, "in"))
	l := realLease(t, job)
	ctx := context.Background()
	refused := func(name string, err error) {
		t.Helper()
		if !errors.Is(err, ErrOutsideJob) {
			t.Errorf("%s = %v, want ErrOutsideJob", name, err)
		}
	}
	err = l.Remove(filepath.Join(j, "v.txt"))
	refused("Remove", err)
	if err != nil && !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(`leads to `+long)) {
		t.Errorf("%v does not name %s", err, long)
	}
	refused("List", l.List(ctx, j, func([]vfs.Entry) {}))
	refused("Mkdir", l.Mkdir(filepath.Join(j, "new", "x")))
	refused("Create", l.Create(filepath.Join(j, "n.txt"), nil))
	refused("CopyFile to", l.CopyFile(ctx, src, filepath.Join(j, "v.txt"), true, nil))
	refused("CopyFile from", l.CopyFile(ctx, filepath.Join(j, "v.txt"), filepath.Join(job, "c.txt"), false, nil))
	refused("RenameReplace", l.RenameReplace(src, filepath.Join(j, "v.txt")))
	refused("Rename from", l.Rename(filepath.Join(j, "sub"), filepath.Join(job, "sub")))
	refused("InheritACL", l.InheritACL(filepath.Join(j, "sub")))
	// That of the link itself is one of the job: see TestExactLinkItself.
	if e, th := (&request{Op: opInheritACL}).paths(); len(e) != 1 || len(th) != 0 {
		t.Error("InheritACL follows a link")
	}
	for _, p := range []string{j, filepath.Join(j, "sub")} {
		f := platform.Folder{Path: p}
		_, _, grant := l.GrantRead(f, "S-1-5-32-546")
		_, rights := l.UserRights(f, "S-1-5-32-546")
		for name, err := range map[string]error{"GrantRead": grant, "UserRights": rights, "SetUserRights": l.SetUserRights(f, "S-1-5-32-546", "")} {
			if p == j { // the link belongs to the job, but has no rights to change
				if !errors.Is(err, platform.ErrNotThere) {
					t.Errorf("%s = %v, want ErrNotThere", name, err)
				}
				continue
			}
			refused(name, err)
		}
	}
	_, err = l.Stat(j, "v.txt")
	refused("Stat", err)
	_, err = l.CreateWithACL(filepath.Join(job, "t"), filepath.Join(j, "v.txt"))
	refused("CreateWithACL", err)
	if b, _ := os.ReadFile(victim); string(b) != "keep" {
		t.Fatalf("v.txt holds %q", b)
	}
	// Files behind symbolic links, also one whose target is missing:
	// writing would create it.
	for _, name := range []string{"v.txt", "missing.txt"} {
		s := filepath.Join(job, "s-"+name)
		if err := os.Symlink(filepath.Join(out, name), s); err != nil {
			t.Logf("symbolic links not supported here: %v", err)
			break
		}
		refused("CopyFile onto the link to "+name, l.CopyFile(ctx, src, s, true, nil))
		refused("Flush "+name, l.Flush(s))
		if err := l.Rename(s, s+"2"); err != nil {
			t.Errorf("Rename the link to %s: %v", name, err)
		}
		if err := l.Remove(s + "2"); err != nil {
			t.Errorf("Remove the link to %s: %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(out, "missing.txt")); err == nil {
		t.Error("created through the dangling link")
	}
	// Allowed: a link that stays inside, the link itself.
	for _, c := range []struct {
		name string
		do   func() error
	}{
		{"Create behind a link inside", func() error { return l.Create(filepath.Join(job, "ji", "n.txt"), nil) }},
		{"Mkdir", func() error { return l.Mkdir(filepath.Join(job, "d")) }},
		{"Rename the link", func() error { return l.Rename(j, j+"2") }},
		{"Remove the link", func() error { return l.Remove(j + "2") }},
	} {
		if err := c.do(); err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	if _, err := os.Lstat(j); err == nil {
		t.Error("the link is still there")
	}
	if b, _ := os.ReadFile(victim); string(b) != "keep" {
		t.Fatalf("v.txt holds %q", b)
	}
}

// TestHelperRootBehindLink: the folders of a job may lie behind links or be
// one, may have short or other-case names and may not exist yet.
func TestHelperRootBehindLink(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "real")
	os.MkdirAll(filepath.Join(real, "sub"), 0o755)
	mklink(t, filepath.Join(dir, "j"), real)
	for _, root := range []string{
		filepath.Join(dir, "j"), filepath.Join(dir, "j", "sub"), filepath.Join(dir, "J", "new", "deep"),
		`\\?\` + filepath.Join(dir, "j", "sub"),
	} {
		l := realLease(t, root)
		if strings.HasSuffix(root, "deep") {
			os.MkdirAll(filepath.Dir(root), 0o755)
			if err := l.Mkdir(root); err != nil {
				t.Errorf("Mkdir(%s) = %v", root, err)
			}
		}
		p := filepath.Join(root, "f.txt")
		if err := l.Create(p, nil); err != nil {
			t.Errorf("Create(%s) = %v", p, err)
		}
		if err := l.Remove(p); err != nil {
			t.Errorf("Remove(%s) = %v", p, err)
		}
	}
}

// TestLeaseDoesNotBlock: a root that takes long to resolve (a dead share)
// holds up neither the other leases nor their calls, and a path that
// cannot be resolved is refused.
func TestLeaseDoesNotBlock(t *testing.T) {
	gate := make(chan struct{})
	final := func(p string) (string, error) {
		switch n, _ := normalize(p); {
		case strings.HasPrefix(n, `\\dead\`):
			<-gate
			return "", os.ErrNotExist
		case strings.Contains(n, "odd"):
			return "", errors.New("no final path")
		default:
			return n, nil
		}
	}
	a, b := net.Pipe()
	served := make(chan struct{})
	go func() { defer close(served); serve(b, &recordFS{}, "", final, nil); b.Close() }()
	c := NewClient(a)
	defer func() { c.Close(); <-served }()
	slow := make(chan error, 1)
	go func() { _, err := c.Lease(FixRoots(nil, []string{`\\dead\sh\x`})); slow <- err }()
	done := make(chan error, 1)
	go func() {
		l, err := c.Lease(FixRoots(nil, []string{`C:\job`}))
		if err == nil {
			err = l.Mkdir(`C:\job\a`)
		}
		if err == nil && l.Mkdir(`C:\job\odd\a`) == nil {
			err = errors.New("a path that cannot be resolved was accepted")
		}
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(5 * time.Second):
		t.Error("blocked by the other lease")
	}
	close(gate)
	if err := <-slow; err != nil {
		t.Errorf("slow lease: %v", err)
	}
}

// TestHelperSameFile: both entries belong to the job; a link may lead out
// of its folders, but only yes or no comes back.
func TestHelperSameFile(t *testing.T) {
	dir := t.TempDir()
	job, out := filepath.Join(dir, "job"), filepath.Join(dir, "secret")
	for _, p := range []string{filepath.Join(job, "x.txt"), filepath.Join(out, "x.txt")} {
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, nil, 0o644)
	}
	mklink(t, filepath.Join(job, "j"), out)
	mklink(t, filepath.Join(job, "self"), job)
	mklink(t, filepath.Join(job, "dead"), filepath.Join(out, "missing"))
	l := realLease(t, job)
	x := filepath.Join(job, "x.txt")
	for _, p := range [][2]string{{x, filepath.Join(out, "x.txt")}, {filepath.Join(out, "x.txt"), x}, {x, filepath.Join(job, "j", "x.txt")}} {
		if _, err := l.SameFile(p[0], p[1], true); !errors.Is(err, ErrOutsideJob) {
			t.Errorf("SameFile(%s, %s) = %v, want ErrOutsideJob", p[0], p[1], err)
		}
	}
	if same, err := l.SameFile(filepath.Join(job, "self", "x.txt"), x, false); !same || err != nil {
		t.Errorf("behind a junction: %v, %v", same, err)
	}
	if same, err := l.SameFile(filepath.Join(job, "j"), x, true); same || err != nil {
		t.Errorf("link that leads out: %v, %v", same, err)
	}
	if _, err := l.SameFile(filepath.Join(job, "dead"), x, true); !errors.Is(err, os.ErrNotExist) || strings.Contains(err.Error(), "secret") {
		t.Errorf("dead link: %v, want not found without the path", err)
	}
}

// TestHelperReadsFiles: real files in the folder and behind links that stay
// in it are read, others are not.
func TestHelperReadsFiles(t *testing.T) {
	dir := t.TempDir()
	job, out := filepath.Join(dir, "job"), filepath.Join(dir, "out")
	for _, d := range []string{filepath.Join(job, "in"), out} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []string{filepath.Join(job, "in", "a.txt"), filepath.Join(out, "v.txt")} {
		if err := os.WriteFile(p, []byte("content"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mklink(t, filepath.Join(job, "ji"), filepath.Join(job, "in"))
	mklink(t, filepath.Join(job, "jo"), out)
	l, err := realLease(t, job).c.LeaseRead([]string{job})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"in", "ji"} {
		if r, err := l.ReadRange(filepath.Join(job, d, "a.txt"), 3, 100); err != nil || string(r.Data) != "tent" || r.Size != 7 {
			t.Errorf("%s: %q of %d, %v", d, r.Data, r.Size, err)
		}
	}
	for _, p := range []string{filepath.Join(job, "in", "a.txt"), filepath.Join(out, "v.txt")} {
		if err := os.WriteFile(p+":Zone.Identifier", []byte("mark"), 0o644); err != nil {
			t.Skip("no streams here:", err)
		}
	}
	want, err := platform.FinalPath(filepath.Join(job, "in", "a.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if r, err := l.ReadZone(filepath.Join(job, "ji", "a.txt")); err != nil || string(r.Data) != "mark" || r.Place != want || r.ID == "" {
		t.Errorf("mark %+v, %v; want it at %s", r, err, want)
	}
	for _, p := range []string{filepath.Join(job, "jo", "v.txt"), filepath.Join(out, "v.txt")} {
		if r, err := l.ReadRange(p, 0, 100); !errors.Is(err, ErrOutsideJob) || len(r.Data) > 0 {
			t.Errorf("%s: %q, %v, want ErrOutsideJob", p, r.Data, err)
		}
		if r, err := l.ReadZone(p); !errors.Is(err, ErrOutsideJob) || len(r.Data) > 0 || r.Place+r.ID != "" {
			t.Errorf("mark of %s: %+v, %v, want ErrOutsideJob", p, r, err)
		}
	}
	if _, err := l.ReadRange(filepath.Join(job, "in"), 0, 100); err == nil {
		t.Error("read a folder")
	}
}

// TestHelperInto: junctions are followed to tell whether a target lies in a
// folder, also one that does not exist yet; both paths belong to the job,
// and of a link that leads out only yes or no comes back.
func TestHelperInto(t *testing.T) {
	dir := t.TempDir()
	job, out := filepath.Join(dir, "job"), filepath.Join(dir, "secret")
	a := filepath.Join(job, "a")
	for _, p := range []string{filepath.Join(a, "sub"), filepath.Join(job, "b"), filepath.Join(job, "ab"), out} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	mklink(t, filepath.Join(job, "ja"), a)
	mklink(t, filepath.Join(job, "jo"), out)
	mklink(t, filepath.Join(job, "dead"), filepath.Join(out, "missing"))
	l := realLease(t, job)
	for _, c := range []struct {
		target, src string
		want        bool
	}{
		{`b\a`, "a", false},
		{`ab\a`, "a", false},
		{"a", "a", false}, // beside itself, not in it
		{`a\a`, "a", true},
		{`a\sub\new\a`, "a", true},
		{`ja\a`, "a", true},
		{`ja\new\deep\a`, "a", true},
		{`a\sub\x`, "ja", true},
		{`b\jo`, "jo", false},
	} {
		if in, err := l.Into(filepath.Join(job, c.target), filepath.Join(job, c.src)); in != c.want || err != nil {
			t.Errorf("Into(%s, %s) = %v, %v, want %v", c.target, c.src, in, err, c.want)
		}
	}
	for _, p := range [][2]string{{filepath.Join(out, "a"), a}, {filepath.Join(job, "b", "a"), out}, {filepath.Join(job, "jo", "a"), a}} {
		if _, err := l.Into(p[0], p[1]); !errors.Is(err, ErrOutsideJob) {
			t.Errorf("Into(%s, %s) = %v, want ErrOutsideJob", p[0], p[1], err)
		}
	}
	if _, err := l.Into(filepath.Join(job, "b", "x"), filepath.Join(job, "dead")); !errors.Is(err, os.ErrNotExist) || strings.Contains(err.Error(), "secret") {
		t.Errorf("dead link: %v, want not found without the path", err)
	}
}

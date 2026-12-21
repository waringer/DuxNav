package job

import (
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/platform"
)

// protect gives path rights of its own, for the user alone, and returns
// its DACL.
func protect(t *testing.T, path string) string {
	t.Helper()
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	sd, err := windows.SecurityDescriptorFromString("D:P(A;;FA;;;" + u.User.Sid.String() + ")")
	if err != nil {
		t.Fatal(err)
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil); err != nil {
		t.Fatal(err)
	}
	return daclOf(t, path)
}

func daclOf(t *testing.T, path string) string {
	t.Helper()
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	return sd.String()
}

// TestOverwriteKeepsRights: a replaced file keeps rights of its own, by a
// copy, a move between volumes and in the elevated helper; one without
// takes those of its folder.
func TestOverwriteKeepsRights(t *testing.T) {
	for _, c := range []struct {
		name     string
		kind     Kind
		elevated bool
	}{{"copy", Copy, false}, {"move", Move, false}, {"elevated", Copy, true}} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			a, b := filepath.Join(root, "a"), filepath.Join(root, "b")
			for _, n := range []string{"own.txt", "plain.txt"} {
				write(t, filepath.Join(a, n), "new")
				write(t, filepath.Join(b, n), "old")
			}
			own, plain := filepath.Join(b, "own.txt"), filepath.Join(b, "plain.txt")
			wantOwn, wantPlain := protect(t, own), daclOf(t, plain)
			cfg := Config{Volume: byTop(root)}
			if c.elevated {
				cfg.FS, cfg.Elevate = writeDenyFS{}, pipeElevate(t)
			}
			q := newQueue(t, cfg)
			id := q.Add(Spec{Kind: c.kind, AskErrors: true, Sources: []string{filepath.Join(a, "own.txt"), filepath.Join(a, "plain.txt")}, Dest: b, Policy: Overwrite})
			if c.elevated {
				failure(t, q, id)
				q.Answer(id, RetryElevated)
			}
			noErrors(t, wait(t, q, id))
			wantTree(t, b, "own.txt=new", "plain.txt=new")
			if got := daclOf(t, own); got != wantOwn {
				t.Errorf("own rights: %s, want %s", got, wantOwn)
			}
			if got := daclOf(t, plain); got != wantPlain {
				t.Errorf("inherited rights: %s, want %s", got, wantPlain)
			}
		})
	}
}

// TestOverwriteHardLinksKeepsRights: a further name of a file does not
// replace a file with rights of its own by a link, which would share them.
func TestOverwriteHardLinksKeepsRights(t *testing.T) {
	root := t.TempDir()
	src, dest := filepath.Join(root, "a"), filepath.Join(root, "b")
	linked(t, filepath.Join(src, "x.txt"), "new", filepath.Join(src, "y.txt"), filepath.Join(src, "z.txt"))
	want := map[string]string{}
	for _, n := range []string{"x.txt", "y.txt", "z.txt"} {
		p := filepath.Join(dest, "a", n)
		write(t, p, "old")
		if n == "y.txt" {
			protect(t, p)
		}
		want[p] = daclOf(t, p)
	}
	q := newQueue(t, Config{Slots: func(platform.VolumeKind) int { return 1 }})
	noErrors(t, run(t, q, Spec{Kind: Copy, Sources: []string{src}, Dest: dest, Policy: Overwrite, KeepHardLinks: true}))
	wantTree(t, dest, "a/", "a/x.txt=new", "a/y.txt=new", "a/z.txt=new")
	for p, w := range want {
		if got := daclOf(t, p); got != w {
			t.Errorf("%s: %s, want %s", filepath.Base(p), got, w)
		}
	}
	sameFile(t, 2, filepath.Join(dest, "a", "x.txt"), filepath.Join(dest, "a", "z.txt"))
}

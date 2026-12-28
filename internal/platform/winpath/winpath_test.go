package winpath

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestLong(t *testing.T) {
	windows := runtime.GOOS == "windows"
	for _, c := range [][2]string{ // want "": unchanged
		{`C:\a\foo.`, `\\?\C:\a\foo.`},
		{`C:\a\foo `, `\\?\C:\a\foo `},
		{`C:\a\foo`, `\\?\C:\a\foo`},
		{`C:/a/foo./b`, `\\?\C:\a\foo.\b`},
		{`C:\a\...`, `\\?\C:\a\...`},
		{`C:\a\.`, `\\?\C:\a`},
		{`C:\a\..\b\`, `\\?\C:\b`},
		{`C:\`, `\\?\C:\`},
		{`\\srv\share\foo.`, `\\?\UNC\srv\share\foo.`},
		{`\\srv\share\foo`, `\\?\UNC\srv\share\foo`},
		{`//srv/share/foo`, `\\?\UNC\srv\share\foo`},
		{`\\srv\share\`, `\\?\UNC\srv\share\`},
		{`\\srv\share`, `\\?\UNC\srv\share`},
		{`C:`, ``},
		{`C:foo.`, ``},
		{`\foo.`, ``},
		{`\\srv`, ``},
		{`\\srv\`, ``},
		{`\\?\C:\a\foo.`, ``},
		{`\\?\UNC\srv\share\a`, ``},
		{`\\.\pipe\x.`, ``},
		{`\??\C:\a`, ``},
		{`foo.`, ``},
		{`https://example.com/foo.`, ``},
		{`::{645FF040-5081-101B-9F08-00AA002F954E}`, ``},
		{``, ``},
	} {
		want := c[1]
		if want == "" || !windows {
			want = c[0]
		}
		if got := Long(c[0]); got != want {
			t.Errorf("Long(%q) = %q, want %q", c[0], got, want)
		}
	}
	for _, p := range []string{`C:\a\foo.`, `C:\`, `\\srv\share\a`, `foo`} {
		if got := Plain(Long(p)); got != p {
			t.Errorf("Plain(Long(%q)) = %q", p, got)
		}
	}
	for p, want := range map[string]bool{`C:\a\foo.`: true, `\\?\C:\a\foo.`: true, `\\?\UNC\srv\share\foo `: true, `C:\a\foo`: false, `C:\a.b\.git\x y`: false, `C:\a\..\b`: false} {
		if err := Check("test", p); errors.Is(err, ErrInexact) != (want && windows) {
			t.Errorf("Check(%q) = %v", p, err)
		}
	}
}

func TestVolumeKey(t *testing.T) {
	windows := runtime.GOOS == "windows"
	for _, c := range [][2]string{
		{`c:\a`, `C:`},
		{`C:\`, `C:`},
		{`c:`, `C:`},
		{`\\srv\Share\a\b`, `\\SRV\SHARE`},
		{`//srv/share/a`, `\\SRV\SHARE`},
		{`\\srv\other`, `\\SRV\OTHER`},
		{`\a`, `\`},
		{``, `\`},
	} {
		want := c[1]
		if !windows {
			want = "/"
		}
		if got := VolumeKey(c[0]); got != want {
			t.Errorf("VolumeKey(%q) = %q, want %q", c[0], got, want)
		}
	}
}

// Only a target that needs it is written with \\?\.
func TestLinkTarget(t *testing.T) {
	for in, want := range map[string]string{
		`C:\a\foo.`: `\\?\C:\a\foo.`, `C:\a\foo`: `C:\a\foo`, `foo.`: `foo.`, `..\foo`: `..\foo`,
	} {
		if runtime.GOOS != "windows" {
			want = in
		}
		if got := LinkTarget(in); got != want {
			t.Errorf("LinkTarget(%q) = %q, want %q", in, got, want)
		}
	}
}

// Every error names the path as people write it, those of an open file too.
func TestErrors(t *testing.T) {
	dir := t.TempDir()
	gone := filepath.Join(dir, "gone", "x")
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	check := func(what string, err error) {
		t.Helper()
		if err == nil || strings.Contains(err.Error(), prefix) || !strings.Contains(err.Error(), dir) {
			t.Errorf("%s: %v", what, err)
		}
	}
	_, err := Open(gone)
	check("Open", err)
	_, err = OpenFile(file, os.O_CREATE|os.O_EXCL, 0o644)
	check("OpenFile", err)
	_, err = Stat(gone)
	check("Stat", err)
	_, err = Lstat(gone)
	check("Lstat", err)
	_, err = Readlink(gone)
	check("Readlink", err)
	_, err = ReadFile(gone)
	check("ReadFile", err)
	_, err = ReadDir(gone)
	check("ReadDir", err)
	check("Mkdir", Mkdir(gone, 0o755))
	check("MkdirAll", MkdirAll(filepath.Join(file, "x"), 0o755))
	check("Remove", Remove(gone))
	check("Link", Link(gone, file))
	check("Chtimes", Chtimes(gone, time.Now(), time.Now()))

	d, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if d.Name() != dir {
		t.Errorf("Name = %q", d.Name())
	}
	if _, err := d.Read(make([]byte, 1)); err == io.EOF {
		t.Error("a folder read as a file")
	} else {
		check("Read", err)
	}
	d.Close()
	_, err = d.ReadDir(1)
	check("ReadDir of a closed folder", err)
	check("Close twice", d.Close())
}

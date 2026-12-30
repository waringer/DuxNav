package ui

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// stubStat replaces the check of TO by stat and returns the paths asked for.
func stubStat(t *testing.T, stat func(p string) (os.FileInfo, error)) *[]string {
	var asked []string
	statPathHook.use(t, func(p string) (os.FileInfo, error) {
		asked = append(asked, p)
		return stat(p)
	})
	return &asked
}

func statError(p string, err error) error {
	return &fs.PathError{Op: "GetFileAttributesEx", Path: p, Err: err}
}

// A server that cannot be reached is reported at once with path and reason:
// Go counts ERROR_BAD_NETPATH as fs.ErrNotExist, which once made resolveTo
// ask for the parent folder too and say "not found".
func TestResolveToNetworkError(t *testing.T) {
	for _, c := range []struct {
		to, title string
		err       error
	}{
		{`\\10.255.255.1\x`, "Server not reachable", windows.ERROR_BAD_NETPATH},
		{`\\srv\share\a\b`, "Server not reachable", windows.ERROR_BAD_NET_NAME},
		{`U:\a\b`, "Drive not connected", windows.ERROR_BAD_NETPATH},
	} {
		for _, one := range []bool{true, false} {
			asked := stubStat(t, func(p string) (os.FileInfo, error) { return nil, statError(p, c.err) })
			_, _, err := resolveTo(`C:\base`, c.to, one)
			want := "TO: " + c.title + ": " + c.to + " (" + c.err.Error() + ")"
			if err == nil || err.Error() != want {
				t.Errorf("%s, one %v: %v, want %s", c.to, one, err, want)
			}
			if len(*asked) != 1 {
				t.Errorf("%s, one %v: asked for %v", c.to, one, *asked)
			}
		}
	}
}

// The network may go away between the two checks.
func TestResolveToNetworkErrorParent(t *testing.T) {
	const to = `\\srv\share\a\new.txt`
	stubStat(t, func(p string) (os.FileInfo, error) {
		if p == to {
			return nil, statError(p, windows.ERROR_FILE_NOT_FOUND)
		}
		return nil, statError(p, windows.ERROR_NETNAME_DELETED)
	})
	_, _, err := resolveTo(`C:\base`, to, true)
	if err == nil || !strings.HasPrefix(err.Error(), `TO: Server not reachable: \\srv\share\a (`) {
		t.Fatalf("%v", err)
	}
}

// The messages show the path as it was given.
func TestResolveToPathInMessage(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "f.txt")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	stubStat(t, func(p string) (os.FileInfo, error) {
		switch p {
		case file:
			return os.Stat(p)
		case `C:\base`, `C:\`:
			return os.Stat(dir)
		}
		return nil, statError(p, windows.ERROR_PATH_NOT_FOUND)
	})
	for _, c := range []struct {
		to   string
		one  bool
		want string
	}{
		{`C:\fehlt\x`, false, `TO: folder "C:\fehlt\x" not found`},
		{`C:\fehlt\x`, true, `TO: folder "C:\fehlt" not found`},
		{`C:\fehlt\x\`, true, `TO: folder "C:\fehlt\x" not found`},
		{`\\srv\share\a`, false, `TO: folder "\\srv\share\a" not found`},
		{file, false, `TO: "` + file + `" is not a folder`},
		{`\a\b`, true, `TO: folder "C:\a" not found`},
		{`a\b`, true, `TO: folder "C:\base\a" not found`},
		{`neu\`, true, `TO: folder "C:\base\neu" not found`},
		{`\neu/`, true, `TO: folder "C:\neu" not found`},
		{file[2:] + `\`, true, `TO: "` + file + `" is not a folder`},
		{`C:a`, true, `TO: "C:a" is not a full path`},
		{`C:\a?b`, true, `TO: "a?b": '?' is not allowed`},
	} {
		if _, _, err := resolveTo(`C:\base`, c.to, c.one); err == nil || err.Error() != c.want {
			t.Errorf("%s, one %v: %v, want %s", c.to, c.one, err, c.want)
		}
	}
}

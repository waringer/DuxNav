package winpath

import "golang.org/x/sys/windows"

// UTF16 returns path in its Long form for a call of Win32.
func UTF16(path string) (*uint16, error) { return windows.UTF16PtrFromString(Long(path)) }

// ShellUTF16 returns path for a call into the shell, the one way there for
// an existing or new entry: ErrInexact, as from Check, if the shell would
// take it for another entry.
func ShellUTF16(op, path string) (*uint16, error) {
	if err := Check(op, path); err != nil {
		return nil, err
	}
	return windows.UTF16PtrFromString(path)
}

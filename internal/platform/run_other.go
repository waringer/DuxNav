//go:build !windows

package platform

import (
	"errors"
	"os/exec"
	"strings"
)

// Run starts file with args in folder dir ("": the current one) without
// waiting for it. admin is only supported on Windows.
func Run(file string, args []string, dir string, admin bool, _ uintptr) error {
	if admin {
		return errors.ErrUnsupported
	}
	cmd := exec.Command(file, args...)
	cmd.Dir = dir
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }() // reap the process
	return nil
}

// RunParams is only supported on Windows: elsewhere a program gets its
// arguments as a list, not as one command line text.
func RunParams(string, string, string, bool, uintptr) error { return errors.ErrUnsupported }

// AdminOpener is only supported on Windows.
func AdminOpener(string) (exe, params string, err error) { return "", "", errors.ErrUnsupported }

// JoinArgs joins args with spaces, each in double quotes.
func JoinArgs(args []string) string {
	q := make([]string, len(args))
	for i, a := range args {
		q[i] = `"` + a + `"`
	}
	return strings.Join(q, " ")
}

// startExact is only needed on Windows.
func startExact(string, string, string) error { return errors.ErrUnsupported }

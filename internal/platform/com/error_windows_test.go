//go:build windows

package com

import (
	"errors"
	"io/fs"
	"testing"
)

func TestErrorUnwrap(t *testing.T) {
	if err := Check("Save", 0x80070005); !errors.Is(err, fs.ErrPermission) { // E_ACCESSDENIED
		t.Errorf("E_ACCESSDENIED = %v, want ErrPermission", err)
	}
	if err := Check("Save", 0x80004005); errors.Is(err, fs.ErrPermission) || errors.Unwrap(err) != nil { // E_FAIL
		t.Errorf("E_FAIL unwraps to %v", errors.Unwrap(err))
	}
}

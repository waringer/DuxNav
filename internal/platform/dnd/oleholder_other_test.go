//go:build !windows

package dnd

func holdOLE() func() { return func() {} }

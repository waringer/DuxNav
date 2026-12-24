//go:build !windows

package winpath

func upperASCII(c byte) byte { return c }

func upper(r rune) rune { return r }

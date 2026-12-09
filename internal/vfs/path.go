package vfs

import "strings"

// SplitUNC splits a UNC path like `\\server\share\dir` into server and share.
// For a bare server path (`\\server`) share is empty. Device paths (`\\?\`,
// `\\.\`) are not treated as UNC paths. Only backslashes count, so the
// function never matches on Unix-like systems.
func SplitUNC(p string) (server, share string, ok bool) {
	if len(p) < 3 || p[0] != '\\' || p[1] != '\\' {
		return "", "", false
	}
	rest := p[2:]
	if rest[0] == '?' || rest[0] == '.' && (len(rest) == 1 || rest[1] == '\\') {
		return "", "", false
	}
	server, rest, _ = strings.Cut(rest, `\`)
	if server == "" {
		return "", "", false
	}
	share, _, _ = strings.Cut(strings.TrimLeft(rest, `\`), `\`)
	return server, share, true
}

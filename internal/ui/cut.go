package ui

import (
	"path/filepath"
	"runtime"
	"strings"
)

// cutSet are the paths we put on the clipboard with Cut: their icons are
// drawn faded until the clipboard changes (pasted, replaced by us or by
// another program).
type cutSet struct {
	seq   uint32
	paths map[string]struct{}
}

// cutKey makes paths comparable (see app.SamePath).
func cutKey(path string) string {
	path = filepath.Clean(path)
	if runtime.GOOS == "windows" {
		path = strings.ToLower(path)
	}
	return path
}

// set remembers paths as cut; seq is the clipboard's sequence number right
// after writing them.
func (c *cutSet) set(paths []string, seq uint32) {
	c.seq = seq
	c.paths = make(map[string]struct{}, len(paths))
	for _, p := range paths {
		c.paths[cutKey(p)] = struct{}{}
	}
}

func (c *cutSet) clear() { c.paths = nil }

// has reports whether path is cut and still on the clipboard.
func (c *cutSet) has(path string) bool {
	if len(c.paths) == 0 {
		return false
	}
	if osClip.Sequence() != c.seq {
		c.clear()
		return false
	}
	_, ok := c.paths[cutKey(path)]
	return ok
}

// Package rename computes new names for many items at once: a pipeline of
// steps turns each old name into a new one, and Check marks the rows that
// must not be renamed (invalid or duplicate names, existing targets). It
// never touches the disk; the caller lists the folder and runs the job.
package rename

import (
	"strings"
	"time"
)

// Item is an entry to rename together with what the placeholders read.
type Item struct {
	Name    string // current name
	Dir     bool
	Size    int64
	ModTime time.Time
	Parent  string // name of the parent folder, not its path
	// Folder is the folder of the item relative to the folder the rename
	// starts in ("" for that one), with the separator of the system. Names
	// are checked and counted per folder (PreviewTree).
	Folder string
}

// Split splits name into stem and extension. The extension starts at the
// last dot and includes it (".txt"), so stem+ext is name. Folders and names
// whose only dot is the first character (".gitignore") have none.
func Split(name string, dir bool) (stem, ext string) {
	if dir {
		return name, ""
	}
	i := strings.LastIndexByte(name, '.')
	if i <= 0 {
		return name, ""
	}
	return name[:i], name[i:]
}

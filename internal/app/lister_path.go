package app

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform/winpath"
	"github.com/waringer/DuxNav/internal/vfs"
)

// ThisPC is the virtual location listing all drives.
const ThisPC = ""

// RecycleBin is the location of the recycle bin (its shell parsing name):
// a virtual folder whose entries are named by their path in the bin.
const RecycleBin = "::{645FF040-5081-101B-9F08-00AA002F954E}"

// RecycleBinLabel and ThisPCLabel are the names of RecycleBin and ThisPC in
// English. The interface shows them translated and takes both as input.
const (
	RecycleBinLabel = "Recycle Bin"
	ThisPCLabel     = "This PC"
)

// IsVirtual reports whether p is a virtual location given by a shell
// parsing name (such as RecycleBin), not a folder of the file system.
// ThisPC is not: it has code of its own everywhere.
func IsVirtual(p string) bool { return strings.HasPrefix(p, "::") }

// IsPseudo reports whether p is no folder of the file system: ThisPC or a
// virtual location. Nothing can be created there, and folder sizes, free
// space and watching do not apply.
func IsPseudo(p string) bool { return p == ThisPC || IsVirtual(p) }

// VirtualName is the name shown for the virtual location p (tab, title,
// path bar), or "" if p is none.
func VirtualName(p string) string {
	switch {
	case p == RecycleBin:
		return i18n.T(RecycleBinLabel)
	case IsSearch(p):
		return SearchLabel(p)
	}
	return ""
}

// The kinds of locations (VirtualKind).
const (
	KindNone   = iota // a folder or ThisPC
	KindBin           // the recycle bin
	KindSearch        // search results
	KindOther         // another virtual location
	KindDrives        // ThisPC, only from LocationKind
)

// LocationKind is VirtualKind, but KindDrives for ThisPC: the kinds that
// have columns and a sort of their own.
func LocationKind(p string) int {
	if p == ThisPC {
		return KindDrives
	}
	return VirtualKind(p)
}

// VirtualKind returns the kind of the location p.
func VirtualKind(p string) int {
	switch {
	case !IsVirtual(p):
		return KindNone
	case p == RecycleBin:
		return KindBin
	case IsSearch(p):
		return KindSearch
	}
	return KindOther
}

// Join returns the full path of an entry in the current location. Entries
// of ThisPC and of virtual locations are named by their full path.
func (l *Lister) Join(name string) string {
	if IsPseudo(l.Path) {
		return name
	}
	return filepath.Join(l.Path, name)
}

// Parent returns the parent location of path: a drive root's is This PC,
// a share's its server.
func Parent(path string) string {
	parent, _ := parentOf(path)
	return parent
}

// parentOf returns the parent location of path and the name of path in it.
// Go treats `\\server` and `\\server\share` as volumes; the UNC hierarchy
// is This PC > \\server > share.
func parentOf(path string) (parent, name string) {
	if IsSearch(path) {
		if q, err := ParseSearchPath(path); err == nil {
			return q.From, "" // Go UP leads back to where the search started
		}
	}
	if IsVirtual(path) {
		return ThisPC, "" // no parent; ThisPC ends the fallback of a load
	}
	parent, name = filepath.Dir(path), filepath.Base(path)
	if server, share, ok := vfs.SplitUNC(path); ok {
		switch shareRoot := `\\` + server + `\` + share; {
		case share == "":
			return ThisPC, ""
		case len(path) <= len(shareRoot):
			return `\\` + server, share
		}
		return normalize(parent), name
	}
	if parent == path {
		return ThisPC, path
	}
	return parent, name
}

// TypedPath returns the path p as typed or pasted, without quotes around it
// and without blanks and line breaks that cannot belong to it. Text in quotes
// stays as it is. Without them a space at the end belongs to the name, and so
// does one at the beginning, unless a full path, one from the root, a drive or
// the name of a location follows.
func TypedPath(p string) string {
	p = strings.Trim(p, "\t\r\n")
	t := strings.TrimLeft(p, " \t\r\n")
	if strings.HasPrefix(t, `"`) {
		return strings.Trim(strings.TrimRight(t, " \t\r\n"), `"`)
	}
	p = strings.TrimRight(p, `"`)
	if _, ok := locationName(t); ok && t != "" || filepath.VolumeName(t) != "" || t != "" && os.IsPathSeparator(t[0]) {
		return strings.TrimRight(t, `"`)
	}
	return p
}

// locationName returns the location that p names: ThisPC for "This PC" (any
// case) and the empty string, or a virtual location. Names count in English
// and in the language of the interface. ok is false for a path.
func locationName(p string) (loc string, ok bool) {
	if p == "" {
		return ThisPC, true
	}
	p = strings.Trim(p, " \t\r\n")
	switch {
	case strings.EqualFold(p, ThisPCLabel), strings.EqualFold(p, i18n.T(ThisPCLabel)):
		return ThisPC, true
	case strings.EqualFold(p, RecycleBin), strings.EqualFold(p, RecycleBinLabel), strings.EqualFold(p, i18n.T(RecycleBinLabel)), strings.EqualFold(p, "shell:RecycleBinFolder"):
		return RecycleBin, true
	case IsVirtual(p):
		return p, true // unknown shell location: kept as is (filepath.Clean would mangle it)
	}
	return "", false
}

// Location returns the location that p, typed by the user, means in the
// folder base ("": none): a name like "This PC" or a virtual location
// itself, a path as winpath.Resolve takes it. ok is false if that cannot be
// told. Navigate takes any path from the working folder of the process.
func Location(base, p string) (loc string, ok bool) {
	p = TypedPath(p)
	if loc, ok = locationName(p); ok {
		return loc, true
	}
	full, ok := winpath.Resolve(base, p)
	if !ok {
		return "", false
	}
	return normalize(full), true
}

// normalize cleans a user supplied path. "This PC" (any case) and blank text
// mean ThisPC; a bare drive letter becomes its root. Only ASCII blanks are
// trimmed: a folder may be named a no-break space (U+00A0). A space at the
// end of a full path stays: a name may end with one.
func normalize(p string) string {
	p = TypedPath(p)
	if !filepath.IsAbs(p) {
		p = strings.TrimRight(p, " \t\r\n")
	}
	if loc, ok := locationName(p); ok {
		return loc
	}
	if len(p) == 2 && p[1] == ':' {
		p += string(filepath.Separator)
	}
	p = filepath.Clean(p)
	if _, _, ok := vfs.SplitUNC(p); ok {
		p = strings.TrimRight(p, `\`) // `\\server\share\` → `\\server\share`
	}
	return p
}

// childOf returns the name of the direct child of parent on the way to
// path, or "" if path is not below parent.
func childOf(parent, path string) string {
	if IsVirtual(parent) || IsVirtual(path) {
		return ""
	}
	if parent == ThisPC {
		if vol := filepath.VolumeName(path); vol != "" {
			return vol + string(filepath.Separator)
		}
		return ""
	}
	if server, share, ok := vfs.SplitUNC(parent); ok && share == "" {
		if s, sh, ok := vfs.SplitUNC(path); ok && strings.EqualFold(s, server) {
			return sh
		}
		return ""
	}
	rel, err := filepath.Rel(parent, path)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return ""
	}
	first, _, _ := strings.Cut(rel, string(filepath.Separator))
	return first
}

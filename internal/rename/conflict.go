package rename

import (
	"fmt"
	"runtime"
	"strings"
	"unicode/utf16"

	"github.com/waringer/DuxNav/internal/job"
)

// Issue says why a row must not be renamed, or that it stays as it is.
type Issue uint8

const (
	None      Issue = iota // the row can be renamed
	Unchanged              // new name is the old one; nothing to do
	Invalid                // the new name is not allowed (Detail says why)
	TooLong                // the new name is longer than maxName
	Duplicate              // another row gets the same new name
	Exists                 // the target exists and is not renamed away
)

// Blocks reports whether the issue keeps the whole set from being renamed.
func (i Issue) Blocks() bool { return i > Unchanged }

func (i Issue) String() string {
	switch i {
	case None:
		return "ok"
	case Unchanged:
		return "unchanged"
	case Invalid:
		return "invalid"
	case TooLong:
		return "too long"
	case Duplicate:
		return "duplicate"
	case Exists:
		return "exists"
	}
	return fmt.Sprintf("Issue(%d)", uint8(i))
}

// Row is one item of a preview.
type Row struct {
	Old, New string
	Folder   string // Item.Folder
	Issue    Issue
	Detail   string // explanation of the issue, for the user
}

// maxName is the longest name a folder entry may have: 255 UTF-16 units
// on Windows (NTFS), 255 bytes elsewhere.
const maxName = 255

// caseless is true where names differ only in case are the same file.
var caseless = runtime.GOOS == "windows"

// key is what names are compared by.
func key(name string) string {
	if caseless {
		return strings.ToUpper(name)
	}
	return name
}

func nameLen(name string) int {
	if runtime.GOOS != "windows" {
		return len(name)
	}
	n := 0
	for _, r := range name {
		n += max(1, utf16.RuneLen(r))
	}
	return n
}

// Check sets Issue and Detail of rows. existing are the names in the
// folder, the old names of rows included: a target that is the old name of
// a row that gets renamed is free (chains a→b→c and swaps a↔b), and a
// change of case only (a.txt → A.txt) is not a conflict.
func Check(rows []Row, existing []string) {
	olds := make(map[string]int, len(rows))
	for i, r := range rows {
		olds[key(r.Old)] = i
	}
	taken := make(map[string]bool, len(existing))
	for _, n := range existing {
		if k := key(n); !hasKey(olds, k) {
			taken[k] = true
		}
	}

	// final names: who ends up with which name
	final := make(map[string][]int, len(rows))
	for i := range rows {
		r := &rows[i]
		r.Issue, r.Detail = None, ""
		if r.New == r.Old {
			r.Issue = Unchanged
		} else if err := job.ValidName(r.New); err != nil {
			r.Issue, r.Detail = Invalid, err.Error()
		} else if nameLen(r.New) > maxName {
			r.Issue, r.Detail = TooLong, fmt.Sprintf("the name is longer than %d characters", maxName)
		}
		k := key(r.New)
		final[k] = append(final[k], i)
	}

	for i := range rows {
		r := &rows[i]
		if r.Issue != None {
			continue
		}
		k := key(r.New)
		if taken[k] {
			r.Issue, r.Detail = Exists, fmt.Sprintf(`"%s" already exists`, r.New)
			continue
		}
		for _, j := range final[k] {
			if j == i {
				continue
			}
			if rows[j].Issue == Unchanged {
				r.Issue, r.Detail = Exists, fmt.Sprintf(`"%s" already exists and keeps its name`, rows[j].Old)
			} else {
				r.Issue, r.Detail = Duplicate, fmt.Sprintf(`"%s" gets the same name`, rows[j].Old)
			}
			break
		}
	}
}

func hasKey(m map[string]int, k string) bool {
	_, ok := m[k]
	return ok
}

// Blocking returns the number of rows whose issue keeps the set from being
// renamed.
func Blocking(rows []Row) int {
	n := 0
	for _, r := range rows {
		if r.Issue.Blocks() {
			n++
		}
	}
	return n
}

package app

import "slices"

// ownDocsKeep is how many of the documents last saved are remembered
// (OwnDocs).
const ownDocsKeep = 8

// OwnDocs are the keys (DocKey) of the documents last saved to a
// configuration file from here, oldest first, so that reading them back
// after the change event is not taken for a change from outside. Set it to
// nil when a document from outside is applied: one saved here that comes
// back after it is a change, too.
type OwnDocs []string

// Note remembers key as a document given to be saved.
func (o *OwnDocs) Note(key string) {
	*o = append(*o, key)
	if n := len(*o); n > ownDocsKeep {
		*o = slices.Delete(*o, 0, n-ownDocsKeep)
	}
}

// Read reports whether the document read with key was saved from here, and
// forgets those saved before it: documents are read in the order they were
// in the file, so an older one that is read later was put back from
// outside. idle is whether no save is running or waiting.
func (o *OwnDocs) Read(key string, idle bool) bool {
	if key == "" {
		return false
	}
	i := slices.Index(*o, key)
	if i < 0 {
		return false
	}
	// The same document may have been saved twice, with others between
	// (a switch turned on, off and on). Once all is saved it is the last
	// one; until then the others may still be read.
	if last := len(*o) - 1; idle && (*o)[last] == key {
		i = last
	}
	*o = slices.Delete(*o, 0, i)
	return true
}

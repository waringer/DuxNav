// Package vfs defines the file system abstraction used by DuxNav.
//
// Providers list and stat; optional interfaces add watching, probing for
// subfolders and changing the file system (Writer, used by the job queue).
package vfs

import (
	"context"
	"io"

	"github.com/waringer/DuxNav/internal/i18n"
)

// ErrCrossVolume is matched (errors.Is) by a rename error whose target lies
// on another volume than the source, e.g. behind a junction: such a move
// has to copy.
var ErrCrossVolume = i18n.Errorf("not on the same volume")

// ErrUnsupported is returned by a provider (or Mux) asked for something it
// cannot do at that location, such as watching a virtual folder.
var ErrUnsupported = i18n.Errorf("not supported here")

// Attr is a set of entry attributes.
type Attr uint16

const (
	AttrDir Attr = 1 << iota
	AttrHidden
	AttrSystem
	AttrReadOnly
	AttrArchive
	AttrLink // symlink, junction or mount point
	// AttrOffline marks a file whose content is not on the disk: reading
	// it would fetch it first (cloud placeholders such as OneDrive's
	// "online only" files).
	AttrOffline
)

// Entry is one directory entry. It is kept small because listings may hold
// millions of them; derived values such as the type name are computed on demand.
type Entry struct {
	Name    string
	Size    int64
	ModTime int64 // unix seconds
	Created int64 // unix seconds, 0 if unknown
	Attr    Attr
	// Ext holds what only virtual locations know; nil for file system
	// entries, so that large listings stay small.
	Ext *EntryExt
}

// EntryExt are the details of an entry of a virtual location. There Name is
// a unique key (in the recycle bin the path of the item in the bin) and
// Display the name shown.
type EntryExt struct {
	Display string
	Origin  string // folder the item came from (recycle bin)
	Deleted int64  // unix seconds the item was deleted (recycle bin)

	// Drives (ThisPC; Size is the capacity).
	Free int64    // bytes free
	FS   string   // file system
	Kind i18n.Msg // type name, e.g. "Local Disk"
}

// DisplayName is the name shown for the entry: Ext.Display if set, else
// Name.
func (e *Entry) DisplayName() string {
	if e.Ext != nil && e.Ext.Display != "" {
		return e.Ext.Display
	}
	return e.Name
}

func (e *Entry) IsDir() bool     { return e.Attr&AttrDir != 0 }
func (e *Entry) Has(a Attr) bool { return e.Attr&a != 0 }
func (e *Entry) IsHidden() bool  { return e.Attr&(AttrHidden|AttrSystem) != 0 }

// IsHiddenAttr reports the hidden attribute alone; IsSystem the system
// attribute alone (IsHidden is either).
func (e *Entry) IsHiddenAttr() bool { return e.Attr&AttrHidden != 0 }
func (e *Entry) IsSystem() bool     { return e.Attr&AttrSystem != 0 }

// Provider lists directories.
type Provider interface {
	// List streams the entries of dir to out in batches. out must not retain
	// the slice. List stops early with ctx.Err() when ctx is cancelled.
	List(ctx context.Context, dir string, out func([]Entry)) error
	// Stat returns the entry name in dir, built like List builds entries.
	Stat(dir, name string) (Entry, error)
}

// Opener is implemented by providers that can read files.
type Opener interface {
	// Open opens the file path for reading.
	Open(path string) (io.ReadCloser, error)
}

// RangeReader is implemented by providers that read files in parts, each on
// its own.
type RangeReader interface {
	// ReadRange returns the bytes of the file path from off, n at most: fewer
	// at its end and if n is more than the provider reads at once. It may block.
	ReadRange(path string, off int64, n int) (FileRange, error)
}

// FileRange is a part of a file, with what tells one version of the file
// from another.
type FileRange struct {
	Data    []byte
	Size    int64 // of the whole file
	ModTime int64 // unix nanoseconds

	// Only from ReadZone: where the file really lies, and what tells it from
	// all others even after it was moved; "" if that is not known.
	Place, ID string
}

// ZoneReader is implemented by providers that read the mark of a downloaded
// file (its stream Zone.Identifier on Windows).
type ZoneReader interface {
	// ReadZone returns the mark of the file path as Data, nil if it has none,
	// with Place and ID of the same file, also if only the mark cannot be read.
	// It may block.
	ReadZone(path string) (FileRange, error)
}

// Changes is a batch of changed entry names in a watched directory. A name
// may have been created, modified, renamed or removed; the receiver finds
// out with Stat. Overflow means changes were lost and the directory must be
// read again.
type Changes struct {
	Names    []string
	Overflow bool
}

// Watcher is implemented by providers that can report changes.
type Watcher interface {
	// Watch reports debounced changes in dir (not recursive) to out until
	// ctx is cancelled. It returns an error if dir cannot be watched.
	Watch(ctx context.Context, dir string, out func(Changes)) error
}

// SubdirProber is implemented by providers that can tell cheaply whether a
// folder has subfolders (for the expanders of the folder tree).
type SubdirProber interface {
	// HasSubdirs reports whether dir contains a folder. It may give up
	// after reading many entries and then answers true.
	HasSubdirs(ctx context.Context, dir string) (bool, error)
}

// Writer is implemented by providers that can change the file system. All
// paths are absolute. The job queue builds every file operation from these
// steps.
type Writer interface {
	// Mkdir creates one folder; it fails if path exists.
	Mkdir(path string) error
	// Rename moves from to to on the same volume. It fails if to exists,
	// unless both name the same entry (a change of case only).
	Rename(from, to string) error
	// RenameReplace moves the file or file link from to to on the same
	// volume, replacing to in one step if it is a file (read-only ones
	// too), so that a failed move never loses to.
	RenameReplace(from, to string) error
	// Remove deletes a file, a link or an empty folder, read-only ones too.
	Remove(path string) error
	// Flush writes the content of the file at path to the disk, so that it
	// survives a power loss (before a move removes the source).
	Flush(path string) error
	// CopyFile copies a file with its times, attributes and alternate data
	// streams; a link to a file is copied as link. dst must not exist unless
	// overwrite is set. progress (may be nil) receives the bytes copied so
	// far and may block to pause the copy. After an error or cancellation
	// no partial dst remains.
	CopyFile(ctx context.Context, src, dst string, overwrite bool, progress func(done, total int64)) error
	// CopyDirLink re-creates the folder link (junction or symlink) src as dst
	// without copying what it points to, on Windows with its times and
	// attributes.
	CopyDirLink(src, dst string) error
	// CopyMeta copies the attributes and times of folder src to dst. Call it
	// after the contents are copied, since they change the folder's times.
	CopyMeta(src, dst string) error
	// Create writes a new file with data; it fails if path exists.
	Create(path string, data []byte) error
	// HardLink gives the file src the further name dst on the same volume;
	// it fails if dst exists.
	HardLink(src, dst string) error
	// Symlink creates the symbolic link dst to target (absolute or relative
	// to the folder of dst, as given); dir makes it a folder link.
	Symlink(target, dst string, dir bool) error
	// Junction creates the junction dst to the absolute local folder
	// target; ErrUnsupported where there are none.
	Junction(target, dst string) error
}

// Package platform hides operating system specifics behind plain functions.
// Each OS provides Drives, DiskFree, Open, Run and UIFont in its own file.
package platform

import (
	"fmt"
	"os/exec"

	"github.com/waringer/DuxNav/internal/i18n"
)

// Start starts the program file with args in folder dir ("": the current
// one) as a plain process, without the shell, and does not wait for it.
// Unlike Run it opens no documents and takes no elevation, but it also
// starts programs the shell opens silently to nothing, such as the app
// execution aliases of Windows (wt.exe). For paths Windows would take for
// another entry see SetStartDirect.
func Start(file string, args []string, dir string) error {
	direct, err := checkStart(file, dir, false)
	if err != nil {
		return err
	}
	if args, err = PassPaths(args); err != nil {
		return err
	}
	if direct {
		return startExact(file, JoinArgs(args), dir)
	}
	cmd := exec.Command(file, args...)
	cmd.Dir = dir
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }() // reap the process
	return nil
}

// ErrDeclined is returned by Run when the user declines the UAC prompt.
var ErrDeclined = i18n.Errorf("the elevation was declined")

// Folder is a folder as RealFolder found it: where it really lies, and what
// tells it from any other that takes its name later.
type Folder struct {
	Path string
	ID   string // HandleID; "" if the file system has none: only Path counts then
}

// ErrNotThere is returned by GrantRead, UserRights, SetUserRights and
// RemoveExact if the path is not where the entry really lies (any more), by
// the first three also if another folder lies there now.
var ErrNotThere = i18n.Errorf("it is behind a link or no longer where it was; nothing was changed")

// ErrNoPlace says that the system cannot tell where an open entry really lies,
// as on some RAM disks. It is never fs.ErrNotExist: the entry is there.
var ErrNoPlace = i18n.Errorf("the system cannot tell where it really lies; nothing was changed")

// ErrOtherEntry says that another entry than the one meant went to the recycle
// bin, because it took its place at the last moment.
var ErrOtherEntry = i18n.Errorf("another entry took its place and is in the recycle bin now")

// DriveType classifies a drive or mount point.
type DriveType uint8

const (
	DriveUnknown DriveType = iota
	DriveFixed
	DriveRemovable
	DriveNetwork
	DriveOptical
	DriveRAM
)

func (t DriveType) String() string { return string(t.name()) }

func (t DriveType) name() i18n.Msg {
	switch t {
	case DriveFixed:
		return "Local Disk"
	case DriveRemovable:
		return "Removable Disk"
	case DriveNetwork:
		return "Network Drive"
	case DriveOptical:
		return "CD Drive"
	case DriveRAM:
		return "RAM Disk"
	}
	return "Drive"
}

// Drive describes a drive (Windows) or mount point (elsewhere).
type Drive struct {
	Root  string // e.g. `C:\` or "/"
	Label string // volume label, may be empty
	Type  DriveType
	Ready bool // media present and readable
	Total uint64
	Free  uint64 // available to the caller
	FS    string // name of the file system, e.g. "NTFS"; empty if unknown

	Remote       string // `\\server\share` of a remembered network drive
	Disconnected bool   // a remembered network drive that is not connected
	Pending      bool   // it has not answered yet; Label is the last known one
}

// DisplayName returns a name like Explorer's "Data 2TB SSD (F:)".
func (d Drive) DisplayName() string {
	name := d.Label
	if name == "" {
		name = i18n.T(d.Type.name())
	}
	if letter := driveLetter(d.Root); letter != "" {
		return fmt.Sprintf("%s (%s)", name, letter)
	}
	return name
}

func driveLetter(root string) string {
	if len(root) >= 2 && root[1] == ':' {
		return root[:2]
	}
	return ""
}

// KnownFolder is a standard user folder such as Desktop or Documents.
type KnownFolder struct {
	ID   string // stable id for settings.json, such as "desktop"; "" for none
	Name i18n.Msg
	Path string
}

// Link is what a shortcut (.lnk) holds (ReadLink).
type Link struct {
	Target string // the file system path it points to, "" for a shell object
	Args   string // its parameters as one command line text
	Dir    string // its working folder, "" for none
	Admin  bool   // "Run as administrator"
}

// VolumeKind tells how much parallel I/O a volume takes well.
type VolumeKind uint8

const (
	VolumeHDD VolumeKind = iota // also the guess for unknown devices
	VolumeSSD
	VolumeNetwork
	VolumeRemovable
)

func (k VolumeKind) String() string {
	switch k {
	case VolumeSSD:
		return "SSD"
	case VolumeNetwork:
		return "network"
	case VolumeRemovable:
		return "removable"
	}
	return "HDD"
}

// Volume identifies the volume a path lies on. Paths on the same volume have
// the same ID; a move between them is a rename.
type Volume struct {
	ID   string
	Kind VolumeKind
}

// IconID identifies a shell icon: the index in the system image list (low 24
// bits) and an overlay such as the shortcut arrow (high 8 bits, 0 for none).
type IconID uint32

// Index is the position in the system image list.
func (id IconID) Index() int { return int(id & 0xFFFFFF) }

// Overlay is the overlay index, 0 for none.
func (id IconID) Overlay() int { return int(id >> 24) }

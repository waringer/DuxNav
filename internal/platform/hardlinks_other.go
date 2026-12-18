//go:build !windows

package platform

import "golang.org/x/sys/unix"

// LinkCount returns the number of hard links of the file at path; a
// symbolic link itself is asked, not its target.
func LinkCount(path string) (uint32, error) {
	var st unix.Stat_t
	if err := unix.Lstat(path, &st); err != nil {
		return 0, err
	}
	return uint32(st.Nlink), nil
}

// HardLinkNames: outside Windows the other names of a file could only be
// found by searching the file system; none for now.
func HardLinkNames(path string, limit int) ([]string, error) { return nil, nil }

// FileID returns the identity of the file at path, the same for all its
// names, and its number of names; a symbolic link itself is asked.
func FileID(path string) (FileIdentity, uint32, error) {
	var st unix.Stat_t
	if err := unix.Lstat(path, &st); err != nil {
		return FileIdentity{}, 0, err
	}
	return FileIdentity{Dev: uint64(st.Dev), Ino: uint64(st.Ino)}, uint32(st.Nlink), nil
}

// Stamp returns the identity, size and last write time of the file at
// path, to notice a change between two reads; a symbolic link itself is
// asked.
func Stamp(path string) (FileStamp, error) {
	var st unix.Stat_t
	if err := unix.Lstat(path, &st); err != nil {
		return FileStamp{}, err
	}
	return FileStamp{
		ID:    FileIdentity{Dev: uint64(st.Dev), Ino: uint64(st.Ino)},
		Size:  st.Size,
		Write: st.Mtim.Nano(),
		Dir:   st.Mode&unix.S_IFMT == unix.S_IFDIR,
	}, nil
}

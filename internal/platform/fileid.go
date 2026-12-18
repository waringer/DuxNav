package platform

// FileIdentity identifies a file on a machine, whatever name it is reached
// by: the volume (serial number, device) and the file's number on it.
type FileIdentity struct {
	Dev, Ino uint64
}

// FileStamp is what Stamp reads of a file: equal stamps mean the file was
// neither written nor replaced in between (Write in units of the system).
type FileStamp struct {
	ID    FileIdentity
	Size  int64
	Write int64
	Dir   bool // a folder
}

// SameEntry reports whether now is still the entry of was: for a folder
// the same one (its contents may have changed), for a file also neither
// written nor resized.
func SameEntry(was, now FileStamp) bool {
	if was.Dir || now.Dir {
		return was.Dir == now.Dir && was.ID == now.ID
	}
	return was == now
}

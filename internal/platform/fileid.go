package platform

// FileIdentity identifies a file on a machine, whatever name it is reached
// by: the volume (serial number, device) and the file's number on it.
type FileIdentity struct {
	Dev, Ino uint64
}

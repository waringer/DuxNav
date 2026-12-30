//go:build windows

package platform

import (
	"encoding/hex"
	"io/fs"
	"runtime"
	"slices"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/i18n"
)

// Types and flags of an ACE (winnt.h).
const (
	aceAllowed     = 0
	aceDenied      = 1
	aceInheritAll  = 0x1 | 0x2 // OBJECT_INHERIT_ACE, CONTAINER_INHERIT_ACE
	aceInheritOnly = 0x8
	aceInherited   = 0x10

	// readExecute is "Read & execute" of the properties of Windows:
	// FILE_GENERIC_READ | FILE_GENERIC_EXECUTE.
	readExecute = 0x1200a9
)

const (
	aclHeaderSize = 8
	aceSIDOffset  = 8 // of allowed and denied ACEs: header and mask before it
)

var (
	errBadRights = i18n.Errorf("invalid access rights")
	errNoDACL    = i18n.Errorf("the folder has no access rights to add to")
)

// CurrentUserSID returns the SID of the account this process runs under.
func CurrentUserSID() (string, error) {
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "", err
	}
	return u.User.Sid.String(), nil
}

// GrantRead gives the account sid the right to read and execute the folder f
// and all that inherits from it. before and after are the account's own
// entries of the folder (not the inherited ones) in a form for
// SetUserRights; they are equal if it had the right already. Entries of other
// accounts stay as they are, so do those that deny. If they differ despite an
// error, the entry may be there.
//
// f must be from RealFolder: GrantRead, UserRights and SetUserRights follow no
// link and touch no other folder that lies there now; the error is ErrNotThere
// then.
//
// Windows writes the entry into everything below that inherits before this
// returns, which may take long.
func GrantRead(f Folder, sid string) (before, after string, err error) {
	s, err := windows.StringToSid(sid)
	if err != nil {
		return "", "", rightsError("grant", f, err)
	}
	h, d, err := openRights(f, windows.WRITE_DAC)
	if err != nil {
		return "", "", rightsError("grant", f, err)
	}
	defer windows.CloseHandle(h)
	own := d.of(s)
	before = encodeACEs(own)
	if slices.ContainsFunc(own, func(a ace) bool {
		return a.kind() == aceAllowed && a.mask()&readExecute == readExecute &&
			a.flags()&(aceInheritAll|aceInheritOnly) == aceInheritAll && a.flags()&0x4 == 0 // NO_PROPAGATE
	}) {
		return before, before, nil
	}
	want := append(own, newACE(aceAllowed, aceInheritAll, readExecute, s))
	err = d.write(h, s, want)
	after = encodeACEs((&dacl{aces: d.with(s, want)}).of(s))
	if now, rerr := readDACL(h); rerr == nil {
		after = encodeACEs(now.of(s)) // as it was before if nothing was written
	}
	return before, after, rightsError("grant", f, err)
}

// UserRights returns the own entries of the account sid of f, in the form of
// GrantRead.
func UserRights(f Folder, sid string) (string, error) {
	s, err := windows.StringToSid(sid)
	if err != nil {
		return "", rightsError("rights", f, err)
	}
	h, d, err := openRights(f, 0)
	if err != nil {
		return "", rightsError("rights", f, err)
	}
	windows.CloseHandle(h)
	return encodeACEs(d.of(s)), nil
}

// SetUserRights makes rights (from GrantRead) the account's own entries of f;
// those of other accounts stay as they are.
func SetUserRights(f Folder, sid, rights string) error {
	s, err := windows.StringToSid(sid)
	if err != nil {
		return rightsError("setrights", f, err)
	}
	want, err := decodeACEs(rights, s)
	if err != nil {
		return rightsError("setrights", f, err)
	}
	h, d, err := openRights(f, windows.WRITE_DAC)
	if err != nil {
		return rightsError("setrights", f, err)
	}
	defer windows.CloseHandle(h)
	return rightsError("setrights", f, d.write(h, s, want))
}

func rightsError(op string, f Folder, err error) error {
	if err == nil {
		return nil
	}
	return &fs.PathError{Op: op, Path: f.Path, Err: err}
}

// ace is an access control entry as it is stored.
type ace []byte

func newACE(kind, flags uint8, mask uint32, sid *windows.SID) ace {
	n := sid.Len()
	a := make(ace, aceSIDOffset+n)
	size := len(a)
	a[0], a[1], a[2], a[3] = kind, flags, byte(size), byte(size>>8)
	for k := range 4 {
		a[4+k] = byte(mask >> (8 * k))
	}
	copy(a[aceSIDOffset:], sidBytes(sid))
	return a
}

func sidBytes(sid *windows.SID) []byte { return unsafe.Slice((*byte)(unsafe.Pointer(sid)), sid.Len()) }

func (a ace) kind() uint8  { return a[0] }
func (a ace) flags() uint8 { return a[1] }
func (a ace) mask() uint32 {
	return uint32(a[4]) | uint32(a[5])<<8 | uint32(a[6])<<16 | uint32(a[7])<<24
}

// ownOf reports whether a is an entry of its own (not inherited) that
// allows or denies sid something.
func (a ace) ownOf(sid *windows.SID) bool {
	return (a.kind() == aceAllowed || a.kind() == aceDenied) && a.flags()&aceInherited == 0 &&
		slices.Equal(a[aceSIDOffset:min(len(a), aceSIDOffset+sid.Len())], sidBytes(sid))
}

// splitACEs cuts b into its entries.
func splitACEs(b []byte) ([]ace, error) {
	var out []ace
	for len(b) > 0 {
		if len(b) < aceSIDOffset {
			return nil, errBadRights
		}
		n := int(b[2]) | int(b[3])<<8
		if n < aceSIDOffset || n > len(b) {
			return nil, errBadRights
		}
		out = append(out, ace(slices.Clone(b[:n])))
		b = b[n:]
	}
	return out, nil
}

func encodeACEs(as []ace) string {
	var b []byte
	for _, a := range as {
		b = append(b, a...)
	}
	return hex.EncodeToString(b)
}

// decodeACEs reads what encodeACEs wrote; only own entries of sid pass.
func decodeACEs(s string, sid *windows.SID) ([]ace, error) {
	b, err := hex.DecodeString(s)
	if err != nil {
		return nil, errBadRights
	}
	as, err := splitACEs(b)
	if err != nil {
		return nil, err
	}
	for _, a := range as {
		if len(a) != aceSIDOffset+sid.Len() || !a.ownOf(sid) {
			return nil, errBadRights
		}
	}
	return as, nil
}

// dacl is the list of access rights of an entry.
type dacl struct {
	rev       byte
	protected bool // does not inherit
	aces      []ace
}

// Variables for tests: rightsOpened runs once the folder is open and checked,
// before its rights are read.
var (
	rightsOpened    = func() {}
	setSecurityInfo = windows.SetSecurityInfo
)

// openRights opens the folder f (openExact), no other that lies there now, and
// reads its rights.
func openRights(f Folder, access uint32) (windows.Handle, *dacl, error) {
	h, err := openExact(f.Path, access|windows.READ_CONTROL)
	if err != nil {
		return 0, nil, err
	}
	if f.ID != "" && HandleID(h) != f.ID {
		windows.CloseHandle(h)
		return 0, nil, ErrNotThere
	}
	rightsOpened()
	d, err := readDACL(h)
	if err != nil {
		windows.CloseHandle(h)
		return 0, nil, err
	}
	return h, d, nil
}

func readDACL(h windows.Handle) (*dacl, error) {
	sd, err := windows.GetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return nil, err
	}
	defer runtime.KeepAlive(sd)
	ctl, _, err := sd.Control()
	if err != nil {
		return nil, err
	}
	acl, _, err := sd.DACL()
	if err != nil {
		return nil, err
	}
	if acl == nil {
		return nil, errNoDACL // everyone may do everything
	}
	d := &dacl{rev: *(*byte)(unsafe.Pointer(acl)), protected: ctl&windows.SE_DACL_PROTECTED != 0}
	for i := range uint32(acl.AceCount) {
		var p *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(acl, i, &p); err != nil {
			return nil, err
		}
		d.aces = append(d.aces, slices.Clone(unsafe.Slice((*byte)(unsafe.Pointer(p)), p.Header.AceSize)))
	}
	return d, nil
}

// of returns the own entries of sid.
func (d *dacl) of(sid *windows.SID) []ace {
	var out []ace
	for _, a := range d.aces {
		if a.ownOf(sid) {
			out = append(out, a)
		}
	}
	return out
}

// with returns the entries of d with want as the own ones of sid. Those
// there already keep their place; a new one that denies goes first, one that
// allows behind the other own entries, as Windows orders them.
func (d *dacl) with(sid *windows.SID, want []ace) []ace {
	want = slices.Clone(want)
	var out []ace
	for _, a := range d.aces {
		if a.ownOf(sid) {
			k := slices.IndexFunc(want, func(w ace) bool { return slices.Equal(w, a) })
			if k < 0 {
				continue
			}
			want = slices.Delete(want, k, k+1)
		}
		out = append(out, a)
	}
	for _, w := range want {
		at := 0
		if w.kind() == aceAllowed {
			if at = slices.IndexFunc(out, func(a ace) bool { return a.flags()&aceInherited != 0 }); at < 0 {
				at = len(out)
			}
		}
		out = slices.Insert(out, at, w)
	}
	return out
}

// write gives the folder open as h the entries of d with want as the own ones
// of sid, and what inherits from it follows.
func (d *dacl) write(h windows.Handle, sid *windows.SID, want []ace) error {
	aces := d.with(sid, want)
	size := aclHeaderSize
	for _, a := range aces {
		size += len(a)
	}
	if size > 0xffff {
		return i18n.Errorf("too many access rights: %w", errBadRights)
	}
	buf := make([]uint32, (size+3)/4) // aligned
	b := unsafe.Slice((*byte)(unsafe.Pointer(&buf[0])), len(buf)*4)
	b[0] = d.rev
	b[2], b[3] = byte(len(b)), byte(len(b)>>8)
	b[4], b[5] = byte(len(aces)), byte(len(aces)>>8)
	at := aclHeaderSize
	for _, a := range aces {
		at += copy(b[at:], a)
	}
	info := windows.SECURITY_INFORMATION(windows.DACL_SECURITY_INFORMATION | windows.UNPROTECTED_DACL_SECURITY_INFORMATION)
	if d.protected {
		info = windows.DACL_SECURITY_INFORMATION | windows.PROTECTED_DACL_SECURITY_INFORMATION
	}
	return setSecurityInfo(h, windows.SE_FILE_OBJECT, info, nil, nil, (*windows.ACL)(unsafe.Pointer(&buf[0])), nil)
}

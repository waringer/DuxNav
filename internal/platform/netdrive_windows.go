//go:build windows

package platform

import (
	"errors"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	mpr                              = windows.NewLazySystemDLL("mpr.dll")
	procWNetOpenEnumW                = mpr.NewProc("WNetOpenEnumW")
	procWNetEnumResourceW            = mpr.NewProc("WNetEnumResourceW")
	procWNetCloseEnum                = mpr.NewProc("WNetCloseEnum")
	procWNetGetConnectionW           = mpr.NewProc("WNetGetConnectionW")
	procWNetRestoreSingleConnectionW = mpr.NewProc("WNetRestoreSingleConnectionW")
	procWNetGetLastErrorW            = mpr.NewProc("WNetGetLastErrorW")
)

const (
	resourceRemembered     = 3    // RESOURCE_REMEMBERED
	resourcetypeDisk       = 1    // RESOURCETYPE_DISK
	errorConnectionUnavail = 1201 // ERROR_CONNECTION_UNAVAIL
	errorExtendedError     = 1208 // ERROR_EXTENDED_ERROR
	errorNotAuthenticated  = 1244 // ERROR_NOT_AUTHENTICATED
)

// netResource is NETRESOURCEW.
type netResource struct {
	scope, typ, displayType, usage uint32
	localName, remoteName          *uint16
	comment, provider              *uint16
}

// rememberedDrives lists the persistent network drive connections of the
// user. It reads the profile only and does not touch the network.
func rememberedDrives() []remembered {
	var h windows.Handle
	r, _, _ := procWNetOpenEnumW.Call(resourceRemembered, resourcetypeDisk, 0, 0, uintptr(unsafe.Pointer(&h)))
	if r != 0 {
		return nil
	}
	defer procWNetCloseEnum.Call(uintptr(h))
	var out []remembered
	buf := make([]byte, 16<<10)
	for {
		count := ^uint32(0) // as many as fit
		size := uint32(len(buf))
		r, _, _ := procWNetEnumResourceW.Call(uintptr(h), uintptr(unsafe.Pointer(&count)),
			uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
		switch windows.Errno(r) {
		case 0:
		case windows.ERROR_MORE_DATA: // one entry is larger than buf
			buf = make([]byte, size)
			continue
		default: // ERROR_NO_MORE_ITEMS or a failure
			return out
		}
		for _, nr := range unsafe.Slice((*netResource)(unsafe.Pointer(&buf[0])), count) {
			local := windows.UTF16PtrToString(nr.localName)
			if len(local) == 2 && local[1] == ':' {
				out = append(out, remembered{Letter: local, Remote: windows.UTF16PtrToString(nr.remoteName)})
			}
		}
	}
}

func osConnUnavailable(letter string) (string, bool) {
	p, err := windows.UTF16PtrFromString(letter)
	if err != nil {
		return "", false
	}
	var remote [1024]uint16
	n := uint32(len(remote))
	r, _, _ := procWNetGetConnectionW.Call(uintptr(unsafe.Pointer(p)),
		uintptr(unsafe.Pointer(&remote[0])), uintptr(unsafe.Pointer(&n)))
	if r != errorConnectionUnavail {
		return "", false
	}
	return windows.UTF16ToString(remote[:]), true
}

func osRestoreConn(letter string) error {
	p, err := windows.UTF16PtrFromString(letter)
	if err != nil {
		return err
	}
	r, _, _ := procWNetRestoreSingleConnectionW.Call(0, uintptr(unsafe.Pointer(p)), 0) // fUseUI FALSE
	switch r {
	case 0:
		return nil
	case errorExtendedError:
		return lastNetError()
	}
	return windows.Errno(r)
}

// netError is the extended error of a network provider.
type netError struct {
	code uint32
	text string
}

func (e *netError) Error() string { return e.text }

func lastNetError() error {
	var code uint32
	var text, provider [256]uint16
	r, _, _ := procWNetGetLastErrorW.Call(uintptr(unsafe.Pointer(&code)),
		uintptr(unsafe.Pointer(&text[0])), uintptr(len(text)),
		uintptr(unsafe.Pointer(&provider[0])), uintptr(len(provider)))
	if r != 0 {
		return windows.Errno(errorExtendedError)
	}
	s := strings.TrimSpace(windows.UTF16ToString(text[:]))
	if s == "" {
		return windows.Errno(code)
	}
	return &netError{code: code, text: s}
}

func osNeedsSignIn(err error) bool {
	var code uint32
	var errno windows.Errno
	var ne *netError
	switch {
	case errors.As(err, &errno):
		code = uint32(errno)
	case errors.As(err, &ne):
		code = ne.code
	default:
		return false
	}
	switch code {
	case uint32(windows.ERROR_LOGON_FAILURE), uint32(windows.ERROR_INVALID_PASSWORD),
		uint32(windows.ERROR_ACCESS_DENIED), uint32(windows.ERROR_CANCELLED),
		uint32(windows.ERROR_SESSION_CREDENTIAL_CONFLICT), errorNotAuthenticated:
		return true
	}
	return false
}

// osIsNetErr reports the errors of an unreachable server or share.
func osIsNetErr(err error) bool {
	var errno windows.Errno
	var ne *netError
	var code uint32
	switch {
	case errors.As(err, &errno):
		code = uint32(errno)
	case errors.As(err, &ne):
		code = ne.code
	default:
		return false
	}
	switch code {
	case uint32(windows.ERROR_BAD_NETPATH), uint32(windows.ERROR_UNEXP_NET_ERR),
		uint32(windows.ERROR_NETNAME_DELETED), uint32(windows.ERROR_BAD_NET_NAME),
		uint32(windows.ERROR_SEM_TIMEOUT), errorConnectionUnavail,
		uint32(windows.ERROR_NO_NETWORK), uint32(windows.ERROR_NETWORK_UNREACHABLE),
		uint32(windows.ERROR_HOST_UNREACHABLE):
		return true
	}
	return false
}

var procSHGetStockIconInfo = shell32.NewProc("SHGetStockIconInfo")

// shStockIconInfo is SHSTOCKICONINFO.
type shStockIconInfo struct {
	size      uint32
	hIcon     uintptr
	sysImage  int32
	iconIndex int32
	path      [windows.MAX_PATH]uint16
}

// StockIconIndex returns the index of the stock icon id (SIID_…) in the
// system image list.
func StockIconIndex(id int) (IconID, error) {
	var info shStockIconInfo
	info.size = uint32(unsafe.Sizeof(info))
	const shgsiSysIconIndex = 0x4000 // SHGSI_SYSICONINDEX
	hr, _, _ := procSHGetStockIconInfo.Call(uintptr(id), shgsiSysIconIndex, uintptr(unsafe.Pointer(&info)))
	if hr != 0 {
		return 0, windows.Errno(hr)
	}
	return IconID(uint32(info.sysImage)), nil
}

const (
	resourceGlobalnet      = 2 // RESOURCE_GLOBALNET
	resourceusageContainer = 2 // RESOURCEUSAGE_CONTAINER
)

// providerShares lists the disk shares of server through the network
// providers (WNetOpenEnum), as Explorer does: \\wsl.localhost and \\wsl$
// belong to the Plan 9 provider (P9NP), which SMB does not know.
func providerShares(server string) ([]string, error) {
	remote, err := windows.UTF16PtrFromString(`\\` + server)
	if err != nil {
		return nil, err
	}
	nr := netResource{scope: resourceGlobalnet, typ: resourcetypeDisk, usage: resourceusageContainer, remoteName: remote}
	var h windows.Handle
	if r, _, _ := procWNetOpenEnumW.Call(resourceGlobalnet, resourcetypeDisk, 0,
		uintptr(unsafe.Pointer(&nr)), uintptr(unsafe.Pointer(&h))); r != 0 {
		return nil, windows.Errno(r)
	}
	defer procWNetCloseEnum.Call(uintptr(h))
	var out []string
	buf := make([]byte, 16<<10)
	for {
		count := ^uint32(0) // as many as fit
		size := uint32(len(buf))
		r, _, _ := procWNetEnumResourceW.Call(uintptr(h), uintptr(unsafe.Pointer(&count)),
			uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
		switch windows.Errno(r) {
		case 0:
		case windows.ERROR_MORE_DATA: // one entry is larger than buf
			buf = make([]byte, size)
			continue
		case windows.ERROR_NO_MORE_ITEMS:
			return out, nil
		default:
			return nil, windows.Errno(r)
		}
		for _, e := range unsafe.Slice((*netResource)(unsafe.Pointer(&buf[0])), count) {
			if name, ok := shareName(windows.UTF16PtrToString(e.remoteName)); ok {
				out = append(out, name)
			}
		}
	}
}

// shareName is the share of the remote name `\\server\share` of a network
// resource, unless it is hidden (a name ending in "$").
func shareName(remote string) (string, bool) {
	_, name, ok := strings.Cut(strings.TrimPrefix(remote, `\\`), `\`)
	if !ok || name == "" || strings.Contains(name, `\`) || strings.HasSuffix(name, "$") {
		return "", false
	}
	return name, true
}

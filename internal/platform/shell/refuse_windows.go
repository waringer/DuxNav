//go:build windows

package shell

import (
	"slices"
	"sync"
	"syscall"
	"unsafe"

	"github.com/waringer/DuxNav/internal/platform/com"
)

var (
	ole32                     = syscall.NewLazyDLL("ole32.dll")
	procCoRegisterClassObject = ole32.NewProc("CoRegisterClassObject")

	iidIClassFactory = com.GUID{Data1: 1, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
)

const (
	clsctxInproc     = 1
	regclsMultiple   = 1
	eNoInterface     = 0x80004002
	classUnavailable = 0x80040111 // CLASS_E_CLASSNOTAVAILABLE
)

// refusal refuses the classes of extensions in one apartment and notes which
// of them the shell asked for. The shell leaves those extensions out of its
// menus there; other apartments and programs notice nothing. All methods run
// on the thread of the apartment.
type refusal struct {
	asked []string // IDs in the order the shell asked for them
}

// refuser is the class factory of one refused extension.
type refuser struct {
	vtbl *[5]uintptr // must stay the first field: the COM object pointer
	id   string
	of   *refusal
}

var (
	refuserVtbl [5]uintptr
	refuserOnce sync.Once
	refusersMu  sync.Mutex
	refusers    = map[uintptr]*refuser{} // kept for good: COM holds them
)

func refuserOf(this uintptr) *refuser {
	refusersMu.Lock()
	defer refusersMu.Unlock()
	return refusers[this]
}

func initRefuserVtbl() {
	one := syscall.NewCallback(func(uintptr) uintptr { return 1 })
	refuserVtbl = [5]uintptr{
		syscall.NewCallback(func(this, riid, out uintptr) uintptr {
			iid := (*com.GUID)(comPtr(riid))
			if *iid != com.IIDIUnknown && *iid != iidIClassFactory {
				*(*uintptr)(comPtr(out)) = 0
				return eNoInterface
			}
			*(*uintptr)(comPtr(out)) = this
			return 0
		}),
		one, // AddRef
		one, // Release
		syscall.NewCallback(func(this, outer, riid, out uintptr) uintptr { // CreateInstance
			if r := refuserOf(this); r != nil && !slices.Contains(r.of.asked, r.id) {
				r.of.asked = append(r.of.asked, r.id)
			}
			*(*uintptr)(comPtr(out)) = 0
			return classUnavailable
		}),
		syscall.NewCallback(func(this, lock uintptr) uintptr { return 0 }), // LockServer
	}
}

// refuse refuses the class id from now on.
func (r *refusal) refuse(id string) error {
	g, err := guidOf(id)
	if err != nil {
		return err
	}
	refuserOnce.Do(initRefuserVtbl)
	f := &refuser{vtbl: &refuserVtbl, id: id, of: r}
	p := uintptr(unsafe.Pointer(f))
	refusersMu.Lock()
	refusers[p] = f
	refusersMu.Unlock()
	var cookie uint32 // never revoked: ends with the apartment
	hr, _, _ := procCoRegisterClassObject.Call(uintptr(unsafe.Pointer(&g)), p, clsctxInproc, regclsMultiple, uintptr(unsafe.Pointer(&cookie)))
	return com.Check("CoRegisterClassObject", hr)
}

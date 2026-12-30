//go:build windows

package platform

import (
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procLocaleNameToLCID = windows.NewLazySystemDLL("kernel32.dll").NewProc("LocaleNameToLCID")

// errorTextKey is a text of errorTexts.
type errorTextKey struct {
	code uint32
	tag  string
}

// errorTexts keeps the results of ErrorText: lists of errors ask for them in
// every frame.
var errorTexts sync.Map // errorTextKey → string

// ErrorText returns what Windows says about the system error code in the
// language tag ("de"), or that of the system if Windows lacks it. It is ""
// if there is no such text.
func ErrorText(code uint32, tag string) string {
	k := errorTextKey{code, tag}
	if s, ok := errorTexts.Load(k); ok {
		return s.(string)
	}
	s := ""
	for l := tag; s == "" && l != ""; l = parentTag(l) {
		if id := languageID(l); id != 0 {
			s = systemMessage(code, id)
		}
	}
	if s == "" {
		s = systemMessage(code, 0) // the languages of the user, then of the system
	}
	errorTexts.Store(k, s)
	return s
}

// parentTag is tag without its last part, "" if it has only one: Windows has
// texts for de-DE only, not for de-AT.
func parentTag(tag string) string {
	i := strings.LastIndexByte(tag, '-')
	return tag[:max(i, 0)]
}

// languageID returns the LANGID of a language tag, for a language without a
// region that of its main one (de is de-DE). It is 0 if Windows has no number
// for it.
func languageID(tag string) uint32 {
	name, err := windows.UTF16PtrFromString(tag)
	if err != nil || tag == "" {
		return 0
	}
	id, _, _ := procLocaleNameToLCID.Call(uintptr(unsafe.Pointer(name)), 0)
	const unspecified = 0x1000 // LOCALE_CUSTOM_UNSPECIFIED: known by name only
	if id&0xFFFF == unspecified {
		return 0
	}
	return uint32(id & 0xFFFF)
}

func systemMessage(code, lang uint32) string {
	const flags = windows.FORMAT_MESSAGE_FROM_SYSTEM | windows.FORMAT_MESSAGE_IGNORE_INSERTS
	var buf [2048]uint16
	n, err := windows.FormatMessage(flags, 0, code, lang, buf[:], nil)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(windows.UTF16ToString(buf[:n]))
}

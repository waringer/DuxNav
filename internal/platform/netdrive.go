package platform

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/vfs"
)

// remembered is a persistent network connection of the user (Windows:
// HKCU\Network), connected or not.
type remembered struct {
	Letter string // "M:"
	Remote string // `\\server\share`
}

// TypeName is the text of the Type column in This PC, like Explorer's.
func (d Drive) TypeName() i18n.Msg {
	if d.Disconnected {
		return "Disconnected Network Drive"
	}
	if d.Pending {
		return "Not responding"
	}
	return d.Type.name()
}

// mergeRemembered adds the remembered network drives that drives lacks as
// disconnected drives and marks remembered drives that are present but not
// ready as disconnected, unless they have not answered yet. The result is sorted by root.
func mergeRemembered(drives []Drive, rem []remembered) []Drive {
	for _, r := range rem {
		letter := strings.ToUpper(r.Letter)
		found := false
		for j := range drives {
			d := &drives[j]
			if !strings.EqualFold(driveLetter(d.Root), letter) {
				continue
			}
			found = true
			d.Remote = r.Remote
			if !d.Ready && d.Type == DriveNetwork {
				d.Disconnected = !d.Pending
				if d.Label == "" {
					d.Label = remoteLabel(r.Remote)
				}
			}
		}
		if !found {
			drives = append(drives, Drive{Root: letter + `\`, Label: remoteLabel(r.Remote),
				Type: DriveNetwork, Remote: r.Remote, Disconnected: true})
		}
	}
	sort.SliceStable(drives, func(i, j int) bool { return drives[i].Root < drives[j].Root })
	return drives
}

// remoteLabel names a remote folder like Explorer: `\\10.21.3.1\Public`
// becomes `Public (\\10.21.3.1)`.
func remoteLabel(remote string) string {
	r := strings.TrimRight(remote, `\`)
	i := strings.LastIndexByte(r, '\\')
	if i <= 1 || i == len(r)-1 {
		return remote
	}
	return fmt.Sprintf("%s (%s)", r[i+1:], r[:i])
}

// ReconnectError tells that a remembered network drive could not be
// connected. It deliberately does not unwrap to Err: "the network path was
// not found" would otherwise read as a missing folder.
type ReconnectError struct {
	Drive  string // "M:"
	Remote string // `\\server\share`, may be empty
	Err    error
}

func (e *ReconnectError) Error() string { return e.text().Error() }

// ErrText is the text of e in the language of the interface.
func (e *ReconnectError) ErrText() string { return i18n.ErrText(e.text()) }

// text is e as an error of i18n.
func (e *ReconnectError) text() error {
	signIn := needsSignIn(e.Err)
	switch {
	case signIn && e.Remote != "":
		return i18n.Errorf("Could not reconnect %s (%s): %v. Sign-in needed: connect the drive once in Explorer and save the password.", e.Drive, e.Remote, e.Err)
	case signIn:
		return i18n.Errorf("Could not reconnect %s: %v. Sign-in needed: connect the drive once in Explorer and save the password.", e.Drive, e.Err)
	case e.Remote != "":
		return i18n.Errorf("Could not reconnect %s (%s): %v", e.Drive, e.Remote, e.Err)
	}
	return i18n.Errorf("Could not reconnect %s: %v", e.Drive, e.Err)
}

// The OS hooks of Reconnect; variables so tests can fake them.
var (
	// connUnavailable reports whether letter ("M:") is a remembered network
	// drive that is not connected, and its remote name.
	connUnavailable = osConnUnavailable
	// restoreConn connects the remembered drive letter without any UI.
	restoreConn = osRestoreConn
	// needsSignIn reports whether a restore error asks for credentials.
	needsSignIn = osNeedsSignIn
	// isNetErr reports whether an OS error means "network not reachable".
	isNetErr = osIsNetErr
)

// restoreCall is a running or recently finished restore of one letter.
type restoreCall struct {
	done chan struct{}
	err  error
	end  time.Time // when it finished
}

// restoreGrace is how long after a successful restore other callers of the
// letter are told to retry: their open may have failed just before.
const restoreGrace = 2 * time.Second

var (
	restoreMu sync.Mutex
	restores  = map[string]*restoreCall{}
)

// Reconnect connects the remembered network drive of path (`M:\…`) if it is
// not connected, silently with the saved credentials, like Explorer does
// when the drive is opened. tried reports whether a connection was made or
// attempted, now or just before by a concurrent caller; then the caller
// should retry. Paths without a drive letter are never tried. Concurrent
// calls for one letter restore once. Reconnect blocks while connecting:
// call it off the UI goroutine.
func Reconnect(path string) (tried bool, err error) {
	letter := strings.ToUpper(driveLetter(path))
	if letter == "" {
		return false, nil
	}
	restoreMu.Lock()
	if c := restores[letter]; c != nil {
		restoreMu.Unlock()
		<-c.done
		if c.err != nil || time.Since(c.end) < restoreGrace {
			return true, c.err
		}
		restoreMu.Lock()
		if restores[letter] == c {
			delete(restores, letter)
		}
	}
	remote, unavailable := connUnavailable(letter)
	if !unavailable {
		restoreMu.Unlock()
		return false, nil
	}
	c := &restoreCall{done: make(chan struct{})}
	restores[letter] = c
	restoreMu.Unlock()

	if err := restoreConn(letter); err != nil {
		c.err = &ReconnectError{Drive: letter, Remote: remote, Err: err}
	}
	c.end = time.Now()
	restoreMu.Lock()
	if c.err != nil {
		delete(restores, letter) // the next open tries again
	}
	restoreMu.Unlock()
	close(c.done)
	if c.err == nil && !SetDriveOffline(letter, false) {
		notifyDriveChange() // connected now, marked or not
	}
	return true, c.err
}

// The drive letters DuxNav found disconnected: remembered drives Windows did
// not connect, and network drives whose folders failed to open with a
// network error. Windows itself keeps reporting the latter as connected.
var (
	offlineMu sync.Mutex
	offline   = map[string]bool{}
	onChange  atomic.Pointer[func()]
)

// SetOnDriveChange sets f to be called, from any goroutine, when a drive
// was found disconnected or connected again, or answered after it was
// returned as Pending.
func SetOnDriveChange(f func()) { onChange.Store(&f) }

func notifyDriveChange() {
	if f := onChange.Load(); f != nil && *f != nil {
		(*f)()
	}
}

// offlineKey is the key of the location whose mark path concerns: the drive
// letter ("M:"), the share (`\\server\share`) or the server (`\\server`) in
// lower case. "" for other paths.
func offlineKey(path string) string {
	if letter := driveLetter(path); letter != "" {
		return strings.ToUpper(letter)
	}
	server, share, ok := vfs.SplitUNC(path)
	if !ok {
		return ""
	}
	key := `\\` + strings.ToLower(server)
	if share != "" {
		key += `\` + strings.ToLower(share)
	}
	return key
}

// SetDriveOffline marks the drive (`M:\…`), share (`\\server\share\…`) or
// server (`\\server`) of path as disconnected or connected and reports
// whether that changed; a change is notified. A share connected again also
// clears the mark of its server.
func SetDriveOffline(path string, off bool) bool {
	key := offlineKey(path)
	if key == "" {
		return false
	}
	offlineMu.Lock()
	changed := offline[key] != off
	if off {
		offline[key] = true
	} else {
		delete(offline, key)
		if server, share, ok := vfs.SplitUNC(path); ok && share != "" {
			skey := `\\` + strings.ToLower(server)
			changed = changed || offline[skey]
			delete(offline, skey)
		}
	}
	offlineMu.Unlock()
	if changed {
		notifyDriveChange()
	}
	return changed
}

// DriveDisconnected reports whether path is a drive root (`M:\` or `M:`)
// marked as disconnected. It only reads memory: fine on the UI goroutine.
func DriveDisconnected(path string) bool {
	if len(path) != 2 && (len(path) != 3 || path[2] != '\\') {
		return false
	}
	return driveOffline(path)
}

// RemoteDisconnected reports whether path is a server (`\\server`) or share
// (`\\server\share`) marked as disconnected. Memory only, like
// DriveDisconnected.
func RemoteDisconnected(path string) bool {
	key := offlineKey(path)
	if !strings.HasPrefix(key, `\\`) || !strings.EqualFold(strings.TrimRight(path, `\`), key) {
		return false
	}
	offlineMu.Lock()
	defer offlineMu.Unlock()
	return offline[key]
}

// driveOffline reports whether the drive of path is marked disconnected.
func driveOffline(path string) bool {
	letter := strings.ToUpper(driveLetter(path))
	offlineMu.Lock()
	defer offlineMu.Unlock()
	return letter != "" && offline[letter]
}

// markOffline applies the marks to drives: a marked network drive is
// disconnected, and the remembered drives that are disconnected are marked.
func markOffline(drives []Drive) []Drive {
	for i := range drives {
		d := &drives[i]
		switch {
		case d.Disconnected:
			SetDriveOffline(d.Root, true)
		case d.Type == DriveNetwork && driveOffline(d.Root):
			d.Disconnected, d.Ready, d.Total, d.Free = true, false, 0, 0
			if d.Label == "" && d.Remote != "" {
				d.Label = remoteLabel(d.Remote)
			}
		}
	}
	return drives
}

// IsNetworkError reports whether err tells that a network drive or server
// cannot be reached (the drive is disconnected), not that a folder is gone.
func IsNetworkError(err error) bool {
	var re *ReconnectError
	return errors.As(err, &re) || isNetErr(err)
}

// Stock icons of the shell (SIID_…).
const (
	SIIDDriveFixed       = 8  // a fixed drive
	SIIDDriveNetDisabled = 10 // a disconnected network drive
	SIIDServer           = 15 // a server in the network
)

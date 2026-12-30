package i18n

// The texts of errors that Go makes. genpo takes them from this file only,
// the rest of the package has no texts of the interface.

// pathOps are the operations of a *fs.PathError. The texts show the path and
// the reason. Others, such as names of functions of Windows, stay.
var pathOps = map[string]Msg{
	"chattr":         "chattr %s: %s",
	"chmod":          "chmod %s: %s",
	"chtimes":        "chtimes %s: %s",
	"close":          "close %s: %s",
	"create":         "create %s: %s",
	"flush":          "flush %s: %s",
	"grant":          "grant %s: %s",
	"inheritacl":     "inheritacl %s: %s",
	"link":           "link %s: %s",
	"lstat":          "lstat %s: %s",
	"mkdir":          "mkdir %s: %s",
	"open":           "open %s: %s",
	"pass":           "pass %s: %s",
	"read":           "read %s: %s",
	"read rights of": "read rights of %s: %s",
	"readdir":        "readdir %s: %s",
	"readlink":       "readlink %s: %s",
	"recycle":        "recycle %s: %s",
	"remove":         "remove %s: %s",
	"rights":         "rights %s: %s",
	"seek":           "seek %s: %s",
	"setrights":      "setrights %s: %s",
	"settime":        "settime %s: %s",
	"start":          "start %s: %s",
	"start in":       "start in %s: %s",
	"stat":           "stat %s: %s",
	"sync":           "sync %s: %s",
	"truncate":       "truncate %s: %s",
	"watch":          "watch %s: %s",
	"write":          "write %s: %s",
}

// linkOps are the operations of an *os.LinkError. The texts show the old
// path or the target of the link, the new path and the reason.
var linkOps = map[string]Msg{
	"copy":     "copy %s %s: %s",
	"junction": "junction %s %s: %s",
	"link":     "link %s %s: %s",
	"rename":   "rename %s %s: %s",
	"symlink":  "symlink %s %s: %s",
}

// knownErrors are the texts of common errors of Go.
var knownErrors = map[Msg]bool{
	"context canceled":          true, // context.Canceled
	"context deadline exceeded": true, // context.DeadlineExceeded
	"EOF":                       true, // io.EOF
	"file already closed":       true, // fs.ErrClosed
	"file already exists":       true, // fs.ErrExist
	"file does not exist":       true, // fs.ErrNotExist
	"i/o timeout":               true, // os.ErrDeadlineExceeded
	"invalid argument":          true, // fs.ErrInvalid
	"permission denied":         true, // fs.ErrPermission
	"unexpected EOF":            true, // io.ErrUnexpectedEOF
	"unsupported operation":     true, // errors.ErrUnsupported
}

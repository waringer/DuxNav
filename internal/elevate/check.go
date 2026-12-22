package elevate

import (
	"fmt"
	"runtime"
	"slices"
	"strings"
)

// windowsPaths: paths are Windows paths (the helper exists only there; the
// other systems check Unix paths so that the package can be tested).
var windowsPaths = runtime.GOOS == "windows"

// checkRequest refuses r unless it runs under a lease (dirs not nil) and
// every path it touches has an allowed form and lies in the folders of the
// lease, by its name and in fact: a junction or link must not lead out of
// them. A link itself belongs to the job wherever it leads; only calls that
// go through it are refused. The targets of links are not touched, only
// written into the link, so they are not checked; nor is where SameFile
// follows a link to, since only yes or no comes back.
func checkRequest(r request, dirs *folders, final resolver) error {
	if dirs == nil {
		return ErrNotLeased
	}
	// entries are touched themselves, through are opened: a link there is
	// followed.
	var entries, through []string
	switch r.Op {
	case opStat:
		if !plainName(r.Path2) {
			return fmt.Errorf(`%w: "%s"`, ErrDevicePath, r.Path2)
		}
		p := r.Path
		if r.Path2 != "" {
			p = strings.TrimRight(p, `\/`) + sepOf() + r.Path2
		}
		if n, ok := normalize(p); ok && above(n, dirs.roots) {
			return nil // whether the folders above exist is no secret
		}
		entries = []string{p}
	case opRemove, opMkdir:
		entries = []string{r.Path}
	case opRename, opRenameReplace, opCopyDirLink, opCopyMeta, opHardLink, opSameFile:
		entries = []string{r.Path, r.Path2}
	case opSymlink, opJunction:
		entries = []string{r.Path2} // Path is the target
	case opRecycle:
		entries = r.Paths
	case opCopyFile: // copies a link as a link, but writes through one
		entries, through = []string{r.Path}, []string{r.Path2}
	case opList, opFlush, opCreate, opInheritACL:
		through = []string{r.Path}
	case opCreateWithACL:
		through = []string{r.Path, r.Path2}
	case opLink:
		through = []string{r.Path} // Path2 is the target
	default:
		return nil // handle answers ErrUnsupported
	}
	for i, p := range slices.Concat(entries, through) {
		n, ok := normalize(p)
		if !ok {
			return fmt.Errorf(`%w: "%s"`, ErrDevicePath, p)
		}
		if !inRoots(n, dirs.roots) {
			return fmt.Errorf(`%w: "%s"`, ErrOutsideJob, p)
		}
		real, err := final.real(n, i >= len(entries))
		if err != nil {
			return err
		}
		if !inRoots(real, dirs.real) {
			return fmt.Errorf("%w: %s leads to %s", ErrOutsideJob, p, real)
		}
	}
	return nil
}

// above reports whether one of roots lies below the normalized path p.
func above(p string, roots []string) bool {
	return slices.ContainsFunc(roots, func(r string) bool {
		n, _ := normalize(r)
		return inRoots(n, []string{p})
	})
}

// validRoots checks the roots of a lease: at least one, each of an allowed
// form.
func validRoots(roots []string) error {
	if len(roots) == 0 {
		return fmt.Errorf("%w: no folders", ErrOutsideJob)
	}
	for _, r := range roots {
		if _, ok := normalize(r); !ok {
			return fmt.Errorf(`%w: "%s"`, ErrDevicePath, r)
		}
	}
	return nil
}

// inRoots reports whether the normalized path p is one of roots or lies
// below one.
func inRoots(p string, roots []string) bool {
	sep := sepOf()
	for _, r := range roots {
		r, _ = normalize(r) // checked by validRoots
		switch {
		case samePath(p, r):
			return true
		case strings.HasSuffix(r, sep): // a drive root "C:\"
			if len(p) > len(r) && samePath(p[:len(r)], r) {
				return true
			}
		case len(p) > len(r) && p[len(r):len(r)+1] == sep && samePath(p[:len(r)], r):
			return true
		}
	}
	return false
}

func sepOf() string {
	if windowsPaths {
		return `\`
	}
	return "/"
}

func samePath(a, b string) bool {
	if windowsPaths {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// plainName reports whether name (the second argument of Stat) is a single
// name, not a path; "" is the folder itself.
func plainName(name string) bool {
	return !strings.ContainsAny(name, `\/`) && (name == "" || !dotsOnly(name))
}

// dotsOnly reports whether s consists of dots only (".", "..", "..."):
// Windows takes such names as the folder itself or its parent.
func dotsOnly(s string) bool {
	return s != "" && strings.Trim(s, ".") == ""
}

// normalize returns p in the form the roots are compared in, and false if
// p has a form the helper does not accept. On Windows the accepted forms
// are `C:\…`, `\\server\share\…`, `\\?\C:\…` and `\\?\UNC\server\share\…`;
// the result has no `\\?\` prefix, backslashes only and no trailing
// separator except after a drive. Elements of dots only are refused, so are
// those with a colon (streams of a file) and NUL characters. Names that end
// with a dot or a space pass: the calls of the file system name them exactly
// and those of the shell refuse them (winpath).
func normalize(p string) (string, bool) {
	if strings.ContainsRune(p, 0) {
		return "", false
	}
	if !windowsPaths {
		if !strings.HasPrefix(p, "/") {
			return "", false
		}
		for _, e := range strings.Split(p, "/")[1:] {
			if dotsOnly(e) {
				return "", false
			}
		}
		if len(p) > 1 {
			p = strings.TrimRight(p, "/")
		}
		return p, true
	}
	p = strings.ReplaceAll(p, "/", `\`)
	switch {
	case hasPrefixFold(p, `\\?\UNC\`):
		p = `\\` + p[len(`\\?\UNC\`):]
	case strings.HasPrefix(p, `\\?\`):
		p = p[len(`\\?\`):]
		if !isDrive(p) {
			return "", false // \\?\GLOBALROOT, \\?\Volume{…}, …
		}
	}
	var rest string
	switch {
	case isDrive(p):
		rest = p[3:]
	case strings.HasPrefix(p, `\\`):
		parts := strings.SplitN(p[2:], `\`, 3)
		if len(parts) < 2 || parts[0] == "" || parts[1] == "" || parts[0] == "." || parts[0] == "?" {
			return "", false // \\.\device, \\?\…, a server without a share
		}
		if strings.ContainsAny(parts[0]+parts[1], ":") || dotsOnly(parts[1]) {
			return "", false
		}
		if len(parts) == 3 {
			rest = parts[2]
		}
	default:
		return "", false // relative, `\??\…`, `C:x`
	}
	for _, e := range strings.Split(rest, `\`) {
		if dotsOnly(e) || strings.Contains(e, ":") {
			return "", false
		}
	}
	if !isDrive(p) || len(p) > 3 {
		p = strings.TrimRight(p, `\`)
	}
	return p, true
}

// isDrive reports whether p starts with a drive and its root, "C:\".
func isDrive(p string) bool {
	if len(p) < 3 || p[1] != ':' || p[2] != '\\' {
		return false
	}
	c := p[0] | 0x20
	return 'a' <= c && c <= 'z'
}

func hasPrefixFold(s, prefix string) bool {
	return len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix)
}

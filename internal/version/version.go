// Package version tells the version of DuxNav, the Go version and the
// platform it was built for, from the build info that go build stamps into
// the binary: the Git tag of the build, or "dev" with the commit.
package version

import (
	"regexp"
	"runtime"
	"runtime/debug"
	"strings"
	"time"
)

// Repo is the home of DuxNav.
const Repo = "https://github.com/waringer/DuxNav"

// License is the license of DuxNav.
const License = "BSD 3-Clause License"

// Copyright is the copyright notice of DuxNav (as in LICENSE).
const Copyright = "© 2026 Holger Wolff"

// Tagline says in a few words what DuxNav is.
const Tagline = "Open-source file manager"

// Override, if set (go build -ldflags "-X
// github.com/waringer/DuxNav/internal/version.Override=v1.2.3"), is the
// version instead of the one from the build info.
var Override string

// pseudo matches the end of a pseudo-version (v0.0.0-20261129140312-
// 893a2441b2c3, also after a pre-release or patch base): go build stamps
// one for a commit without a tag.
var pseudo = regexp.MustCompile(`[-.]\d{14}-[0-9a-f]{12}$`)

// Version returns the version of the running binary: its tag, as
// "v0.1.0" or "v0.1.0 (modified)", or "dev (893a244, 2026-11-29 14:03,
// modified)" for a build without a tag, "dev" without any Git data.
func Version() string {
	if Override != "" {
		return Override
	}
	bi, ok := debug.ReadBuildInfo()
	return format(bi, ok, time.Local)
}

// format returns the version for the build info bi (ok false: none) with
// the commit time in loc. It is the same in every language: it goes into
// reports.
//
//i18n:skip a version
func format(bi *debug.BuildInfo, ok bool, loc *time.Location) string {
	if !ok || bi == nil {
		return "dev"
	}
	var rev, at string
	modified := false
	for _, s := range bi.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.time":
			at = s.Value
		case "vcs.modified":
			modified = s.Value == "true"
		}
	}
	v, dirty := strings.CutSuffix(bi.Main.Version, "+dirty")
	modified = modified || dirty
	if v != "" && v != "(devel)" && !pseudo.MatchString(v) {
		if modified {
			v += " (modified)"
		}
		return v
	}
	var parts []string
	if rev != "" {
		parts = append(parts, rev[:min(7, len(rev))])
	}
	if t, err := time.Parse(time.RFC3339, at); err == nil {
		parts = append(parts, t.In(loc).Format("2006-01-02 15:04"))
	}
	if modified {
		parts = append(parts, "modified")
	}
	if len(parts) == 0 {
		return "dev"
	}
	return "dev (" + strings.Join(parts, ", ") + ")"
}

// Platform returns the Go version and the platform of the binary, as
// "go1.27.1, windows/amd64".
func Platform() string { return GoVersion() + ", " + Target() }

// GoVersion returns the Go version the binary was built with, as
// "go1.27.1".
func GoVersion() string { return runtime.Version() }

// Target returns the platform of the binary, as "windows/amd64".
func Target() string { return runtime.GOOS + "/" + runtime.GOARCH } //i18n:skip a name

// Summary returns the name, the version and the platform, one per line,
// as copied from the About dialog.
func Summary() string {
	return "DuxNav " + Version() + "\n" + Platform()
}

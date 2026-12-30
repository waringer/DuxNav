// Package update looks on GitHub for a newer release of DuxNav. Releases
// are tagged Alpha-YYYY-MM-DD.NN or Beta-… (pre-releases) and
// Release-YYYY-MM-DD.NN (see release.yml of the public repository); a
// build without such a version (a dev build) never looks.
package update

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/i18n"
)

// API lists the latest releases of DuxNav, newest first; a variable for
// tests. /releases/latest would leave out pre-releases. 30 so that a
// release behind many pre-releases is still in the list.
var API = "https://api.github.com/repos/waringer/DuxNav/releases?per_page=30"

// Timeout bounds one check.
const Timeout = 15 * time.Second

// maxAnswer is the most the answer of API may have; ten releases take a
// few dozen KB.
const maxAnswer = 1 << 20

// tag matches the tag, and the version, of a release: the kind and the
// date with the number of the day.
var tag = regexp.MustCompile(`^(Alpha|Beta|Release)-(\d{4}-\d{2}-\d{2}\.\d{2})$`)

// IsRelease reports whether v is the version of a release build: only
// those look for updates.
func IsRelease(v string) bool { return parseTag(v) != nil }

// parseTag matches v against the pattern of release tags and also checks
// the date (a real day) and the number of the day (01 or higher); nil if v
// is no release tag.
func parseTag(v string) []string {
	m := tag.FindStringSubmatch(v)
	if m == nil {
		return nil
	}
	day, num, _ := strings.Cut(m[2], ".")
	if _, err := time.Parse("2006-01-02", day); err != nil || num == "00" {
		return nil
	}
	return m
}

// IsPreRelease reports whether v is the version of a pre-release build
// (Alpha-…, Beta-…): those look for pre-releases unless told otherwise.
func IsPreRelease(v string) bool {
	m := parseTag(v)
	return m != nil && m[1] != "Release"
}

// key orders the tags of releases: by date and number, at the same one a
// release after a pre-release. The parts have fixed widths, so keys
// compare as strings. "" for no release tag.
func key(v string) string {
	m := parseTag(v)
	if m == nil {
		return ""
	}
	if m[1] == "Release" {
		return m[2] + "1"
	}
	return m[2] + "0"
}

// FileVersion returns the four numbers of the Windows file version of
// release tag v (Alpha-2026-12-13.01: 2026.12.13.1) and whether it is a
// pre-release; ok is false for no release tag.
func FileVersion(v string) (n [4]uint16, pre, ok bool) {
	m := parseTag(v)
	if m == nil {
		return n, false, false
	}
	// The pattern allows at most 4 digits per part; ParseUint bounds
	// them to 16 bits all the same.
	for i, s := range strings.FieldsFunc(m[2], func(r rune) bool { return r == '-' || r == '.' }) {
		x, err := strconv.ParseUint(s, 10, 16)
		if err != nil {
			return [4]uint16{}, false, false
		}
		n[i] = uint16(x)
	}
	return n, m[1] != "Release", true
}

// Newer reports whether release tag a is newer than b; a tag that is no
// release tag is never newer, every release tag is newer than one.
func Newer(a, b string) bool { return key(a) > key(b) }

// Release is a release of DuxNav on GitHub.
type Release struct {
	Tag    string
	Name   string            // the title, "Alpha-… : …" from CHANGELOG.md
	URL    string            // the page of the release
	Assets map[string]string // download URL by file name
	Pre    bool              // GitHub marks it as a pre-release
}

// release is a release as API lists it.
type release struct {
	Tag    string `json:"tag_name"`
	Name   string `json:"name"`
	URL    string `json:"html_url"`
	Draft  bool   `json:"draft"`
	Pre    bool   `json:"prerelease"`
	Assets []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

// ErrTooLarge is returned for an answer over maxAnswer bytes.
var ErrTooLarge = i18n.Errorf("the answer of GitHub is too large")

// Check asks GitHub for the releases and returns the newest one if it is
// newer than current, the version of the running build (ok false: none
// is, or current is no release). Without preReleases it passes over the
// releases GitHub marks as pre-releases. It may take up to Timeout; ctx
// cancels it.
func Check(ctx context.Context, current string, preReleases bool) (r Release, ok bool, err error) {
	if !IsRelease(current) {
		return Release{}, false, nil
	}
	data, err := getAnswer(ctx, API, "application/vnd.github+json", current)
	if errors.Is(err, errLimit) {
		// The limit is per IP address: behind a company's NAT others use
		// it up. The release feed of github.com does not count towards it.
		r, ok, ferr := checkFeed(ctx, current, preReleases)
		if ferr != nil {
			return Release{}, false, i18n.Errorf("%w; the release feed failed too: %w", err, ferr)
		}
		dlog.Printf("update check: API limit reached, used the release feed")
		return r, ok, nil
	}
	if err != nil {
		return Release{}, false, err
	}
	var list []release
	if err := json.Unmarshal(data, &list); err != nil {
		return Release{}, false, i18n.Errorf("the answer of GitHub cannot be read: %w", err)
	}
	return newest(list, current, preReleases)
}

// newest returns the release of list with the highest tag (Newer) if it
// is higher than current; pre-releases only with preReleases.
func newest(list []release, current string, preReleases bool) (Release, bool, error) {
	var best *release
	for i := range list {
		r := &list[i]
		if r.Draft || !IsRelease(r.Tag) || r.Pre && !preReleases {
			continue
		}
		if best == nil || Newer(r.Tag, best.Tag) {
			best = r
		}
	}
	if best == nil || !Newer(best.Tag, current) {
		return Release{}, false, nil
	}
	out := Release{Tag: best.Tag, Name: best.Name, URL: best.URL, Assets: map[string]string{}, Pre: best.Pre}
	for _, a := range best.Assets {
		out.Assets[a.Name] = a.URL
	}
	return out, true, nil
}

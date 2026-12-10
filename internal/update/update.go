// Package update looks on GitHub for a newer release of DuxNav. Releases
// are tagged Alpha-YYYY-MM-DD.NN (see release.yml of the public
// repository); a build without such a version (a dev build) never looks.
package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"time"
)

// API lists the latest releases of DuxNav, newest first; a variable for
// tests. /releases/latest would leave out pre-releases, which all Alpha
// releases are.
var API = "https://api.github.com/repos/waringer/DuxNav/releases?per_page=10"

// Timeout bounds one check.
const Timeout = 15 * time.Second

// maxAnswer is the most the answer of API may have; ten releases take a
// few dozen KB.
const maxAnswer = 1 << 20

// tag matches the tag, and the version, of a release.
var tag = regexp.MustCompile(`^Alpha-\d{4}-\d{2}-\d{2}\.\d{2}$`)

// IsRelease reports whether v is the version of a release build: only
// those look for updates.
func IsRelease(v string) bool { return tag.MatchString(v) }

// Release is a release of DuxNav on GitHub.
type Release struct {
	Tag    string
	Name   string            // the title, "Alpha-… : …" from CHANGELOG.md
	URL    string            // the page of the release
	Assets map[string]string // download URL by file name
}

// release is a release as API lists it.
type release struct {
	Tag    string `json:"tag_name"`
	Name   string `json:"name"`
	URL    string `json:"html_url"`
	Draft  bool   `json:"draft"`
	Assets []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

// ErrTooLarge is returned for an answer over maxAnswer bytes.
var ErrTooLarge = errors.New("the answer of GitHub is too large")

// Check asks GitHub for the releases and returns the newest one if it is
// newer than current, the version of the running build (ok false: none
// is, or current is no release). It may take up to Timeout; ctx cancels
// it.
func Check(ctx context.Context, current string) (r Release, ok bool, err error) {
	if !IsRelease(current) {
		return Release{}, false, nil
	}
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, API, nil)
	if err != nil {
		return Release{}, false, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "DuxNav/"+current)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return Release{}, false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Release{}, false, fmt.Errorf("GitHub answered %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer+1))
	if err != nil {
		return Release{}, false, err
	}
	if len(data) > maxAnswer {
		return Release{}, false, ErrTooLarge
	}
	var list []release
	if err := json.Unmarshal(data, &list); err != nil {
		return Release{}, false, fmt.Errorf("the answer of GitHub cannot be read: %w", err)
	}
	return newest(list, current)
}

// newest returns the release of list with the highest tag if it is higher
// than current. The tags compare as strings: their parts have fixed
// widths.
func newest(list []release, current string) (Release, bool, error) {
	var best *release
	for i := range list {
		r := &list[i]
		if r.Draft || !IsRelease(r.Tag) {
			continue
		}
		if best == nil || r.Tag > best.Tag {
			best = r
		}
	}
	if best == nil || best.Tag <= current {
		return Release{}, false, nil
	}
	out := Release{Tag: best.Tag, Name: best.Name, URL: best.URL, Assets: map[string]string{}}
	for _, a := range best.Assets {
		out.Assets[a.Name] = a.URL
	}
	return out, true, nil
}

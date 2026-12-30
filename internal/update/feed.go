package update

import (
	"context"
	"encoding/xml"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"

	"github.com/waringer/DuxNav/internal/i18n"
)

// Feed is the Atom feed of the releases on github.com; a variable for
// tests. It does not count towards the limit of API, and it lists the 10
// newest releases, drafts not included.
var Feed = "https://github.com/waringer/DuxNav/releases.atom"

// errLimit is the answer of API when its limit for requests without
// login is used up: 60 an hour per IP address, shared by all computers
// behind it.
var errLimit = i18n.Errorf("GitHub's API limit is reached (shared by all computers behind this IP address)")

// getAnswer GETs u with the headers of a check and returns at most maxAnswer
// bytes; a rate limit answer is errLimit. It may take up to Timeout.
func getAnswer(ctx context.Context, u, accept, current string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", "DuxNav/"+current)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, failed(u, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		if limited(resp) {
			return nil, i18n.Errorf("%w: %s", errLimit, resp.Status)
		}
		return nil, i18n.Errorf("GitHub answered %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer+1))
	if err != nil {
		return nil, failed(u, err)
	}
	if len(data) > maxAnswer {
		return nil, ErrTooLarge
	}
	return data, nil
}

// limited reports whether resp says the rate limit is used up: 429, or
// 403 with no requests left or with the message of GitHub.
func limited(resp *http.Response) bool {
	switch resp.StatusCode {
	case http.StatusTooManyRequests:
		return true
	case http.StatusForbidden:
		if resp.Header.Get("X-RateLimit-Remaining") == "0" {
			return true
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return strings.Contains(strings.ToLower(string(b)), "rate limit exceeded")
	}
	return false
}

// atom is the part of the feed a check reads.
type atom struct {
	Entries []struct {
		Title string `xml:"title"`
		Links []struct {
			Rel  string `xml:"rel,attr"`
			Href string `xml:"href,attr"`
		} `xml:"link"`
	} `xml:"entry"`
}

// checkFeed is Check on the feed. The feed has no flag for pre-releases;
// the newest release that is none comes from latestTag (a tag may have
// been made a release on GitHub after it was published as a pre-release).
// Without it the kind of the tag decides (Alpha-, Beta-), with
// pre-releases only. The download URLs follow from the tag.
func checkFeed(ctx context.Context, current string, preReleases bool) (Release, bool, error) {
	data, err := getAnswer(ctx, Feed, "application/atom+xml", current)
	if err != nil {
		return Release{}, false, err
	}
	var f atom
	if err := xml.Unmarshal(data, &f); err != nil {
		return Release{}, false, i18n.Errorf("the release feed cannot be read: %w", err)
	}
	latest, lerr := latestTag(ctx, current)
	if lerr != nil && !preReleases {
		return Release{}, false, lerr
	}
	var list []release
	listed := false
	for _, e := range f.Entries {
		href := ""
		for _, l := range e.Links {
			if l.Rel == "alternate" || l.Rel == "" {
				href = l.Href
				break
			}
		}
		tag, err := url.PathUnescape(path.Base(href))
		if err != nil || !IsRelease(tag) {
			continue
		}
		if tag == latest {
			listed = true
		} else if !preReleases {
			continue
		}
		list = append(list, feedRelease(tag, e.Title, href, latest))
	}
	if latest != "" && !listed {
		// Older than the entries of the feed (it lists the 10 newest).
		href := strings.TrimSuffix(Feed, ".atom") + "/tag/" + url.PathEscape(latest)
		list = append(list, feedRelease(latest, latest, href, latest))
	}
	return newest(list, current, preReleases)
}

// feedRelease makes the release of tag; it is a pre-release unless it is
// latest or, with latest unknown (""), by the kind of the tag.
func feedRelease(tag, title, href, latest string) release {
	pre := tag != latest && IsPreRelease(tag)
	r := release{Tag: tag, Name: title, URL: href, Pre: pre}
	base := strings.TrimSuffix(Feed, ".atom") + "/download/"
	// Not BundleName: attest would prefer it, and no release has it.
	for _, name := range []string{AssetName(tag), SumsName, AttestationName} {
		r.Assets = append(r.Assets, struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		}{name, base + url.PathEscape(tag) + "/" + url.PathEscape(name)})
	}
	return r
}

// noRedirect is a client that returns redirects instead of following them.
var noRedirect = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
	return http.ErrUseLastResponse
}}

// latestTag returns the tag of the newest release that is no pre-release
// and no draft: github.com redirects …/releases/latest to its page, without
// counting towards the limit of API. "" if there is none (404, or a
// redirect to the list of releases).
func latestTag(ctx context.Context, current string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(Feed, ".atom")+"/latest", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "DuxNav/"+current)
	resp, err := noRedirect.Do(req)
	if err != nil {
		return "", failed(Feed, err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return "", nil
	case resp.StatusCode < 300 || resp.StatusCode > 399:
		return "", i18n.Errorf("the latest release cannot be found: GitHub answered %s", resp.Status)
	}
	loc, err := resp.Location()
	if err != nil {
		return "", i18n.Errorf("the latest release cannot be found: %w", err)
	}
	dir, name := path.Split(loc.Path)
	if !strings.HasSuffix(dir, "/releases/tag/") {
		return "", nil
	}
	tag, err := url.PathUnescape(name)
	if err != nil || !IsRelease(tag) {
		return "", nil
	}
	return tag, nil
}

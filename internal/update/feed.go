package update

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
)

// Feed is the Atom feed of the releases on github.com; a variable for
// tests. It does not count towards the limit of API, and it lists the 10
// newest releases, drafts not included.
var Feed = "https://github.com/waringer/DuxNav/releases.atom"

// errLimit is the answer of API when its limit for requests without
// login is used up: 60 an hour per IP address, shared by all computers
// behind it.
var errLimit = errors.New("GitHub's API limit is reached (shared by all computers behind this IP address)")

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
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		if limited(resp) {
			return nil, fmt.Errorf("%w: %s", errLimit, resp.Status)
		}
		return nil, fmt.Errorf("GitHub answered %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer+1))
	if err != nil {
		return nil, err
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

// checkFeed is Check on the feed. The feed has no flag for pre-releases:
// the kind of the tag says it (Alpha-, Beta-). The download URLs follow
// from the tag.
func checkFeed(ctx context.Context, current string, preReleases bool) (Release, bool, error) {
	data, err := getAnswer(ctx, Feed, "application/atom+xml", current)
	if err != nil {
		return Release{}, false, err
	}
	var f atom
	if err := xml.Unmarshal(data, &f); err != nil {
		return Release{}, false, fmt.Errorf("the release feed cannot be read: %w", err)
	}
	base := strings.TrimSuffix(Feed, ".atom") + "/download/"
	var list []release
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
		r := release{Tag: tag, Name: e.Title, URL: href, Pre: IsPreRelease(tag)}
		for _, name := range []string{AssetName(tag), SumsName} {
			r.Assets = append(r.Assets, struct {
				Name string `json:"name"`
				URL  string `json:"browser_download_url"`
			}{name, base + url.PathEscape(tag) + "/" + url.PathEscape(name)})
		}
		list = append(list, r)
	}
	return newest(list, current, preReleases)
}

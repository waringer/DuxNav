package update

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// feedBody has the form of the feed of github.com.
const feedBody = `<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://www.w3.org/2005/Atom" xmlns:media="http://search.yahoo.com/mrss/" xml:lang="en-US">
  <id>tag:github.com,2008:https://github.com/waringer/DuxNav/releases</id>
  <link type="text/html" rel="alternate" href="https://github.com/waringer/DuxNav/releases"/>
  <link type="application/atom+xml" rel="self" href="https://github.com/waringer/DuxNav/releases.atom"/>
  <title>Release notes from DuxNav</title>
  <updated>2026-12-20T10:00:00Z</updated>
  <entry>
    <id>tag:github.com,2008:Repository/1/Alpha-2026-12-20.02</id>
    <updated>2026-12-20T10:00:00Z</updated>
    <link rel="alternate" type="text/html" href="https://github.com/waringer/DuxNav/releases/tag/Alpha-2026-12-20.02"/>
    <title>Alpha-2026-12-20.02: second</title>
    <content type="html">&lt;p&gt;notes&lt;/p&gt;</content>
    <author><name>waringer</name></author>
  </entry>
  <entry>
    <id>tag:github.com,2008:Repository/1/Alpha-9999-99-99.99</id>
    <link rel="alternate" type="text/html" href="https://github.com/waringer/DuxNav/releases/tag/Alpha-9999-99-99.99"/>
    <title>Alpha-9999-99-99.99: bogus date</title>
  </entry>
  <entry>
    <id>tag:github.com,2008:Repository/1/v9.9.9</id>
    <link rel="alternate" type="text/html" href="https://github.com/waringer/DuxNav/releases/tag/v9.9.9"/>
    <title>other tag</title>
  </entry>
  <entry>
    <id>tag:github.com,2008:Repository/1/Release-2026-12-15.01</id>
    <link rel="alternate" type="text/html" href="https://github.com/waringer/DuxNav/releases/tag/Release-2026-12-15.01"/>
    <title>Release-2026-12-15.01: stable</title>
  </entry>
</feed>`

// limitServer answers the API with apiStatus (403 with no requests left
// for the limit) and the feed with feedStatus and feedBody; it counts the
// requests for the feed. …/releases/latest redirects to the page of the
// tag latest like github.com; "" answers 404, "-" redirects to the list of
// releases, "!" answers 500.
func limitServer(t *testing.T, apiStatus, feedStatus int, latest string) *atomic.Int32 {
	t.Helper()
	feeds := new(atomic.Int32)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".atom") {
			feeds.Add(1)
			w.WriteHeader(feedStatus)
			w.Write([]byte(feedBody))
			return
		}
		if strings.HasSuffix(r.URL.Path, "/releases/latest") {
			switch latest {
			case "":
				http.NotFound(w, r)
			case "-":
				http.Redirect(w, r, "https://github.com/waringer/DuxNav/releases", http.StatusFound)
			case "!":
				w.WriteHeader(http.StatusInternalServerError)
			default:
				http.Redirect(w, r, "https://github.com/waringer/DuxNav/releases/tag/"+latest, http.StatusFound)
			}
			return
		}
		if apiStatus == http.StatusForbidden {
			w.Header().Set("X-RateLimit-Remaining", "0")
		}
		w.WriteHeader(apiStatus)
		w.Write([]byte(`{"message":"API rate limit exceeded for 1.2.3.4."}`))
	}))
	t.Cleanup(srv.Close)
	old, oldFeed := API, Feed
	API, Feed = srv.URL+"/repos/waringer/DuxNav/releases", srv.URL+"/waringer/DuxNav/releases.atom"
	t.Cleanup(func() { API, Feed = old, oldFeed })
	return feeds
}

// At the limit of the API the check reads the feed instead.
func TestCheckFeedFallback(t *testing.T) {
	for _, status := range []int{http.StatusForbidden, http.StatusTooManyRequests} {
		limitServer(t, status, http.StatusOK, "Release-2026-12-15.01")
		r, ok, err := Check(context.Background(), "Alpha-2026-12-09.01", true)
		if err != nil || !ok {
			t.Fatalf("%d: ok %v, err %v", status, ok, err)
		}
		tag := "Alpha-2026-12-20.02"
		dl := strings.TrimSuffix(Feed, ".atom") + "/download/" + tag + "/"
		if r.Tag != tag || r.Name != tag+": second" || !r.Pre ||
			r.URL != "https://github.com/waringer/DuxNav/releases/tag/"+tag ||
			r.Assets[AssetName(tag)] != dl+AssetName(tag) || r.Assets[SumsName] != dl+SumsName ||
			r.Assets[AttestationName] != dl+AttestationName {
			t.Fatalf("%d: release %+v", status, r)
		}
		// Releases only: the Alpha is passed over.
		r, ok, err = Check(context.Background(), "Alpha-2026-12-09.01", false)
		if err != nil || !ok || r.Tag != "Release-2026-12-15.01" || r.Pre {
			t.Fatalf("%d, releases only: %+v %v %v", status, r, ok, err)
		}
		// Nothing newer.
		if r, ok, err := Check(context.Background(), "Alpha-2026-12-21.01", true); ok || err != nil {
			t.Fatalf("%d, newest: %+v %v %v", status, r, ok, err)
		}
	}
}

// If the feed fails too, the error says both; other errors of the API do
// not try the feed.
func TestCheckFeedFails(t *testing.T) {
	const cur = "Alpha-2026-12-09.01"
	limitServer(t, http.StatusForbidden, http.StatusInternalServerError, "")
	_, _, err := Check(context.Background(), cur, true)
	if err == nil || !strings.Contains(err.Error(), "API limit") || !strings.Contains(err.Error(), "feed failed too") ||
		!strings.Contains(err.Error(), "500") {
		t.Errorf("both failed: %v", err)
	}
	for _, status := range []int{http.StatusNotFound, http.StatusInternalServerError, http.StatusUnauthorized} {
		feeds := limitServer(t, status, http.StatusOK, "")
		_, _, err := Check(context.Background(), cur, true)
		if err == nil || !strings.Contains(err.Error(), fmt.Sprint(status)) || feeds.Load() != 0 {
			t.Errorf("%d: %v, %d feed requests", status, err, feeds.Load())
		}
	}
	// A 403 without the signs of the limit is no limit.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		w.Write([]byte(`{"message":"Forbidden"}`))
	}))
	defer srv.Close()
	API, Feed = srv.URL, srv.URL+"/releases.atom"
	if _, _, err := Check(context.Background(), cur, true); err == nil || strings.Contains(err.Error(), "feed") {
		t.Errorf("plain 403: %v", err)
	}
}

// A tag that GitHub calls a release although its kind is Alpha (made a
// release after it was published) is found with "Releases only" (ChatGPT
// review 2026-12-17); without a release there is none.
func TestCheckFeedPromoted(t *testing.T) {
	const cur = "Alpha-2026-12-09.01"
	check := func(name string, pre bool) Release {
		t.Helper()
		r, ok, err := Check(context.Background(), cur, pre)
		if err != nil || !ok {
			t.Fatalf("%s: ok %v, err %v", name, ok, err)
		}
		return r
	}

	limitServer(t, http.StatusForbidden, http.StatusOK, "Alpha-2026-12-20.02")
	if r := check("releases only", false); r.Tag != "Alpha-2026-12-20.02" || r.Pre || r.Name != "Alpha-2026-12-20.02: second" {
		t.Errorf("releases only: %+v", r)
	}
	if r := check("pre-releases", true); r.Tag != "Alpha-2026-12-20.02" || r.Pre {
		t.Errorf("pre-releases: %+v", r)
	}

	// Older than the entries of the feed: made from the tag alone.
	limitServer(t, http.StatusForbidden, http.StatusOK, "Alpha-2026-12-10.01")
	tag := "Alpha-2026-12-10.01"
	dl := strings.TrimSuffix(Feed, ".atom") + "/download/" + tag + "/"
	if r := check("not in the feed", false); r.Tag != tag || r.Pre || r.Name != tag ||
		r.Assets[AssetName(tag)] != dl+AssetName(tag) || r.Assets[SumsName] != dl+SumsName ||
		r.Assets[AttestationName] != dl+AttestationName {
		t.Errorf("not in the feed: %+v", r)
	}
	if r := check("not in the feed, pre-releases", true); r.Tag != "Alpha-2026-12-20.02" || !r.Pre {
		t.Errorf("not in the feed, pre-releases: %+v", r)
	}

	// No release: "Releases only" finds nothing, also not the Release- tag
	// of the feed (it is not the latest); pre-releases go by the kind.
	for _, latest := range []string{"", "-"} {
		limitServer(t, http.StatusForbidden, http.StatusOK, latest)
		if r, ok, err := Check(context.Background(), cur, false); ok || err != nil {
			t.Errorf("%q, releases only: %+v %v %v", latest, r, ok, err)
		}
		if r := check(latest+" pre-releases", true); r.Tag != "Alpha-2026-12-20.02" || !r.Pre {
			t.Errorf("%q, pre-releases: %+v", latest, r)
		}
	}

	// latest fails: an error with "Releases only", the kind with pre-releases.
	limitServer(t, http.StatusForbidden, http.StatusOK, "!")
	if _, _, err := Check(context.Background(), cur, false); err == nil || !strings.Contains(err.Error(), "latest release") {
		t.Errorf("latest fails, releases only: %v", err)
	}
	if r := check("latest fails, pre-releases", true); r.Tag != "Alpha-2026-12-20.02" || !r.Pre {
		t.Errorf("latest fails, pre-releases: %+v", r)
	}
}

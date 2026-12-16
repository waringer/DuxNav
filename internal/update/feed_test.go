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
// requests for the feed.
func limitServer(t *testing.T, apiStatus, feedStatus int) *atomic.Int32 {
	t.Helper()
	feeds := new(atomic.Int32)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".atom") {
			feeds.Add(1)
			w.WriteHeader(feedStatus)
			w.Write([]byte(feedBody))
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
		limitServer(t, status, http.StatusOK)
		r, ok, err := Check(context.Background(), "Alpha-2026-12-09.01", true)
		if err != nil || !ok {
			t.Fatalf("%d: ok %v, err %v", status, ok, err)
		}
		tag := "Alpha-2026-12-20.02"
		dl := strings.TrimSuffix(Feed, ".atom") + "/download/" + tag + "/"
		if r.Tag != tag || r.Name != tag+": second" || !r.Pre ||
			r.URL != "https://github.com/waringer/DuxNav/releases/tag/"+tag ||
			r.Assets[AssetName(tag)] != dl+AssetName(tag) || r.Assets[SumsName] != dl+SumsName {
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
	limitServer(t, http.StatusForbidden, http.StatusInternalServerError)
	_, _, err := Check(context.Background(), cur, true)
	if err == nil || !strings.Contains(err.Error(), "API limit") || !strings.Contains(err.Error(), "feed failed too") ||
		!strings.Contains(err.Error(), "500") {
		t.Errorf("both failed: %v", err)
	}
	for _, status := range []int{http.StatusNotFound, http.StatusInternalServerError, http.StatusUnauthorized} {
		feeds := limitServer(t, status, http.StatusOK)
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

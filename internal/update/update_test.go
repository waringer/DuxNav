package update

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// serve points API at a local server that answers with status and body
// and records the User-Agent of the last request.
func serve(t *testing.T, status int, body string) *string {
	t.Helper()
	agent := new(string)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*agent = r.Header.Get("User-Agent")
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	old, oldFeed := API, Feed
	API, Feed = srv.URL, srv.URL+"/releases.atom" // never the real feed
	t.Cleanup(func() { API, Feed = old, oldFeed })
	return agent
}

const list = `[
	{"tag_name": "Alpha-2026-12-24.01", "name": "draft", "draft": true},
	{"tag_name": "v9.9.9", "name": "other tag"},
	{"tag_name": "Alpha-2026-12-20.02", "name": "Alpha-2026-12-20.02: second", "html_url": "https://example.test/r2",
	 "assets": [{"name": "duxnav-Alpha-2026-12-20.02-windows-amd64.zip", "browser_download_url": "https://example.test/a.zip"}]},
	{"tag_name": "Alpha-2026-12-20.01", "name": "first"},
	{"tag_name": "Alpha-2026-12-09.01", "name": "old"}
]`

// The newest release that is no draft and has an Alpha tag is found if it
// is newer than the running one.
func TestCheck(t *testing.T) {
	agent := serve(t, http.StatusOK, list)
	r, ok, err := Check(context.Background(), "Alpha-2026-12-09.01", true)
	if err != nil || !ok {
		t.Fatalf("ok %v, err %v", ok, err)
	}
	if r.Tag != "Alpha-2026-12-20.02" || r.Name != "Alpha-2026-12-20.02: second" || r.URL != "https://example.test/r2" ||
		r.Assets["duxnav-Alpha-2026-12-20.02-windows-amd64.zip"] != "https://example.test/a.zip" {
		t.Fatalf("release %+v", r)
	}
	if *agent != "DuxNav/Alpha-2026-12-09.01" {
		t.Errorf("User-Agent %q", *agent)
	}
	for _, cur := range []string{"Alpha-2026-12-20.02", "Alpha-2026-12-21.01"} {
		if r, ok, err := Check(context.Background(), cur, true); ok || err != nil {
			t.Errorf("%s: %+v, %v, %v", cur, r, ok, err)
		}
	}
}

// A dev build never asks.
func TestCheckDev(t *testing.T) {
	agent := serve(t, http.StatusOK, list)
	for _, cur := range []string{"dev", "dev (893a244, 2026-11-29 14:03, modified)", "v0.1.0"} {
		if _, ok, err := Check(context.Background(), cur, true); ok || err != nil {
			t.Errorf("%s: %v, %v", cur, ok, err)
		}
	}
	if *agent != "" {
		t.Fatal("a dev build asked GitHub")
	}
}

// Errors of the server, a broken or too large answer and a cancelled
// check are errors.
func TestCheckErrors(t *testing.T) {
	const cur = "Alpha-2026-12-09.01"
	serve(t, http.StatusForbidden, `{"message": "Forbidden"}`)
	if _, _, err := Check(context.Background(), cur, true); err == nil || !strings.Contains(err.Error(), "403") {
		t.Errorf("status: %v", err)
	}
	serve(t, http.StatusOK, `[{"tag_name": `)
	if _, _, err := Check(context.Background(), cur, true); err == nil || !strings.Contains(err.Error(), "cannot be read") {
		t.Errorf("broken: %v", err)
	}
	serve(t, http.StatusOK, "["+strings.Repeat(" ", maxAnswer)+"]")
	if _, _, err := Check(context.Background(), cur, true); !errors.Is(err, ErrTooLarge) {
		t.Errorf("large: %v", err)
	}

	block := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-block:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(block)
	API = srv.URL
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, _, err := Check(ctx, cur, true); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("cancelled: %v", err)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("cancelling took %v", d)
	}
}

// Tags order by date and number across kinds; at the same one a release
// comes after a pre-release. No release tag is never newer.
func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"Release-2027-01-02.01", "Alpha-2027-01-01.03", true},
		{"Alpha-2027-01-01.03", "Release-2027-01-02.01", false},
		{"Alpha-2027-01-03.01", "Release-2027-01-02.01", true},
		{"Release-2027-01-02.01", "Beta-2027-01-02.01", true},
		{"Beta-2027-01-02.01", "Release-2027-01-02.01", false},
		{"Alpha-2027-01-02.02", "Alpha-2027-01-02.01", true},
		{"Alpha-2027-01-02.01", "Alpha-2027-01-02.01", false},
		{"v9.9.9", "Alpha-2027-01-02.01", false},
		{"Alpha-2027-01-02.01", "dev", true},
	} {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%s, %s) = %v", c.a, c.b, got)
		}
	}
}

func TestIsPreRelease(t *testing.T) {
	for v, want := range map[string][2]bool{ // release, pre-release
		"Alpha-2027-01-02.01":   {true, true},
		"Beta-2027-01-02.01":    {true, true},
		"Release-2027-01-02.01": {true, false},
		"Gamma-2027-01-02.01":   {false, false},
		"Release-2027-01-02":    {false, false},
		"dev":                   {false, false},
	} {
		if r, p := IsRelease(v), IsPreRelease(v); r != want[0] || p != want[1] {
			t.Errorf("%s: release %v, pre-release %v", v, r, p)
		}
	}
}

func TestFileVersion(t *testing.T) {
	for _, c := range []struct {
		v       string
		n       [4]uint16
		pre, ok bool
	}{
		{"Alpha-2026-12-13.01", [4]uint16{2026, 12, 13, 1}, true, true},
		{"Beta-2027-01-02.10", [4]uint16{2027, 1, 2, 10}, true, true},
		{"Release-2027-11-30.02", [4]uint16{2027, 11, 30, 2}, false, true},
		{"Release-2027-01-02", [4]uint16{}, false, false},
		{"dev", [4]uint16{}, false, false},
	} {
		if n, pre, ok := FileVersion(c.v); n != c.n || pre != c.pre || ok != c.ok {
			t.Errorf("%s: %v %v %v", c.v, n, pre, ok)
		}
	}
}

const mixed = `[
	{"tag_name": "Alpha-2027-01-05.01", "name": "alpha", "prerelease": true},
	{"tag_name": "Release-2027-01-03.01", "name": "release"},
	{"tag_name": "Release-2027-01-02.01", "name": "older release"},
	{"tag_name": "Beta-2027-01-04.01", "name": "marked as release"}
]`

// Without pre-releases the releases GitHub marks as such are passed over;
// the flag counts, not the kind of the tag. Nothing older than the
// running build is offered.
func TestCheckChannel(t *testing.T) {
	serve(t, http.StatusOK, mixed)
	for _, c := range []struct {
		current string
		pre     bool
		want    string
	}{
		{"Alpha-2027-01-01.01", true, "Alpha-2027-01-05.01"},
		{"Alpha-2027-01-01.01", false, "Beta-2027-01-04.01"},
		{"Release-2027-01-02.01", false, "Beta-2027-01-04.01"},
		{"Alpha-2027-01-04.02", false, ""},
		{"Alpha-2027-01-05.01", true, ""},
	} {
		r, ok, err := Check(context.Background(), c.current, c.pre)
		if err != nil || ok != (c.want != "") || r.Tag != c.want {
			t.Errorf("%s, pre-releases %v: %q, %v, %v; want %q", c.current, c.pre, r.Tag, ok, err, c.want)
		}
		if ok && r.Pre != (c.want == "Alpha-2027-01-05.01") {
			t.Errorf("%s: Pre %v", r.Tag, r.Pre)
		}
	}
}

// Tags with a date that is no real day, or day number 00, are no release
// tags (R12).
func TestIsReleaseDate(t *testing.T) {
	for v, want := range map[string]bool{
		"Alpha-2026-12-18.01":   true,
		"Release-2024-02-29.10": true,
		"Alpha-9999-99-99.99":   false,
		"Beta-2026-02-30.01":    false,
		"Release-2026-12-18.00": false,
		"Alpha-2026-00-10.01":   false,
	} {
		if got := IsRelease(v); got != want {
			t.Errorf("IsRelease(%s) = %v", v, got)
		}
		if _, _, ok := FileVersion(v); ok != want {
			t.Errorf("FileVersion(%s) ok = %v", v, ok)
		}
	}
	if Newer("Alpha-9999-99-99.99", "Alpha-2026-12-18.01") {
		t.Error("an invalid tag is newer")
	}
}

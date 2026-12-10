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
	old := API
	API = srv.URL
	t.Cleanup(func() { API = old })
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
	r, ok, err := Check(context.Background(), "Alpha-2026-12-09.01")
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
		if r, ok, err := Check(context.Background(), cur); ok || err != nil {
			t.Errorf("%s: %+v, %v, %v", cur, r, ok, err)
		}
	}
}

// A dev build never asks.
func TestCheckDev(t *testing.T) {
	agent := serve(t, http.StatusOK, list)
	for _, cur := range []string{"dev", "dev (893a244, 2026-11-29 14:03, modified)", "v0.1.0"} {
		if _, ok, err := Check(context.Background(), cur); ok || err != nil {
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
	serve(t, http.StatusForbidden, `{"message": "rate limit"}`)
	if _, _, err := Check(context.Background(), cur); err == nil || !strings.Contains(err.Error(), "403") {
		t.Errorf("status: %v", err)
	}
	serve(t, http.StatusOK, `[{"tag_name": `)
	if _, _, err := Check(context.Background(), cur); err == nil || !strings.Contains(err.Error(), "cannot be read") {
		t.Errorf("broken: %v", err)
	}
	serve(t, http.StatusOK, "["+strings.Repeat(" ", maxAnswer)+"]")
	if _, _, err := Check(context.Background(), cur); !errors.Is(err, ErrTooLarge) {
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
	if _, _, err := Check(ctx, cur); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("cancelled: %v", err)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("cancelling took %v", d)
	}
}

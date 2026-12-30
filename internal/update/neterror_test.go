package update

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/i18n"
)

func german(t *testing.T) {
	t.Helper()
	c, _, err := i18n.Load("de", nil)
	if err != nil {
		t.Fatal(err)
	}
	i18n.Use(c)
	t.Cleanup(func() { i18n.Use(nil) })
}

// timeoutError is a net.Error that is a timeout but no DeadlineExceeded.
type timeoutError struct{}

func (timeoutError) Error() string   { return "slow" }
func (timeoutError) Timeout() bool   { return true }
func (timeoutError) Temporary() bool { return true }

// TestNetErrorText: a failed request says shortly in German what is wrong;
// Error, for the log, and English have all of it.
func TestNetErrorText(t *testing.T) {
	get := func(u string, err error) error { return &url.Error{Op: "Get", URL: u, Err: err} }
	const api = "https://api.example.test/x"
	for _, c := range []struct {
		name string
		err  error
		de   string
	}{
		{"no such host", get(api, &net.OpError{Op: "dial", Err: &net.DNSError{Err: "no such host", Name: "api.example.test", IsNotFound: true}}),
			"GitHub ist nicht erreichbar (api.example.test nicht gefunden)"},
		{"name server", get(api, &net.OpError{Op: "dial", Err: &net.DNSError{Err: "server misbehaving"}}), "keine Verbindung zu api.example.test"},
		{"refused", get(api, &net.OpError{Op: "dial", Err: errors.New("refused")}), "keine Verbindung zu api.example.test"},
		{"closed", get(api, io.EOF), "keine Verbindung zu api.example.test"},
		{"cut off", io.ErrUnexpectedEOF, "keine Verbindung zu first.example.test"},
		{"deadline", context.DeadlineExceeded, "first.example.test hat nicht rechtzeitig geantwortet"},
		{"timeout", get(api, timeoutError{}), "api.example.test hat nicht rechtzeitig geantwortet"},
		{"redirect", get(api, i18n.Errorf("too many redirects")), "zu viele Weiterleitungen"},
		{"other", get(api, errors.New("odd")), "odd"},
	} {
		err := failed("https://first.example.test:8443/y", c.err)
		if s := i18n.ErrText(err); s != c.err.Error() {
			t.Errorf("%s, English: %q, want %q", c.name, s, c.err)
		}
		t.Run(c.name, func(t *testing.T) {
			german(t)
			if s := i18n.ErrText(err); s != c.de {
				t.Errorf("%q, want %q", s, c.de)
			}
			if err.Error() != c.err.Error() || !errors.Is(err, c.err) {
				t.Errorf("the log has %q, want %q", err, c.err)
			}
		})
	}
	if failed(api, nil) != nil {
		t.Error("an error without one")
	}
}

// TestNetErrorsOfRequests: the requests themselves return such errors, each
// for the check, the feed and the download. All servers are local.
func TestNetErrorsOfRequests(t *testing.T) {
	german(t)
	oldAPI, oldFeed, oldHTTP := API, Feed, AllowHTTP
	t.Cleanup(func() { API, Feed, AllowHTTP = oldAPI, oldFeed, oldHTTP })
	AllowHTTP = true

	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	tls := httptest.NewUnstartedServer(http.NotFoundHandler())
	tls.Config.ErrorLog = nil
	tls.StartTLS()
	defer tls.Close()
	cut := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "100")
		w.Write([]byte("x"))
	}))
	defer cut.Close()
	stop := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-stop:
		case <-r.Context().Done():
		}
	}))
	defer slow.Close()
	defer close(stop)

	const noConn, noTrust, late = "keine Verbindung zu 127.0.0.1", "dem Zertifikat von 127.0.0.1 wird nicht vertraut", "127.0.0.1 hat nicht rechtzeitig geantwortet"
	for _, c := range []struct{ name, url, want string }{
		{"gone", gone.URL, noConn}, {"certificate", tls.URL, noTrust}, {"cut off", cut.URL, noConn}, {"slow", slow.URL, late},
	} {
		for what, f := range map[string]func(context.Context) error{
			"check": func(ctx context.Context) error {
				API = c.url
				_, _, err := Check(ctx, "Alpha-2026-12-09.01", true)
				return err
			},
			"feed": func(ctx context.Context) error {
				Feed = c.url + "/releases.atom"
				_, _, err := checkFeed(ctx, "Alpha-2026-12-09.01", true)
				return err
			},
			"open": func(ctx context.Context) error {
				resp, err := open(ctx, c.url, "x")
				if err == nil {
					resp.Body.Close()
				}
				return err
			},
			"latest": func(ctx context.Context) error {
				Feed = c.url + "/releases.atom"
				_, err := latestTag(ctx, "x")
				return err
			},
		} {
			if c.name == "cut off" && (what == "open" || what == "latest") {
				continue // they do not read the body
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			if c.name == "slow" {
				cancel()
				ctx, cancel = context.WithTimeout(context.Background(), 100*time.Millisecond)
			}
			err := f(ctx)
			cancel()
			if s := i18n.ErrText(err); s != c.want {
				t.Errorf("%s, %s: %q, want %q", c.name, what, s, c.want)
			}
			if c.name == "slow" && !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("%s: %v is no timeout any more", what, err)
			}
			if err != nil && c.name != "cut off" && !strings.Contains(err.Error(), c.url) {
				t.Errorf("%s, %s: the log lacks the address: %q", c.name, what, err)
			}
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := open(ctx, slow.URL, "x"); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
	}
}

// TestReasonsGerman: reasons are German with what they wrap, English in the
// log.
func TestReasonsGerman(t *testing.T) {
	german(t)
	for _, c := range []struct {
		err    error
		de, en string
	}{
		{UnverifiedError{i18n.Errorf("the release has no attestation")},
			"die Herkunft des Downloads lässt sich nicht prüfen: das Release hat keinen Herkunftsnachweis",
			"the origin of the download cannot be verified: the release has no attestation"},
		{UnverifiedError{i18n.Errorf("the attestation cannot be loaded: %w", failed("https://a.test", io.EOF))},
			"die Herkunft des Downloads lässt sich nicht prüfen: der Herkunftsnachweis kann nicht geladen werden: keine Verbindung zu a.test",
			"the origin of the download cannot be verified: the attestation cannot be loaded: EOF"},
		{i18n.Errorf("%w; the release feed failed too: %w", errLimit, failed("https://a.test", io.EOF)),
			"das API-Limit von GitHub ist erreicht (es gilt gemeinsam für alle Computer hinter dieser IP-Adresse); auch der Release-Feed ist gescheitert: keine Verbindung zu a.test",
			"GitHub's API limit is reached (shared by all computers behind this IP address); the release feed failed too: EOF"},
	} {
		if s := i18n.ErrText(c.err); s != c.de {
			t.Errorf("%q, want %q", s, c.de)
		}
		if s := c.err.Error(); s != c.en {
			t.Errorf("%q, want %q", s, c.en)
		}
	}
}

// TestDownloadCutOff: each of the three downloads that breaks off says so.
func TestDownloadCutOff(t *testing.T) {
	german(t)
	r := serveRelease(t, zipOf(t, [2]string{ExeName, "new exe"}), "")
	cut := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "100")
		w.Write([]byte("x"))
	}))
	defer cut.Close()
	const none = "keine Verbindung zu 127.0.0.1"
	name := AssetName(newTag)
	for asset, want := range map[string]string{SumsName: none, name: none,
		BundleName(name): "die Herkunft des Downloads lässt sich nicht prüfen: der Herkunftsnachweis kann nicht geladen werden: " + none} {
		old := r.Assets[asset]
		r.Assets[asset] = cut.URL
		_, err := Download(context.Background(), r.Release, filepath.Join(t.TempDir(), "update"), "x.exe", "Alpha-2026-12-09.01", false, nil)
		if s := i18n.ErrText(err); s != want {
			t.Errorf("%s: %q, want %q", asset, s, want)
		}
		if err == nil || !strings.Contains(err.Error(), "unexpected EOF") {
			t.Errorf("%s: the log has %v", asset, err)
		}
		r.Assets[asset] = old
	}
}

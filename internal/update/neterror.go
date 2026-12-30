package update

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/url"

	"github.com/waringer/DuxNav/internal/i18n"
)

// netError is the failure of a request to host. Error has all of it, for the
// log; ErrText says in a few words what went wrong.
type netError struct {
	host string
	err  error
}

// failed is err of a request to raw as a netError; nil for nil.
func failed(raw string, err error) error {
	if err == nil {
		return nil
	}
	return netError{hostOf(raw), err}
}

func hostOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	return u.Hostname()
}

func (e netError) Error() string { return e.err.Error() }
func (e netError) Unwrap() error { return e.err }

// ErrText names the common reasons; any other failure has its own text.
func (e netError) ErrText() string {
	host, reason := e.host, e.err
	if ue, ok := errors.AsType[*url.Error](e.err); ok {
		host, reason = hostOf(ue.URL), ue.Err // a redirect may lead to another host
	}
	dns, isDNS := errors.AsType[*net.DNSError](e.err)
	ne, isNet := errors.AsType[net.Error](e.err)
	_, isCert := errors.AsType[*tls.CertificateVerificationError](e.err)
	_, isOp := errors.AsType[*net.OpError](e.err)
	switch {
	case errors.Is(e.err, context.Canceled):
	case isDNS && dns.IsNotFound:
		return i18n.Tf("GitHub cannot be reached (%s was not found)", host)
	case errors.Is(e.err, context.DeadlineExceeded), isNet && ne.Timeout():
		return i18n.Tf("%s did not answer in time", host)
	case isCert:
		return i18n.Tf("the certificate of %s is not trusted", host)
	case isDNS, isOp, errors.Is(e.err, io.EOF), errors.Is(e.err, io.ErrUnexpectedEOF):
		return i18n.Tf("no connection to %s", host)
	}
	return i18n.ErrText(reason)
}

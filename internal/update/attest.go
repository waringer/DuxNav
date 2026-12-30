package update

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/asn1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/waringer/DuxNav/internal/i18n"
)

// ErrUnverified is returned when the origin of a download cannot be
// verified: its release has no attestation, or the attestation does not
// hold. Download with unverified loads it anyway.
var ErrUnverified = i18n.Errorf("the origin of the download cannot be verified")

// UnverifiedError is an ErrUnverified with its reason.
type UnverifiedError struct{ Reason error }

func (e UnverifiedError) Error() string   { return ErrUnverified.Error() + ": " + e.Reason.Error() }
func (e UnverifiedError) Unwrap() []error { return []error{ErrUnverified, e.Reason} }

// ErrText is the text in the language of the interface.
func (e UnverifiedError) ErrText() string {
	return i18n.ErrText(ErrUnverified) + ": " + i18n.ErrText(e.Reason)
}

// AttestationName is the asset of a release with the Sigstore bundle
// (attestation) for all ZIPs; BundleName(zip) is the one for a single ZIP
// and is tried first.
const AttestationName = "attestation.sigstore.json"

// BundleName is the asset with the Sigstore bundle of the ZIP name.
func BundleName(name string) string { return name + ".sigstore.json" }

// maxBundle limits the size of a bundle (a variable for tests).
var maxBundle int64 = 256 << 10

// Trust is what a bundle is checked against: the Fulcio CA, the key of the
// Rekor log, and the GitHub repository and workflow that built the
// release. The tag is not part of it: it comes from the release.
type Trust struct {
	Roots, Intermediates *x509.CertPool
	Rekor                *ecdsa.PublicKey
	Repo                 string // "https://github.com/owner/name"
	Workflow             string // ".github/workflows/release.yml"
}

var trust = sigstoreTrust()

// SetTrust replaces the trust and returns a function that restores it;
// for tests, which sign with their own keys.
func SetTrust(t Trust) (restore func()) {
	old := trust
	trust = t
	return func() { trust = old }
}

// attest loads the bundle of the ZIP name of r and verifies it for the
// SHA256 digest (hex); it must come from a run on the tag of r. Every error
// is an ErrUnverified.
func attest(ctx context.Context, r Release, name, digest, agent string) error {
	u := r.Assets[BundleName(name)]
	if u == "" {
		u = r.Assets[AttestationName]
	}
	if u == "" {
		return UnverifiedError{i18n.Errorf("the release has no attestation")}
	}
	resp, err := open(ctx, u, agent)
	if err != nil {
		return UnverifiedError{i18n.Errorf("the attestation cannot be loaded: %w", err)}
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBundle+1))
	resp.Body.Close()
	if err != nil {
		return UnverifiedError{i18n.Errorf("the attestation cannot be loaded: %w", failed(u, err))}
	}
	if int64(len(data)) > maxBundle {
		return UnverifiedError{i18n.Errorf("the attestation is too large")}
	}
	return verifyBundle(data, "refs/tags/"+r.Tag, name, digest)
}

// The parts of a Sigstore bundle (protobuf-specs, JSON form) that are
// checked; bytes are base64.
type sigBundle struct {
	MediaType            string `json:"mediaType"`
	VerificationMaterial struct {
		Certificate *struct {
			RawBytes []byte `json:"rawBytes"`
		} `json:"certificate"`
		X509CertificateChain *struct {
			Certificates []struct {
				RawBytes []byte `json:"rawBytes"`
			} `json:"certificates"`
		} `json:"x509CertificateChain"`
		TlogEntries []tlogEntry `json:"tlogEntries"`
	} `json:"verificationMaterial"`
	DsseEnvelope *struct {
		Payload     []byte `json:"payload"`
		PayloadType string `json:"payloadType"`
		Signatures  []struct {
			Sig []byte `json:"sig"`
		} `json:"signatures"`
	} `json:"dsseEnvelope"`
}

type tlogEntry struct {
	LogIndex string `json:"logIndex"`
	LogID    struct {
		KeyID []byte `json:"keyId"`
	} `json:"logId"`
	KindVersion struct {
		Kind    string `json:"kind"`
		Version string `json:"version"`
	} `json:"kindVersion"`
	IntegratedTime   string `json:"integratedTime"`
	InclusionPromise *struct {
		SignedEntryTimestamp []byte `json:"signedEntryTimestamp"`
	} `json:"inclusionPromise"`
	CanonicalizedBody []byte `json:"canonicalizedBody"`
}

// dsseBody is the canonicalized body of a Rekor entry of kind dsse 0.0.1.
type dsseBody struct {
	APIVersion string `json:"apiVersion"`
	Kind       string `json:"kind"`
	Spec       struct {
		PayloadHash struct {
			Algorithm string `json:"algorithm"`
			Value     string `json:"value"`
		} `json:"payloadHash"`
		Signatures []struct {
			Signature []byte `json:"signature"`
			Verifier  []byte `json:"verifier"` // a PEM certificate
		} `json:"signatures"`
	} `json:"spec"`
}

// statement is the in-toto statement in the DSSE envelope.
type statement struct {
	Type          string `json:"_type"`
	PredicateType string `json:"predicateType"`
	Subject       []struct {
		Name   string            `json:"name"`
		Digest map[string]string `json:"digest"`
	} `json:"subject"`
}

var bundleTypes = []string{
	"application/vnd.dev.sigstore.bundle+json;version=0.1",
	"application/vnd.dev.sigstore.bundle+json;version=0.2",
	"application/vnd.dev.sigstore.bundle.v0.3+json",
}

// Fulcio extensions of the leaf certificate (DER UTF8String).
var (
	oidIssuer = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 57264, 1, 8}
	oidRepo   = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 57264, 1, 12}
)

const (
	githubIssuer  = "https://token.actions.githubusercontent.com"
	inTotoType    = "application/vnd.in-toto+json"
	statementV1   = "https://in-toto.io/Statement/v1"
	slsaProvV1    = "https://slsa.dev/provenance/v1"
	dssePAEPrefix = "DSSEv1"
)

// verifyBundle checks that data, a Sigstore bundle, attests the ZIP name
// with the SHA256 digest (hex) as built by trust's workflow on ref: it was
// logged in Rekor (signed entry timestamp), its certificate comes from
// Fulcio at that time and names the repository, workflow and ref, its DSSE
// signature holds, and its in-toto statement has name with digest as a
// subject. Without ref and name, the files of an older release would pass
// as a newer one. Every error is an ErrUnverified.
func verifyBundle(data []byte, ref, name, digest string) error {
	var b sigBundle
	if err := json.Unmarshal(data, &b); err != nil {
		return UnverifiedError{i18n.Errorf("the attestation cannot be read: %w", err)}
	}
	if !slices.Contains(bundleTypes, b.MediaType) {
		return UnverifiedError{i18n.Errorf("unknown kind of attestation %q", b.MediaType)}
	}
	env := b.DsseEnvelope
	if env == nil || len(env.Signatures) != 1 {
		return UnverifiedError{i18n.Errorf("the attestation has no signed statement")}
	}
	leaf, err := leafOf(&b)
	if err != nil {
		return err
	}
	at, err := logged(&b, leaf)
	if err != nil {
		return err
	}
	if _, err := leaf.Verify(x509.VerifyOptions{
		Roots: trust.Roots, Intermediates: trust.Intermediates, CurrentTime: at,
		KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageCodeSigning},
	}); err != nil {
		return UnverifiedError{i18n.Errorf("the certificate does not come from Sigstore: %w", err)}
	}
	if err := identity(leaf, ref); err != nil {
		return err
	}
	key, ok := leaf.PublicKey.(*ecdsa.PublicKey)
	if !ok {
		return UnverifiedError{i18n.Errorf("the certificate has no ECDSA key")}
	}
	h := sha256.Sum256(pae(env.PayloadType, env.Payload))
	if !ecdsa.VerifyASN1(key, h[:], env.Signatures[0].Sig) {
		return UnverifiedError{i18n.Errorf("the signature of the statement does not hold")}
	}
	if env.PayloadType != inTotoType {
		return UnverifiedError{i18n.Errorf("the statement has the type %q", env.PayloadType)}
	}
	var st statement
	if err := json.Unmarshal(env.Payload, &st); err != nil {
		return UnverifiedError{i18n.Errorf("the statement cannot be read: %w", err)}
	}
	if st.Type != statementV1 || st.PredicateType != slsaProvV1 {
		return UnverifiedError{i18n.Errorf("the statement is no build provenance (%s, %s)", st.Type, st.PredicateType)}
	}
	other := ""
	for _, s := range st.Subject {
		if !strings.EqualFold(s.Digest["sha256"], digest) {
			continue
		}
		if s.Name == name {
			return nil
		}
		other = s.Name
	}
	if other != "" {
		return UnverifiedError{i18n.Errorf("the attestation has this download under another name (%s)", other)}
	}
	return UnverifiedError{i18n.Errorf("the attestation is not about this download")}
}

// leafOf returns the signing certificate of b.
func leafOf(b *sigBundle) (*x509.Certificate, error) {
	var raw []byte
	switch m := &b.VerificationMaterial; {
	case m.Certificate != nil:
		raw = m.Certificate.RawBytes
	case m.X509CertificateChain != nil && len(m.X509CertificateChain.Certificates) > 0:
		raw = m.X509CertificateChain.Certificates[0].RawBytes
	}
	if raw == nil {
		return nil, UnverifiedError{i18n.Errorf("the attestation has no certificate")}
	}
	c, err := x509.ParseCertificate(raw)
	if err != nil {
		return nil, UnverifiedError{i18n.Errorf("the certificate cannot be read: %w", err)}
	}
	return c, nil
}

// logged checks that the statement of b, signed with leaf, is in the Rekor
// log of trust: an entry of kind dsse 0.0.1 for exactly this payload,
// signature and certificate, with a valid signed entry timestamp. It
// returns the time the entry was logged.
func logged(b *sigBundle, leaf *x509.Certificate) (time.Time, error) {
	der, err := x509.MarshalPKIXPublicKey(trust.Rekor)
	if err != nil {
		return time.Time{}, UnverifiedError{i18n.Errorf("the key of the log: %w", err)}
	}
	logID := sha256.Sum256(der)
	env := b.DsseEnvelope
	payload := sha256.Sum256(env.Payload)
	var last error = UnverifiedError{i18n.Errorf("the attestation is not in the transparency log")}
	for _, e := range b.VerificationMaterial.TlogEntries {
		if !bytes.Equal(e.LogID.KeyID, logID[:]) {
			continue
		}
		if e.KindVersion.Kind != "dsse" || e.KindVersion.Version != "0.0.1" {
			last = UnverifiedError{i18n.Errorf("unknown kind of log entry %s %s", e.KindVersion.Kind, e.KindVersion.Version)}
			continue
		}
		at, err := strconv.ParseInt(e.IntegratedTime, 10, 64)
		if err != nil {
			last = UnverifiedError{i18n.Errorf("the time of the log entry: %w", err)}
			continue
		}
		index, err := strconv.ParseInt(e.LogIndex, 10, 64)
		if err != nil {
			last = UnverifiedError{i18n.Errorf("the index of the log entry: %w", err)}
			continue
		}
		if e.InclusionPromise == nil {
			last = UnverifiedError{i18n.Errorf("the log entry has no signed entry timestamp")}
			continue
		}
		set := fmt.Sprintf(`{"body":%q,"integratedTime":%d,"logID":%q,"logIndex":%d}`,
			base64.StdEncoding.EncodeToString(e.CanonicalizedBody), at, hex.EncodeToString(logID[:]), index)
		h := sha256.Sum256([]byte(set))
		if !ecdsa.VerifyASN1(trust.Rekor, h[:], e.InclusionPromise.SignedEntryTimestamp) {
			last = UnverifiedError{i18n.Errorf("the signed entry timestamp of the log does not hold")}
			continue
		}
		var body dsseBody
		if err := json.Unmarshal(e.CanonicalizedBody, &body); err != nil {
			last = UnverifiedError{i18n.Errorf("the log entry cannot be read: %w", err)}
			continue
		}
		if body.Kind != "dsse" || body.APIVersion != "0.0.1" ||
			body.Spec.PayloadHash.Algorithm != "sha256" ||
			body.Spec.PayloadHash.Value != hex.EncodeToString(payload[:]) ||
			len(body.Spec.Signatures) != 1 ||
			!bytes.Equal(body.Spec.Signatures[0].Signature, env.Signatures[0].Sig) {
			last = UnverifiedError{i18n.Errorf("the log entry is not about this statement")}
			continue
		}
		p, _ := pem.Decode(body.Spec.Signatures[0].Verifier)
		if p == nil || !bytes.Equal(p.Bytes, leaf.Raw) {
			last = UnverifiedError{i18n.Errorf("the log entry has another certificate")}
			continue
		}
		return time.Unix(at, 0), nil
	}
	return time.Time{}, last
}

// identity checks that leaf was issued for a GitHub Actions run of
// trust's workflow in trust's repository, on the Git ref.
func identity(leaf *x509.Certificate, ref string) error {
	if v := extension(leaf, oidIssuer); v != githubIssuer {
		return UnverifiedError{i18n.Errorf("the certificate was not issued for GitHub Actions (%q)", v)}
	}
	if v := extension(leaf, oidRepo); v != trust.Repo {
		return UnverifiedError{i18n.Errorf("the release was built in another repository (%q)", v)}
	}
	prefix := trust.Repo + "/" + trust.Workflow + "@"
	other := ""
	for _, u := range leaf.URIs {
		got, ok := strings.CutPrefix(u.String(), prefix)
		if !ok {
			continue
		}
		if got == ref {
			return nil
		}
		other = got
	}
	if other != "" {
		return UnverifiedError{i18n.Errorf("the attestation is for %s, not for %s", other, ref)}
	}
	return UnverifiedError{i18n.Errorf("the release was built by another workflow (%v)", leaf.URIs)}
}

// extension returns the string value of the extension id of c; "" if c
// has none or it is no string.
func extension(c *x509.Certificate, id asn1.ObjectIdentifier) string {
	for _, e := range c.Extensions {
		if e.Id.Equal(id) {
			var s string
			if rest, err := asn1.Unmarshal(e.Value, &s); err == nil && len(rest) == 0 {
				return s
			}
			return ""
		}
	}
	return ""
}

// pae is the pre-authentication encoding of DSSE, which is what is signed.
func pae(typ string, payload []byte) []byte {
	s := fmt.Sprintf("%s %d %s %d ", dssePAEPrefix, len(typ), typ, len(payload))
	return append([]byte(s), payload...)
}

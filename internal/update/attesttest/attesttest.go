// Package attesttest signs Sigstore bundles with its own keys, for tests of
// the update check: a CA in place of Fulcio, a key in place of Rekor.
package attesttest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"net/url"
	"time"
)

// Signer issues certificates and signs bundles for one repository and
// workflow.
type Signer struct {
	Roots, Intermediates *x509.CertPool
	Rekor                *ecdsa.PublicKey
	Repo, Workflow       string

	interCert *x509.Certificate
	interKey  *ecdsa.PrivateKey
	rekorKey  *ecdsa.PrivateKey
}

// New makes a signer with a new root, intermediate and log key for repo
// ("https://github.com/owner/name") and workflow (".github/…/x.yml").
func New(repo, workflow string) *Signer {
	rootKey, rootCert := ca(nil, nil, "test root")
	interKey, interCert := ca(rootCert, rootKey, "test intermediate")
	rk := key()
	s := &Signer{
		Roots: x509.NewCertPool(), Intermediates: x509.NewCertPool(), Rekor: &rk.PublicKey,
		Repo: repo, Workflow: workflow, interCert: interCert, interKey: interKey, rekorKey: rk,
	}
	s.Roots.AddCert(rootCert)
	s.Intermediates.AddCert(interCert)
	return s
}

func key() *ecdsa.PrivateKey {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		panic(err)
	}
	return k
}

func cert(tmpl, parent *x509.Certificate, pub *ecdsa.PublicKey, signer *ecdsa.PrivateKey) *x509.Certificate {
	n, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 64))
	if err != nil {
		panic(err)
	}
	tmpl.SerialNumber = n
	if parent == nil {
		parent = tmpl
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, parent, pub, signer)
	if err != nil {
		panic(err)
	}
	c, err := x509.ParseCertificate(der)
	if err != nil {
		panic(err)
	}
	return c
}

// ca makes a CA certificate, signed by parent (self-signed if nil).
func ca(parent *x509.Certificate, parentKey *ecdsa.PrivateKey, name string) (*ecdsa.PrivateKey, *x509.Certificate) {
	k := key()
	if parentKey == nil {
		parentKey = k
	}
	return k, cert(&x509.Certificate{
		Subject: pkix.Name{CommonName: name}, NotBefore: time.Now().Add(-24 * time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}, parent, &k.PublicKey, parentKey)
}

// Options change what a bundle says; zero fields keep the signer's.
type Options struct {
	Repo, Workflow string // of the certificate
	Ref            string // the Git ref of the run, in the certificate ("refs/heads/master")
	Issuer         string // the OIDC issuer in the certificate
	PredicateType  string
	Subjects       [][2]string // name and digest of each subject
	BadSignature   bool        // the DSSE signature is over other data (the log has it anyway)
	OtherVerifier  bool        // the log names another certificate than the bundle
}

// Bundle returns a bundle of a run for tag that attests the file name with
// the SHA256 digest (hex).
func (s *Signer) Bundle(tag, name, digest string) []byte {
	return s.BundleWith(tag, name, digest, Options{})
}

// BundleWith is Bundle with o.
func (s *Signer) BundleWith(tag, name, digest string, o Options) []byte {
	if o.Ref == "" {
		o.Ref = "refs/tags/" + tag
	}
	if o.Subjects == nil {
		o.Subjects = [][2]string{{name, digest}}
	}
	if o.Repo == "" {
		o.Repo = s.Repo
	}
	if o.Workflow == "" {
		o.Workflow = s.Workflow
	}
	if o.Issuer == "" {
		o.Issuer = "https://token.actions.githubusercontent.com"
	}
	if o.PredicateType == "" {
		o.PredicateType = "https://slsa.dev/provenance/v1"
	}
	now := time.Now()
	lk := key()
	san, err := url.Parse(o.Repo + "/" + o.Workflow + "@" + o.Ref)
	if err != nil {
		panic(err)
	}
	leaf := cert(&x509.Certificate{
		NotBefore: now.Add(-time.Minute), NotAfter: now.Add(10 * time.Minute),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageCodeSigning},
		URIs: []*url.URL{san},
		ExtraExtensions: []pkix.Extension{
			ext([]int{1, 3, 6, 1, 4, 1, 57264, 1, 8}, o.Issuer),
			ext([]int{1, 3, 6, 1, 4, 1, 57264, 1, 12}, o.Repo),
		},
	}, s.interCert, &lk.PublicKey, s.interKey)

	var subjects []any
	for _, f := range o.Subjects {
		subjects = append(subjects, map[string]any{"name": f[0], "digest": map[string]string{"sha256": f[1]}})
	}
	payload, _ := json.Marshal(map[string]any{
		"_type":         "https://in-toto.io/Statement/v1",
		"subject":       subjects,
		"predicateType": o.PredicateType,
		"predicate":     map[string]any{},
	})
	verifier := leaf
	if o.OtherVerifier {
		verifier = cert(&x509.Certificate{NotBefore: leaf.NotBefore, NotAfter: leaf.NotAfter}, s.interCert, &lk.PublicKey, s.interKey)
	}
	const typ = "application/vnd.in-toto+json"
	pae := fmt.Sprintf("DSSEv1 %d %s %d %s", len(typ), typ, len(payload), payload)
	if o.BadSignature {
		pae += "x"
	}
	h := sha256.Sum256([]byte(pae))
	sig, err := ecdsa.SignASN1(rand.Reader, lk, h[:])
	if err != nil {
		panic(err)
	}
	ph := sha256.Sum256(payload)
	body, _ := json.Marshal(map[string]any{
		"apiVersion": "0.0.1", "kind": "dsse",
		"spec": map[string]any{
			"payloadHash": map[string]string{"algorithm": "sha256", "value": hex.EncodeToString(ph[:])},
			"signatures": []any{map[string]any{
				"signature": sig,
				"verifier":  pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: verifier.Raw}),
			}},
		},
	})
	der, _ := x509.MarshalPKIXPublicKey(&s.rekorKey.PublicKey)
	logID := sha256.Sum256(der)
	const index = 42
	set := fmt.Sprintf(`{"body":%q,"integratedTime":%d,"logID":%q,"logIndex":%d}`,
		base64.StdEncoding.EncodeToString(body), now.Unix(), hex.EncodeToString(logID[:]), index)
	sh := sha256.Sum256([]byte(set))
	setSig, err := ecdsa.SignASN1(rand.Reader, s.rekorKey, sh[:])
	if err != nil {
		panic(err)
	}
	out, _ := json.Marshal(map[string]any{
		"mediaType": "application/vnd.dev.sigstore.bundle.v0.3+json",
		"verificationMaterial": map[string]any{
			"certificate": map[string]any{"rawBytes": leaf.Raw},
			"tlogEntries": []any{map[string]any{
				"logIndex":          fmt.Sprint(index),
				"logId":             map[string]any{"keyId": logID[:]},
				"kindVersion":       map[string]string{"kind": "dsse", "version": "0.0.1"},
				"integratedTime":    fmt.Sprint(now.Unix()),
				"inclusionPromise":  map[string]any{"signedEntryTimestamp": setSig},
				"canonicalizedBody": body,
			}},
		},
		"dsseEnvelope": map[string]any{
			"payload": payload, "payloadType": typ,
			"signatures": []any{map[string]any{"sig": sig}},
		},
	})
	return out
}

func ext(id asn1.ObjectIdentifier, v string) pkix.Extension {
	b, err := asn1.MarshalWithParams(v, "utf8")
	if err != nil {
		panic(err)
	}
	return pkix.Extension{Id: id, Value: b}
}

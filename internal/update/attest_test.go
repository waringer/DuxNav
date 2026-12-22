package update

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/waringer/DuxNav/internal/update/attesttest"
)

// cliDigest is the SHA256 of gh_2.108.0_windows_amd64.zip, which
// testdata/attest-cli.sigstore.json attests (a bundle of cli/cli, built by
// actions/attest-build-provenance and logged in the public Rekor).
const cliDigest = "fbf16c540c4c167fd0b55da15e52cd62ee47a36bdb54e3092583699eff301ef7"

// The ref cli/cli builds its releases on, and the name of that ZIP.
const (
	cliRef  = "refs/heads/trunk"
	cliName = "gh_2.108.0_windows_amd64.zip"
)

// cliTrust is the real Sigstore trust with the identity of cli/cli.
func cliTrust(t *testing.T) {
	tr := sigstoreTrust()
	tr.Repo, tr.Workflow = "https://github.com/cli/cli", ".github/workflows/deployment.yml"
	t.Cleanup(SetTrust(tr))
}

func cliBundle(t *testing.T) sigBundle {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "attest-cli.sigstore.json"))
	if err != nil {
		t.Fatal(err)
	}
	var b sigBundle
	if err := json.Unmarshal(data, &b); err != nil {
		t.Fatal(err)
	}
	return b
}

func marshal(t *testing.T, b sigBundle) []byte {
	t.Helper()
	data, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func wantUnverified(t *testing.T, err error, want string) {
	t.Helper()
	if !errors.Is(err, ErrUnverified) || !strings.Contains(err.Error(), want) {
		t.Fatalf("err %v, want ErrUnverified with %q", err, want)
	}
}

// A real bundle holds with the embedded trust material of Sigstore: chain
// and signed entry timestamp; it is checked at the time it was logged, so
// it does not expire. An old bundle with a certificate chain holds too.
func TestVerifyBundleReal(t *testing.T) {
	cliTrust(t)
	data, err := os.ReadFile(filepath.Join("testdata", "attest-cli.sigstore.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyBundle(data, cliRef, cliName, cliDigest); err != nil {
		t.Fatal(err)
	}
	if err := verifyBundle(data, cliRef, cliName, strings.ToUpper(cliDigest)); err != nil {
		t.Fatal(err)
	}

	b := cliBundle(t)
	m := &b.VerificationMaterial
	m.X509CertificateChain = &struct {
		Certificates []struct {
			RawBytes []byte `json:"rawBytes"`
		} `json:"certificates"`
	}{Certificates: []struct {
		RawBytes []byte `json:"rawBytes"`
	}{{m.Certificate.RawBytes}}}
	m.Certificate = nil
	b.MediaType = "application/vnd.dev.sigstore.bundle+json;version=0.2"
	if err := verifyBundle(marshal(t, b), cliRef, cliName, cliDigest); err != nil {
		t.Fatal(err)
	}
}

// Changes to the real bundle make it fail.
func TestVerifyBundleChanged(t *testing.T) {
	cliTrust(t)
	for _, c := range []struct {
		name   string
		edit   func(b *sigBundle)
		digest string
		want   string
	}{
		{name: "other digest", digest: strings.Repeat("ab", 32), want: "not about this download"},
		{name: "payload", edit: func(b *sigBundle) { b.DsseEnvelope.Payload[20] ^= 1 }, want: "not about this statement"},
		{name: "signature", edit: func(b *sigBundle) { b.DsseEnvelope.Signatures[0].Sig[10] ^= 1 }, want: "not about this statement"},
		{name: "entry timestamp", edit: func(b *sigBundle) {
			b.VerificationMaterial.TlogEntries[0].InclusionPromise.SignedEntryTimestamp[10] ^= 1
		}, want: "signed entry timestamp"},
		{name: "integrated time", edit: func(b *sigBundle) {
			b.VerificationMaterial.TlogEntries[0].IntegratedTime = "1797457416"
		}, want: "signed entry timestamp"},
		{name: "no promise", edit: func(b *sigBundle) { b.VerificationMaterial.TlogEntries[0].InclusionPromise = nil }, want: "no signed entry timestamp"},
		{name: "other log", edit: func(b *sigBundle) { b.VerificationMaterial.TlogEntries[0].LogID.KeyID[0] ^= 1 }, want: "not in the transparency log"},
		{name: "no log", edit: func(b *sigBundle) { b.VerificationMaterial.TlogEntries = nil }, want: "not in the transparency log"},
		{name: "kind", edit: func(b *sigBundle) { b.VerificationMaterial.TlogEntries[0].KindVersion.Version = "0.0.2" }, want: "unknown kind of log entry"},
		{name: "media type", edit: func(b *sigBundle) { b.MediaType = "application/json" }, want: "unknown kind of attestation"},
		{name: "no certificate", edit: func(b *sigBundle) { b.VerificationMaterial.Certificate = nil }, want: "no certificate"},
		{name: "no envelope", edit: func(b *sigBundle) { b.DsseEnvelope = nil }, want: "no signed statement"},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := cliBundle(t)
			if c.edit != nil {
				c.edit(&b)
			}
			d := c.digest
			if d == "" {
				d = cliDigest
			}
			wantUnverified(t, verifyBundle(marshal(t, b), cliRef, cliName, d), c.want)
		})
	}
	t.Run("json", func(t *testing.T) {
		wantUnverified(t, verifyBundle([]byte(`{"mediaType":`), cliRef, cliName, cliDigest), "cannot be read")
	})
}

// The real bundle fails for another repository or workflow.
func TestVerifyBundleIdentity(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "attest-cli.sigstore.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ repo, workflow, want string }{
		{"https://github.com/waringer/DuxNav", ".github/workflows/deployment.yml", "another repository"},
		{"https://github.com/cli/cli", ".github/workflows/release.yml", "another workflow"},
		{"https://github.com/cli/cl", ".github/workflows/deployment.yml", "another repository"},
	} {
		tr := sigstoreTrust()
		tr.Repo, tr.Workflow = c.repo, c.workflow
		restore := SetTrust(tr)
		wantUnverified(t, verifyBundle(data, cliRef, cliName, cliDigest), c.want)
		restore()
	}
	// With the trust of DuxNav the bundle of cli/cli fails.
	wantUnverified(t, verifyBundle(data, cliRef, cliName, cliDigest), "another repository")
}

// Bundles of a test signer: what holds, and what the checks that the log
// does not cover catch (chain, issuer, ref, DSSE signature, kind of
// statement, name of the file).
func TestVerifyBundleSigned(t *testing.T) {
	s := testSigner(t)
	d := strings.Repeat("cd", 32)
	other := strings.Repeat("ab", 32)
	ref, name := "refs/tags/"+newTag, AssetName(newTag)
	if err := verifyBundle(s.Bundle(newTag, name, d), ref, name, d); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		o    attesttest.Options
		want string
	}{
		{"issuer", attesttest.Options{Issuer: "https://accounts.google.com"}, "not issued for GitHub Actions"},
		{"repo", attesttest.Options{Repo: "https://github.com/evil/DuxNav"}, "another repository"},
		{"workflow", attesttest.Options{Workflow: ".github/workflows/ci.yml"}, "another workflow"},
		{"signature", attesttest.Options{BadSignature: true}, "signature of the statement"},
		{"predicate", attesttest.Options{PredicateType: "https://example.test/other"}, "no build provenance"},
		{"verifier", attesttest.Options{OtherVerifier: true}, "another certificate"},
		{"other tag", attesttest.Options{Ref: "refs/tags/Alpha-2026-12-09.01"}, "is for refs/tags/Alpha-2026-12-09.01, not for " + ref},
		{"longer tag", attesttest.Options{Ref: ref + "1"}, "is for " + ref + "1, not for " + ref},
		{"branch", attesttest.Options{Ref: "refs/heads/" + newTag}, "is for refs/heads/" + newTag},
		{"other name", attesttest.Options{Subjects: [][2]string{{"old.zip", d}}}, "under another name (old.zip)"},
		{"name of another file", attesttest.Options{Subjects: [][2]string{{name, other}, {"old.zip", d}}}, "under another name (old.zip)"},
	} {
		t.Run(c.name, func(t *testing.T) {
			wantUnverified(t, verifyBundle(s.BundleWith(newTag, name, d, c.o), ref, name, d), c.want)
		})
	}
	t.Run("chain", func(t *testing.T) {
		// Same log key, but a certificate from a CA that is not trusted.
		other := attesttest.New(s.Repo, s.Workflow)
		t.Cleanup(SetTrust(Trust{Roots: other.Roots, Intermediates: other.Intermediates, Rekor: s.Rekor, Repo: s.Repo, Workflow: s.Workflow}))
		wantUnverified(t, verifyBundle(s.Bundle(newTag, name, d), ref, name, d), "does not come from Sigstore")
	})
}

// Download loads no ZIP without a valid attestation; with unverified it
// does and logs why. The asset for all ZIPs is used if there is none for
// the ZIP.
func TestDownloadAttestation(t *testing.T) {
	good := zipOf(t, [2]string{ExeName, "new exe"})
	name := AssetName(newTag)
	for _, c := range []struct {
		name string
		edit func(r *served)
		want string
	}{
		{name: "no bundle", edit: func(r *served) { delete(r.Assets, BundleName(name)) }, want: "has no attestation"},
		{name: "other zip", edit: func(r *served) {
			b := r.signer.Bundle(newTag, name, strings.Repeat("ab", 32))
			r.bundle.Store(&b)
		}, want: "not about this download"},
		{name: "old release", edit: func(r *served) {
			// The files of an older release, offered under newTag: the ZIP
			// renamed, the checksums rewritten, the bundle as it was.
			const old = "Alpha-2026-12-09.01"
			b := r.signer.Bundle(old, AssetName(old), sumOf(good))
			r.bundle.Store(&b)
		}, want: "is for refs/tags/Alpha-2026-12-09.01, not for refs/tags/" + newTag},
		{name: "not found", edit: func(r *served) { r.Assets[BundleName(name)] += "-missing" }, want: "cannot be loaded"},
		{name: "too large", edit: func(r *served) {
			old := maxBundle
			maxBundle = 100
			r.cleanup = func() { maxBundle = old }
		}, want: "too large"},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := serveRelease(t, good, "")
			c.edit(&r)
			if r.cleanup != nil {
				t.Cleanup(r.cleanup)
			}
			dir := filepath.Join(t.TempDir(), "update")
			_, err := Download(context.Background(), r.Release, dir, "x.exe", "Alpha-2026-12-09.01", false, nil)
			wantUnverified(t, err, c.want)
			if r.zip.Load() != 0 {
				t.Error("the ZIP was loaded")
			}
			if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("the stage is left: %v", err)
			}
			st, err := Download(context.Background(), r.Release, dir, "x.exe", "Alpha-2026-12-09.01", true, nil)
			if err != nil || st.Sum != sumOf([]byte("new exe")) {
				t.Fatalf("unverified: %+v, %v", st, err)
			}
		})
	}
	t.Run("one for all", func(t *testing.T) {
		r := serveRelease(t, good, "")
		r.Assets[AttestationName] = r.Assets[BundleName(name)]
		delete(r.Assets, BundleName(name))
		_, err := Download(context.Background(), r.Release, filepath.Join(t.TempDir(), "u"), "x.exe", "Alpha-2026-12-09.01", false, nil)
		if err != nil {
			t.Fatal(err)
		}
	})
}

// The attestation of the release Alpha-2026-12-19.01 (one for all its
// files) holds for both ZIPs with the trust DuxNav ships with, also its
// repository and workflow, but not for another release or for the ZIP of
// the other architecture.
func TestVerifyBundleDuxNav(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "attest-duxnav.sigstore.json"))
	if err != nil {
		t.Fatal(err)
	}
	const (
		ref   = "refs/tags/Alpha-2026-12-19.01"
		amd64 = "duxnav-Alpha-2026-12-19.01-windows-amd64.zip"
		arm64 = "duxnav-Alpha-2026-12-19.01-windows-arm64.zip"
	)
	sums := map[string]string{
		amd64: "27cbe8eb3239cf18e68a0a835759dc4aab2d192aff12d5f837dc440c4f331115",
		arm64: "cb07d09b736a184f932bc123dfd4a39ae828ab4b73f5d03e8b4d001692c21a21",
	}
	for name, digest := range sums {
		if err := verifyBundle(data, ref, name, digest); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	wantUnverified(t, verifyBundle(data, ref, amd64, cliDigest), "not about this download")
	wantUnverified(t, verifyBundle(data, "refs/tags/Alpha-2026-12-21.01", amd64, sums[amd64]), "is for "+ref+", not for refs/tags/Alpha-2026-12-21.01")
	wantUnverified(t, verifyBundle(data, ref, amd64, sums[arm64]), "under another name ("+arm64+")")
}

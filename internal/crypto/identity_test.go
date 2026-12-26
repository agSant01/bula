package crypto

import (
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestIdentityKeyIsEncryptedAtRest(t *testing.T) {
	dir := t.TempDir()
	id, err := LoadOrCreateIdentity(dir)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, identityKeyFile))
	if err != nil {
		t.Fatal(err)
	}
	block, _ := pem.Decode(raw)
	if block == nil || block.Type != encryptedKeyType {
		t.Fatalf("pem type %q", block.Type)
	}
	if string(raw) == string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY"})) {
		t.Fatal("identity key looks like plaintext PKCS8")
	}
	again, err := LoadOrCreateIdentity(dir)
	if err != nil {
		t.Fatal(err)
	}
	if PublicFingerprint(id.Private.PublicKey()) != PublicFingerprint(again.Private.PublicKey()) {
		t.Fatal("reloaded identity does not match")
	}
}

func TestPlaintextIdentityMigrates(t *testing.T) {
	dir := t.TempDir()
	id, err := LoadOrCreateIdentity(dir)
	if err != nil {
		t.Fatal(err)
	}
	der, err := openPrivate(mustDecodePEM(t, filepath.Join(dir, identityKeyFile)), dir)
	if err != nil {
		t.Fatal(err)
	}
	plain := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	if err := os.WriteFile(filepath.Join(dir, identityKeyFile), plain, 0o600); err != nil {
		t.Fatal(err)
	}
	again, err := LoadOrCreateIdentity(dir)
	if err != nil {
		t.Fatal(err)
	}
	if PublicFingerprint(id.Private.PublicKey()) != PublicFingerprint(again.Private.PublicKey()) {
		t.Fatal("migrated identity does not match")
	}
	raw, err := os.ReadFile(filepath.Join(dir, identityKeyFile))
	if err != nil {
		t.Fatal(err)
	}
	block, _ := pem.Decode(raw)
	if block.Type != encryptedKeyType {
		t.Fatalf("did not migrate, type %q", block.Type)
	}
}

func mustDecodePEM(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	block, _ := pem.Decode(raw)
	if block == nil {
		t.Fatal("not pem")
	}
	return block.Bytes
}

func TestIdentitySANHoldsName(t *testing.T) {
	id, err := LoadNamedIdentity(t.TempDir(), "amber-falcon-4821")
	if err != nil {
		t.Fatal(err)
	}
	got := IdentityFromCert(parseLeaf(id.Cert))
	if got.Name != "amber-falcon-4821" {
		t.Fatalf("name %q", got.Name)
	}
	if got.Fingerprint != id.Fingerprint() {
		t.Fatal("SAN identity fingerprint does not match the pin")
	}
}

func TestExistingIdentityGetsSANWithoutRotation(t *testing.T) {
	dir := t.TempDir()
	id, err := LoadOrCreateIdentity(dir)
	if err != nil {
		t.Fatal(err)
	}
	fp := id.Fingerprint()
	named, err := LoadNamedIdentity(dir, "amber-falcon-4821")
	if err != nil {
		t.Fatal(err)
	}
	if named.Fingerprint() != fp {
		t.Fatal("adding the SAN changed the fingerprint")
	}
	if IdentityFromCert(parseLeaf(named.Cert)).Name != "amber-falcon-4821" {
		t.Fatal("reissued cert missing SAN name")
	}
}

func TestRotateKeepsPreviousDuringOverlap(t *testing.T) {
	dir := t.TempDir()
	first, err := LoadNamedIdentity(dir, "amber-falcon-4821")
	if err != nil {
		t.Fatal(err)
	}
	old := first.Fingerprint()
	next, err := RotateIdentity(dir, "amber-falcon-4821")
	if err != nil {
		t.Fatal(err)
	}
	if next.Fingerprint() == old {
		t.Fatal("rotation reused the fingerprint")
	}
	if next.PreviousFingerprint() != old {
		t.Fatalf("previous %q, want %q", next.PreviousFingerprint(), old)
	}
	if !next.PreviousUntil().After(time.Now()) {
		t.Fatal("missing overlap expiry")
	}
	if got := next.Fingerprints(); len(got) != 2 || got[0] != next.Fingerprint() || got[1] != old {
		t.Fatalf("fingerprints %v", got)
	}
	again, err := LoadNamedIdentity(dir, "amber-falcon-4821")
	if err != nil {
		t.Fatal(err)
	}
	if again.Fingerprint() != next.Fingerprint() || again.PreviousFingerprint() != old {
		t.Fatal("reloaded identity lost overlap")
	}
	raw, err := os.ReadFile(filepath.Join(dir, identityPrevCertFile))
	if err != nil {
		t.Fatal(err)
	}
	block, _ := pem.Decode(raw)
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	if IdentityFromCert(cert).Fingerprint != old {
		t.Fatal("previous cert is not the old identity")
	}
}

func TestRotateDropsPreviousAfterOverlap(t *testing.T) {
	dir := t.TempDir()
	if _, err := LoadNamedIdentity(dir, "amber-falcon-4821"); err != nil {
		t.Fatal(err)
	}
	oldOverlap := identityOverlap
	identityOverlap = time.Millisecond
	t.Cleanup(func() { identityOverlap = oldOverlap })
	if _, err := RotateIdentity(dir, "amber-falcon-4821"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	again, err := LoadNamedIdentity(dir, "amber-falcon-4821")
	if err != nil {
		t.Fatal(err)
	}
	if again.PreviousFingerprint() != "" {
		t.Fatal("previous fingerprint still matches after overlap")
	}
}

func TestPinFingerprintsAcceptsOverlap(t *testing.T) {
	dir := t.TempDir()
	first, err := LoadOrCreateIdentity(dir)
	if err != nil {
		t.Fatal(err)
	}
	old := first.Fingerprint()
	next, err := RotateIdentity(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	raw := next.Cert.Certificate[0]
	if err := PinFingerprints(next.Fingerprint(), old)([][]byte{raw}, nil); err != nil {
		t.Fatal(err)
	}
	prevRaw := next.prevCert.Certificate[0]
	if err := PinFingerprints(next.Fingerprint(), old)([][]byte{prevRaw}, nil); err != nil {
		t.Fatal("overlap pin rejected the previous cert")
	}
	if err := PinFingerprint(old)([][]byte{raw}, nil); err == nil {
		t.Fatal("old pin accepted the new cert")
	}
}

package crypto

import (
	"encoding/pem"
	"os"
	"path/filepath"
	"testing"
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

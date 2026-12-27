package auth

import (
	"crypto/rand"
	"encoding/hex"
	"testing"
)

func TestPinProofChangesWithNonceOrPIN(t *testing.T) {
	g, err := NewGuard(PhoneJoin)
	if err != nil {
		t.Fatal(err)
	}
	pin := g.Status().PIN
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		t.Fatal(err)
	}
	a, err := PinProof(g.Phrase(), pin, g.Salt(), nonce)
	if err != nil {
		t.Fatal(err)
	}
	b, err := PinProof(g.Phrase(), wrongPIN(g), g.Salt(), nonce)
	if err != nil {
		t.Fatal(err)
	}
	if a == b {
		t.Fatal("pin proof should differ for wrong PIN")
	}
	other := make([]byte, 16)
	if _, err := rand.Read(other); err != nil {
		t.Fatal(err)
	}
	c, err := PinProof(g.Phrase(), pin, g.Salt(), other)
	if err != nil {
		t.Fatal(err)
	}
	if a == c {
		t.Fatal("pin proof should differ for different nonce")
	}
}

func TestUnlockWithPinProof(t *testing.T) {
	g, err := NewGuard(PhoneJoin)
	if err != nil {
		t.Fatal(err)
	}
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		t.Fatal(err)
	}
	pinProof, err := PinProof(g.Phrase(), g.Status().PIN, g.Salt(), nonce)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.Unlock(g.keys.Proof, pinProof, nonce); err != nil {
		t.Fatalf("unlock: %v", err)
	}
}

func TestUnlockRejectsPlainPINField(t *testing.T) {
	t.Parallel()
	g, err := NewGuard(PhoneJoin)
	if err != nil {
		t.Fatal(err)
	}
	nonce := make([]byte, 16)
	_, _ = rand.Read(nonce)
	if _, err := g.Unlock(g.keys.Proof, "", nonce); err == nil {
		t.Fatal("expected missing pin proof to fail")
	}
	// A captured plaintext PIN string is not accepted as pinProof.
	if _, err := g.Unlock(g.keys.Proof, g.Status().PIN, nonce); err == nil {
		t.Fatal("plaintext PIN must not work as pinProof")
	}
	_ = hex.EncodeToString(nonce)
}

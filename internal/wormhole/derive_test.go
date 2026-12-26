package wormhole

import (
	"bytes"
	"crypto/hkdf"
	"crypto/pbkdf2"
	"crypto/sha512"
	"strings"
	"testing"
)

func TestRelayTokenMatchesPBKDF2ThenHKDF(t *testing.T) {
	const secret = "abacus-bacon-circle-dagger-echo-falcon"
	got, err := RelayToken(secret)
	if err != nil {
		t.Fatal(err)
	}
	master, err := pbkdf2.Key(sha512.New384, secret, []byte("bula-wormhole"), 210000, 48)
	if err != nil {
		t.Fatal(err)
	}
	want, err := hkdf.Key(sha512.New384, master, nil, "bula-transit-relay", 32)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) || len(got) != 32 {
		t.Fatalf("token %x", got)
	}
	raw, err := hkdf.Key(sha512.New384, []byte(secret), nil, "bula-transit-relay", 32)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(got, raw) {
		t.Fatal("relay token must not be HKDF of the raw phrase")
	}
	again, _ := RelayToken(secret)
	if !bytes.Equal(got, again) {
		t.Fatal("token is not deterministic")
	}
}

func TestPSKLabelSplit(t *testing.T) {
	if LabelRelay != "bula-transit-relay" || LabelPSK != "bula-tls-psk" {
		t.Fatalf("labels %q %q", LabelRelay, LabelPSK)
	}
	const secret = "abacus-bacon-circle-dagger-echo-falcon"
	token, err := RelayToken(secret)
	if err != nil {
		t.Fatal(err)
	}
	psk, err := TLSPSK(secret)
	if err != nil {
		t.Fatal(err)
	}
	master, err := pbkdf2.Key(sha512.New384, secret, []byte("bula-wormhole"), 210000, 48)
	if err != nil {
		t.Fatal(err)
	}
	wantPSK, err := hkdf.Key(sha512.New384, master, nil, "bula-tls-psk", 32)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(psk, wantPSK) || len(psk) != 32 {
		t.Fatalf("psk %x", psk)
	}
	raw, err := hkdf.Key(sha512.New384, []byte(secret), nil, "bula-tls-psk", 32)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(psk, raw) {
		t.Fatal("tls psk must not be HKDF of the raw phrase")
	}
	if bytes.Equal(token, psk) {
		t.Fatal("relay token and tls psk must not match")
	}
}

func TestPleaseRelayLine(t *testing.T) {
	token := bytes.Repeat([]byte{0xab}, 32)
	side := bytes.Repeat([]byte{0xcd}, 8)
	line := PleaseRelay(token, side)
	want := "please relay " + strings.Repeat("ab", 32) + " for side " + strings.Repeat("cd", 8) + "\n"
	if line != want {
		t.Fatalf("got %q", line)
	}
	if strings.Contains(line, "ready") || strings.Contains(line, "go") {
		t.Fatal("must not speak wormhole ready/go")
	}
}

func TestHelperAddr(t *testing.T) {
	got, err := HelperAddr("")
	if err != nil || got != "transit.magic-wormhole.io:4001" {
		t.Fatalf("default %q %v", got, err)
	}
	got, err = HelperAddr("tcp:relay.example:4001")
	if err != nil || got != "relay.example:4001" {
		t.Fatalf("tcp prefix %q %v", got, err)
	}
	if _, err := HelperAddr("not-a-helper"); err == nil {
		t.Fatal("accepted a helper without a port")
	}
}

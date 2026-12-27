package auth

import "testing"

func TestRequestMACDeterministic(t *testing.T) {
	g, err := NewGuard(PhoneJoin)
	if err != nil {
		t.Fatal(err)
	}
	a, err := RequestMAC(g.Phrase(), g.Salt(), "sess", 1, "GET", "/files", "after=0", "")
	if err != nil {
		t.Fatal(err)
	}
	b, err := RequestMAC(g.Phrase(), g.Salt(), "sess", 1, "GET", "/files", "after=0", "")
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Fatal("mac changed")
	}
	if a == "" {
		t.Fatal("empty mac")
	}
}

func TestAuthorizeRequestAdvancesSeq(t *testing.T) {
	g, err := NewGuard(PhoneJoin)
	if err != nil {
		t.Fatal(err)
	}
	nonce := make([]byte, 16)
	pp, err := PinProof(g.Phrase(), g.Status().PIN, g.Salt(), nonce)
	if err != nil {
		t.Fatal(err)
	}
	id, err := g.Unlock(g.keys.Proof, pp, nonce)
	if err != nil {
		t.Fatal(err)
	}
	mac, err := RequestMAC(g.Phrase(), g.Salt(), id, 1, "GET", "/device", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := g.AuthorizeRequest(id, 1, "GET", "/device", "", "", mac); err != nil {
		t.Fatal(err)
	}
	if err := g.AuthorizeRequest(id, 1, "GET", "/device", "", "", mac); err == nil {
		t.Fatal("replay should fail")
	}
}

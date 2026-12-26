package crypto

import (
	"bytes"
	"testing"
)

func TestEncryptDecryptRoundTrip(t *testing.T) {
	key := bytes.Repeat([]byte{7}, fileKeySize)
	plain := bytes.Repeat([]byte("bulla-share-"), 8000)
	var enc bytes.Buffer
	if err := EncryptStream(&enc, bytes.NewReader(plain), key); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := DecryptStream(&out, bytes.NewReader(enc.Bytes()), key); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(plain, out.Bytes()) {
		t.Fatal("round trip mismatch")
	}
}

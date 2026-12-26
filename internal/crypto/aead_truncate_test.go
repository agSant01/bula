package crypto

import (
	"bytes"
	"errors"
	"io"
	"testing"
)

func TestDecryptRejectsTruncatedStream(t *testing.T) {
	key := make([]byte, 32)
	plain := bytes.Repeat([]byte("x"), chunkSize+100)
	var sealed bytes.Buffer
	if err := EncryptStream(&sealed, bytes.NewReader(plain), key); err != nil {
		t.Fatal(err)
	}
	full := sealed.Bytes()
	firstChunk := 4 + nonceSize + chunkSize + 16

	cuts := map[string]int{
		"missing terminator":   len(full) - 4,
		"between chunks":       firstChunk,
		"after a chunk header": firstChunk + 4,
	}
	for name, cut := range cuts {
		err := DecryptStream(io.Discard, bytes.NewReader(full[:cut]), key)
		if !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Errorf("%s: got %v", name, err)
		}
	}
	if err := DecryptStream(io.Discard, bytes.NewReader(full), key); err != nil {
		t.Fatalf("complete stream: %v", err)
	}
}

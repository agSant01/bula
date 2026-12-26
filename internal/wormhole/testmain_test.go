package wormhole

import (
	"os"
	"testing"

	bcrypto "github.com/gsantiago/bula/internal/crypto"
)

func TestMain(m *testing.M) {
	bcrypto.UseFakeWrap()
	os.Exit(m.Run())
}

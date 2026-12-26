package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
)

const (
	encryptedKeyType = "BULA ENCRYPTED PRIVATE KEY"
	wrapKeyFile      = "identity.wrap"
	wrapKeySize      = 32
	wrapNonceSize    = 12
)

// wrapKey is the platform wrap (Keychain on macOS, a wrap file elsewhere).
// Tests replace it with UseFakeWrap so they never touch the real Keychain
// or treat wrap files as the machine identity.
var wrapKey = platformWrapKey

func sealPrivate(plain []byte, dir string) ([]byte, error) {
	key, err := wrapKey(dir)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, wrapNonceSize)
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return append(nonce, aead.Seal(nil, nonce, plain, []byte(encryptedKeyType))...), nil
}

func openPrivate(sealed []byte, dir string) ([]byte, error) {
	if len(sealed) < wrapNonceSize {
		return nil, fmt.Errorf("encrypted identity key is truncated")
	}
	key, err := wrapKey(dir)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce, rest := sealed[:wrapNonceSize], sealed[wrapNonceSize:]
	plain, err := aead.Open(nil, nonce, rest, []byte(encryptedKeyType))
	if err != nil {
		return nil, fmt.Errorf("encrypted identity key: %w", err)
	}
	return plain, nil
}

func fileWrapKey(dir string) ([]byte, error) {
	path := filepath.Join(dir, wrapKeyFile)
	if data, err := os.ReadFile(path); err == nil {
		if len(data) != wrapKeySize {
			return nil, fmt.Errorf("identity wrap key is the wrong size")
		}
		return data, nil
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	key := make([]byte, wrapKeySize)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, key, 0o600); err != nil {
		return nil, err
	}
	return key, nil
}

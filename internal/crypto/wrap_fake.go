package crypto

import (
	"crypto/rand"
	"path/filepath"
	"sync"
)

var (
	fakeWrapMu   sync.Mutex
	fakeWrapKeys = map[string][]byte{}
)

// UseFakeWrap makes identity wrap skip the macOS Keychain and skip wrap
// files used as the machine identity. Tests that load an identity must call
// this from TestMain, on every OS.
func UseFakeWrap() {
	wrapKey = fakeWrapKey
}

func fakeWrapKey(dir string) ([]byte, error) {
	dir = filepath.Clean(dir)
	fakeWrapMu.Lock()
	defer fakeWrapMu.Unlock()
	if key, ok := fakeWrapKeys[dir]; ok {
		out := make([]byte, len(key))
		copy(out, key)
		return out, nil
	}
	key := make([]byte, wrapKeySize)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	stored := make([]byte, wrapKeySize)
	copy(stored, key)
	fakeWrapKeys[dir] = stored
	return key, nil
}

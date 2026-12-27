package crypto

import (
	"crypto/rand"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

var (
	fakeWrapMu   sync.Mutex
	fakeWrapKeys = map[string][]byte{}
)

// UseFakeWrap makes identity wrap skip the macOS Keychain and skip wrap
// files under the data directory. Package TestMain hooks may call this too;
// init already turns it on for every go test binary (name contains ".test").
func UseFakeWrap() {
	wrapKey = fakeWrapKey
}

func init() {
	if strings.Contains(filepath.Base(os.Args[0]), ".test") {
		UseFakeWrap()
	}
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

package crypto

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMain(m *testing.M) {
	UseFakeWrap()
	os.Exit(m.Run())
}

func TestFakeWrapDoesNotWriteWrapFile(t *testing.T) {
	dir := t.TempDir()
	if _, err := LoadOrCreateIdentity(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, wrapKeyFile)); !os.IsNotExist(err) {
		t.Fatal("tests wrote identity.wrap")
	}
}

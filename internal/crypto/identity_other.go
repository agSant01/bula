//go:build !darwin

package crypto

func wrapKey(dir string) ([]byte, error) {
	return fileWrapKey(dir)
}

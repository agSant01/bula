//go:build !darwin

package crypto

func platformWrapKey(dir string) ([]byte, error) {
	return fileWrapKey(dir)
}

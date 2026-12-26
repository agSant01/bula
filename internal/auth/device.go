package auth

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const instanceFile = "instance.id"

var deviceID = regexp.MustCompile(`^[a-z]+-[a-z]+-[0-9]{4}$`)

// LoadOrCreateInstance returns this computer's ID, creating it on first use.
// It is not a secret. Connected devices still get their own ID when they sign in.
func LoadOrCreateInstance(dataDir string) (string, error) {
	path := filepath.Join(dataDir, instanceFile)
	data, err := os.ReadFile(path)
	if err == nil {
		id := strings.TrimSpace(string(data))
		if deviceID.MatchString(id) {
			return id, nil
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	id, err := randomDevice()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return "", err
	}
	return id, os.WriteFile(path, []byte(id+"\n"), 0o600)
}

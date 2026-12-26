package cloudflare

import (
	"path/filepath"
	"testing"
)

func TestFindBinaryMissingStaysBareName(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if got := findBinary("cloudflared", nil); got != "cloudflared" {
		t.Fatalf("got %q", got)
	}
	abs := filepath.Join(t.TempDir(), "missing-cloudflared")
	if got := findBinary(abs, nil); got != abs {
		t.Fatalf("absolute missing became %q", got)
	}
}

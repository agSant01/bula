package cli

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/gsantiago/bulla/internal/tunnel/cloudflare"
	"github.com/gsantiago/bulla/internal/tunnel/ngrok"
)

func TestShareProblemForBadHostname(t *testing.T) {
	err := shareProblem(cloudflare.CheckHostname("share.gsntiago.me", "gsantiago.me"))
	var p problem
	if !errors.As(err, &p) {
		t.Fatalf("got %v", err)
	}
	if !strings.Contains(p.Error(), "share.gsntiago.me.gsantiago.me") || !strings.Contains(p.Error(), "one subdomain level") {
		t.Fatalf("got\n%s", p)
	}
}

func TestShareProblemNgrokMissing(t *testing.T) {
	err := shareProblem(ngrok.ErrNotInstalled)
	var p problem
	if !errors.As(err, &p) {
		t.Fatalf("got %v", err)
	}
	if !strings.Contains(p.Error(), "PATH") || strings.Contains(p.Error(), "--local") {
		t.Fatalf("got\n%s", p)
	}
}

func TestSplitPaths(t *testing.T) {
	for line, want := range map[string][]string{
		"":                            nil,
		"a.txt  b.txt ":               {"a.txt", "b.txt"},
		`/tmp/My\ Photo\ \(1\).jpg x`: {"/tmp/My Photo (1).jpg", "x"},
		`'/tmp/My Photo.jpg' "b c"`:   {"/tmp/My Photo.jpg", "b c"},
	} {
		if got := splitPaths(line); !slices.Equal(got, want) {
			t.Errorf("%q: got %q", line, got)
		}
	}
}

//go:build noui || (!cgo && !windows)

package ui

import (
	"errors"
	"testing"

	"github.com/gsantiago/bulla/internal/config"
)

func TestRunReportsNoWindow(t *testing.T) {
	if err := Run(config.Paths{}, config.File{}); !errors.Is(err, ErrNoUI) {
		t.Fatalf("got %v", err)
	}
}

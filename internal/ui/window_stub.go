//go:build noui || (!cgo && !windows)

package ui

import "github.com/gsantiago/bula/internal/config"

// Run reports that this binary has no native window.
func Run(config.Paths, config.File) error {
	return ErrNoUI
}

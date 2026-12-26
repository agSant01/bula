//go:build !darwin && !linux && !windows

package tunnel

func extraDirs() []string { return nil }

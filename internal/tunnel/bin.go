package tunnel

import (
	"os/exec"
	"path/filepath"
	"runtime"
)

// ExtraDirs are where installers put cloudflared and ngrok when PATH does
// not include them, such as a Mac app opened from Finder.
func ExtraDirs() []string {
	return extraDirs()
}

// LookExtra returns the first executable named name in dirs, or "".
func LookExtra(name string, dirs []string) string {
	if filepath.Base(name) != name {
		return ""
	}
	for _, dir := range dirs {
		for _, cand := range exeNames(name) {
			if path, err := exec.LookPath(filepath.Join(dir, cand)); err == nil {
				return path
			}
		}
	}
	return ""
}

func exeNames(name string) []string {
	if runtime.GOOS != "windows" || filepath.Ext(name) != "" {
		return []string{name}
	}
	return []string{name + ".exe", name}
}

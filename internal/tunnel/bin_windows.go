package tunnel

import (
	"os"
	"path/filepath"
)

func extraDirs() []string {
	var dirs []string
	add := func(parts ...string) {
		dirs = append(dirs, filepath.Join(parts...))
	}
	if pf := os.Getenv("ProgramFiles"); pf != "" {
		add(pf, "cloudflared")
		add(pf, "ngrok")
	}
	if pf := os.Getenv("ProgramFiles(x86)"); pf != "" {
		add(pf, "cloudflared")
		add(pf, "ngrok")
	}
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		add(local, "cloudflared")
		add(local, "ngrok")
		add(local, "Microsoft", "WinGet", "Links")
		add(local, "Programs", "cloudflared")
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		add(home, "scoop", "shims")
		add(home, ".local", "bin")
	}
	if pd := os.Getenv("ProgramData"); pd != "" {
		add(pd, "chocolatey", "bin")
	}
	return dirs
}

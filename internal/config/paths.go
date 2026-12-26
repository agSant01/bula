package config

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	appName       = "bula"
	legacyAppName = "bulla"
)

// Source describes how the home layout was chosen.
type Source string

const (
	SourceXDG      Source = "XDG"
	SourceAppData  Source = "AppData"
	SourceBulaHome Source = "BULA_HOME"
	SourceFlagHome Source = "--home"
)

// Paths holds the resolved Bula directories.
type Paths struct {
	Source  Source
	Home    string
	Config  string
	Data    string
	State   string
	Cache   string
	Runtime string
}

// Resolve selects XDG directories unless --home or BULA_HOME is set.
// flagHome wins over the environment. An empty flagHome means unset.
func Resolve(flagHome string) (Paths, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Paths{}, fmt.Errorf("resolve home: %w", err)
	}

	if flagHome != "" {
		return homeLayout(SourceFlagHome, expandHome(flagHome, home)), nil
	}
	if env := strings.TrimSpace(os.Getenv("BULA_HOME")); env != "" {
		return homeLayout(SourceBulaHome, expandHome(env, home)), nil
	}
	if env := strings.TrimSpace(os.Getenv("BULLA_HOME")); env != "" {
		return homeLayout(SourceBulaHome, expandHome(env, home)), nil
	}
	if runtime.GOOS == "windows" {
		return appDataLayout(home), nil
	}
	return xdgLayout(home), nil
}

func homeLayout(source Source, root string) Paths {
	root = filepath.Clean(root)
	return Paths{
		Source:  source,
		Home:    root,
		Config:  filepath.Join(root, "config"),
		Data:    filepath.Join(root, "data"),
		State:   filepath.Join(root, "state"),
		Cache:   filepath.Join(root, "cache"),
		Runtime: filepath.Join(root, "runtime"),
	}
}

func appDataLayout(userHome string) Paths {
	configRoot := envOr("APPDATA", filepath.Join(userHome, "AppData", "Roaming"))
	local := envOr("LOCALAPPDATA", filepath.Join(userHome, "AppData", "Local"))
	return Paths{
		Source:  SourceAppData,
		Config:  filepath.Join(configRoot, appName),
		Data:    filepath.Join(local, appName, "data"),
		State:   filepath.Join(local, appName, "state"),
		Cache:   filepath.Join(local, appName, "cache"),
		Runtime: filepath.Join(local, appName, "runtime"),
	}
}

func xdgLayout(userHome string) Paths {
	configRoot := envOr("XDG_CONFIG_HOME", filepath.Join(userHome, ".config"))
	dataRoot := envOr("XDG_DATA_HOME", filepath.Join(userHome, ".local", "share"))
	stateRoot := envOr("XDG_STATE_HOME", filepath.Join(userHome, ".local", "state"))
	cacheRoot := envOr("XDG_CACHE_HOME", filepath.Join(userHome, ".cache"))

	runtimeRoot := strings.TrimSpace(os.Getenv("XDG_RUNTIME_DIR"))
	runtime := filepath.Join(stateRoot, appName, "runtime")
	if runtimeRoot != "" {
		runtime = filepath.Join(runtimeRoot, appName)
	}

	return Paths{
		Source:  SourceXDG,
		Config:  filepath.Join(configRoot, appName),
		Data:    filepath.Join(dataRoot, appName),
		State:   filepath.Join(stateRoot, appName),
		Cache:   filepath.Join(cacheRoot, appName),
		Runtime: runtime,
	}
}

// TunnelYAML is the lasting named-tunnel ingress file in the config directory.
func (p Paths) TunnelYAML() string {
	return filepath.Join(p.Config, "bula.yml")
}

// Ensure creates the resolved directories with private permissions.
func (p Paths) Ensure() error {
	if p.Source == SourceXDG {
		if err := p.migrateLegacyXDG(); err != nil {
			return err
		}
	}
	for _, dir := range []string{p.Config, p.Data, p.State, p.Cache, p.Runtime} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("create %s: %w", dir, err)
		}
	}
	return nil
}

// migrateLegacyXDG moves ~/.config/bulla (and the other XDG bulla dirs) to
// bula when the new directory is not there yet.
func (p Paths) migrateLegacyXDG() error {
	for _, dir := range []string{p.Config, p.Data, p.State, p.Cache} {
		legacy := filepath.Join(filepath.Dir(dir), legacyAppName)
		if err := renameIfMissing(legacy, dir); err != nil {
			return fmt.Errorf("migrate %s: %w", dir, err)
		}
	}
	return nil
}

func renameIfMissing(legacy, next string) error {
	if _, err := os.Stat(next); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	if _, err := os.Stat(legacy); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if err := os.MkdirAll(filepath.Dir(next), 0o700); err != nil {
		return err
	}
	return os.Rename(legacy, next)
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func expandHome(path, userHome string) string {
	if path == "~" {
		return userHome
	}
	if strings.HasPrefix(path, "~/") {
		return filepath.Join(userHome, path[2:])
	}
	return path
}

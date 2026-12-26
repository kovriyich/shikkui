// Package state resolves the three-tier shikkui filesystem layout:
// read-only pkgshare defaults, user overrides under XDG config, and runtime
// state under XDG state.
package state

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	// ShareEnv overrides the pkgshare defaults directory.
	ShareEnv = "SHIKKUI_SHARE_DIR"
	// HomeEnv selects the user's home directory for XDG fallbacks and TCC roots.
	HomeEnv = "HOME"
	// ConfigEnv overrides the XDG base directory for user configuration.
	ConfigEnv = "XDG_CONFIG_HOME"
	// StateEnv overrides the XDG base directory for runtime state.
	StateEnv = "XDG_STATE_HOME"
)

const appName = "shikkui"

// Paths holds canonical absolute paths for all managed shikkui tiers.
type Paths struct {
	shareDir       string
	configDir      string
	stateDir       string
	homeDir        string
	protectedRoots []string
}

// Resolve computes the tier directories for the current environment.
// ShareDir comes from the pkgshare resolver, ConfigDir and StateDir follow
// XDG with relative values ignored. Tier 2 and Tier 3 paths are rejected when
// they fall inside a TCC-protected directory.
func Resolve(getenv func(string) string, cwd, exePath string) (Paths, error) {
	if getenv == nil {
		getenv = os.Getenv
	}

	shareDir, err := FindShareDir(getenv, cwd, exePath)
	if err != nil {
		return Paths{}, err
	}

	paths, err := ResolveUser(getenv)
	if err != nil {
		return Paths{}, err
	}
	paths.shareDir = shareDir
	return paths, nil
}

// ResolveUser computes only the user-owned tiers (ConfigDir and StateDir)
// from HOME and XDG settings, applying the same symlink and TCC guards as
// Resolve. ShareDir is left empty so recovery commands work without pkgshare.
func ResolveUser(getenv func(string) string) (Paths, error) {
	if getenv == nil {
		getenv = os.Getenv
	}

	home := strings.TrimSpace(getenv(HomeEnv))
	if home == "" {
		return Paths{}, errors.New("HOME is not set")
	}
	if !filepath.IsAbs(home) {
		return Paths{}, fmt.Errorf("HOME must be absolute: %q", home)
	}
	resolvedHome, err := resolvePath(home)
	if err != nil {
		return Paths{}, err
	}
	home = resolvedHome

	configBase, err := xdgBase(getenv(ConfigEnv), home, ".config")
	if err != nil {
		return Paths{}, err
	}
	stateBase, err := xdgBase(getenv(StateEnv), home, filepath.Join(".local", "state"))
	if err != nil {
		return Paths{}, err
	}

	configDir, err := resolvePath(joinComponent(configBase, appName))
	if err != nil {
		return Paths{}, err
	}
	stateDir, err := resolvePath(joinComponent(stateBase, appName))
	if err != nil {
		return Paths{}, err
	}

	roots, err := protectedRoots(home)
	if err != nil {
		return Paths{}, err
	}
	if err := validateAgainstRoots(configDir, roots); err != nil {
		return Paths{}, fmt.Errorf("config dir: %w", err)
	}
	if err := validateAgainstRoots(stateDir, roots); err != nil {
		return Paths{}, fmt.Errorf("state dir: %w", err)
	}

	return Paths{
		configDir:      configDir,
		stateDir:       stateDir,
		homeDir:        home,
		protectedRoots: roots,
	}, nil
}

// FindShareDir locates the shikkui pkgshare directory using the precedence
// SHIKKUI_SHARE_DIR override, symlink-resolved <exeDir>/../share/shikkui with a
// share marker, then the cwd development fallback with a share marker.
func FindShareDir(getenv func(string) string, cwd, exePath string) (string, error) {
	if getenv == nil {
		getenv = os.Getenv
	}

	if override := strings.TrimSpace(getenv(ShareEnv)); override != "" {
		if !filepath.IsAbs(override) {
			if strings.TrimSpace(cwd) == "" {
				if wd, err := os.Getwd(); err == nil {
					cwd = wd
				}
			}
			if strings.TrimSpace(cwd) != "" {
				override = joinComponent(cwd, override)
			}
		}
		dir, err := resolvePath(override)
		if err != nil {
			return "", err
		}
		info, err := os.Stat(dir)
		if err != nil || !info.IsDir() {
			return "", fmt.Errorf("%s %q does not exist", ShareEnv, override)
		}
		return dir, nil
	}

	if strings.TrimSpace(exePath) != "" {
		resolvedExe := exePath
		if resolved, err := filepath.EvalSymlinks(exePath); err == nil {
			resolvedExe = resolved
		}
		candidate := filepath.Clean(filepath.Join(filepath.Dir(resolvedExe), "..", "share", appName))
		if hasShareMarker(candidate) {
			if resolved, err := filepath.EvalSymlinks(candidate); err == nil {
				return filepath.Clean(resolved), nil
			}
			return candidate, nil
		}
	}

	if strings.TrimSpace(cwd) != "" && hasShareMarker(cwd) {
		return resolvePath(cwd)
	}

	return "", errors.New("cannot locate shikkui share directory")
}

// ShareDir returns the canonical Tier 1 pkgshare directory.
func (p Paths) ShareDir() string { return p.shareDir }

// ConfigDir returns the canonical Tier 2 user configuration directory.
func (p Paths) ConfigDir() string { return p.configDir }

// StateDir returns the canonical Tier 3 runtime state directory.
func (p Paths) StateDir() string { return p.stateDir }

// HomeDir returns the canonical user home directory used to resolve tiers.
func (p Paths) HomeDir() string { return p.homeDir }

// ConfigPath joins path elements beneath the Tier 2 configuration directory.
func (p Paths) ConfigPath(elem ...string) string {
	parts := append([]string{p.configDir}, elem...)
	return filepath.Join(parts...)
}

// StatePath joins path elements beneath the Tier 3 state directory.
func (p Paths) StatePath(elem ...string) string {
	parts := append([]string{p.stateDir}, elem...)
	return filepath.Join(parts...)
}

// CurrentDir returns the directory holding the active theme and menu snapshot.
func (p Paths) CurrentDir() string {
	return p.StatePath("current")
}

func xdgBase(value, home, fallback string) (string, error) {
	value = strings.TrimSpace(value)
	if value != "" && filepath.IsAbs(value) {
		return resolvePath(value)
	}
	return filepath.Join(home, fallback), nil
}

func hasShareMarker(dir string) bool {
	markers := []string{
		filepath.Join("default", "compat-matrix.json"),
		filepath.Join("upstream", "lock.json"),
	}
	for _, marker := range markers {
		info, err := os.Stat(filepath.Join(dir, marker))
		if err == nil && !info.IsDir() {
			return true
		}
	}
	return false
}

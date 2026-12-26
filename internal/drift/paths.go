package drift

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/kovriyich/shikkui/internal/state"
)

func validateRel(rel string) error {
	if rel == "" {
		return errors.New("relative path must not be empty")
	}
	if strings.ContainsRune(rel, 0) {
		return errors.New("relative path contains NUL")
	}
	if filepath.IsAbs(rel) || strings.HasPrefix(rel, "/") || strings.Contains(rel, "\\") {
		return fmt.Errorf("relative path must not be absolute: %q", rel)
	}
	if filepath.Clean(rel) != rel {
		return fmt.Errorf("relative path is not clean: %q", rel)
	}
	for _, part := range strings.Split(rel, "/") {
		if part == "" || part == "." || part == ".." {
			return fmt.Errorf("invalid relative path segment in %q", rel)
		}
	}
	return nil
}

func resolveAllowMissing(path string) (string, error) {
	return state.ResolvePath(path)
}

func ensureChild(root, candidate string) error {
	rootResolved, err := resolveAllowMissing(root)
	if err != nil {
		return err
	}
	candResolved, err := resolveAllowMissing(candidate)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(rootResolved, candResolved)
	if err != nil {
		return err
	}
	if rel == "." || rel == "" || rel == ".." || filepath.IsAbs(rel) || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("path %q escapes %q", candidate, root)
	}
	return nil
}

// ResolveConfigPath resolves a refresh-config argument against ConfigDir and
// validates TCC and traversal rules.
func ResolveConfigPath(paths state.Paths, arg string) (string, error) {
	if strings.TrimSpace(arg) == "" {
		return "", errors.New("config path must not be empty")
	}
	if strings.ContainsRune(arg, 0) {
		return "", errors.New("config path contains NUL")
	}
	var resolved string
	if filepath.IsAbs(arg) {
		canonical, err := state.ResolvePath(arg)
		if err != nil {
			return "", err
		}
		resolved = canonical
	} else {
		joined := filepath.Join(paths.ConfigDir(), arg)
		if err := ensureChild(paths.ConfigDir(), joined); err != nil {
			return "", fmt.Errorf("config path escapes %s: %w", paths.ConfigDir(), err)
		}
		canonical, err := state.ResolvePath(joined)
		if err != nil {
			return "", err
		}
		if err := ensureChild(paths.ConfigDir(), canonical); err != nil {
			return "", fmt.Errorf("config path escapes %s: %w", paths.ConfigDir(), err)
		}
		resolved = canonical
	}
	if err := paths.ValidateManagedPath(resolved); err != nil {
		return "", err
	}
	return resolved, nil
}

// BackupRel derives a containment-safe relative path for Tier 3 backups:
// validated templateRel when clean, otherwise home/<rel> or abs/<rel>.
func BackupRel(paths state.Paths, templateRel, target string) (string, error) {
	if templateRel != "" && validateRel(templateRel) == nil {
		return templateRel, nil
	}
	home := strings.TrimSpace(paths.HomeDir())
	targetClean := filepath.Clean(target)
	if home != "" && filepath.IsAbs(targetClean) {
		homeClean := filepath.Clean(home)
		if resolved, err := resolveAllowMissing(homeClean); err == nil {
			homeClean = resolved
		}
		if resolved, err := resolveAllowMissing(targetClean); err == nil {
			targetClean = resolved
		}
		if rel, err := filepath.Rel(homeClean, targetClean); err == nil && rel != "." && !filepath.IsAbs(rel) && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			candidate := filepath.Join("home", rel)
			if err := validateRel(candidate); err != nil {
				return "", err
			}
			return candidate, nil
		}
		candidate := filepath.Join("abs", strings.TrimPrefix(targetClean, string(filepath.Separator)))
		if err := validateRel(candidate); err != nil {
			return "", err
		}
		return candidate, nil
	}
	return "", fmt.Errorf("cannot derive backup path for %q", target)
}

func atomicWriteFile(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if mode == 0 {
		mode = 0o644
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

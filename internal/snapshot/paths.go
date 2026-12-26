package snapshot

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/kovriyich/shikkui/internal/state"
)

const (
	stateManifest    = "manifest.json"
	stateDrift       = "drift.json"
	stateSnapshots   = "snapshots"
	stateBackups     = "backups"
	snapshotFile     = "snapshot.json"
	filesDir         = "files"
	defaultsDir      = "defaults"
	brewBaselineFile = "baseline.Brewfile"
)

func validateToken(name string) error {
	if name == "" {
		return errors.New("name must not be empty")
	}
	if name == "." || name == ".." {
		return fmt.Errorf("invalid name %q", name)
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		ok := c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-'
		if !ok {
			return fmt.Errorf("name %q contains invalid character %q", name, c)
		}
	}
	return nil
}

func validateSnapshotID(id string) error {
	return validateToken(id)
}

func validateSafeDomain(domain string) error {
	return validateToken(domain)
}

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

func atomicCopyFile(src, dst string, mode os.FileMode) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if mode == 0 {
		if info, err := os.Stat(src); err == nil {
			mode = info.Mode().Perm()
		}
	}
	return atomicWriteFile(dst, data, mode)
}

func fileExists(path string) (bool, error) {
	info, err := os.Lstat(path)
	if err == nil {
		_ = info
		return true, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return false, err
}

// HomeRelative derives a deterministic, containment-safe relative path beneath
// a tier directory: home/<rel-from-home> or abs/<rel-from-root>.
func HomeRelative(home, target string) (string, error) {
	if homedir := strings.TrimSpace(home); homedir != "" {
		homeClean := filepath.Clean(homedir)
		targetClean := filepath.Clean(target)
		if !filepath.IsAbs(targetClean) {
			return "", fmt.Errorf("target path must be absolute: %q", target)
		}
		if resolved, err := resolveAllowMissing(homeClean); err == nil {
			homeClean = resolved
		}
		if resolved, err := resolveAllowMissing(targetClean); err == nil {
			targetClean = resolved
		}
		if rel, err := filepath.Rel(homeClean, targetClean); err == nil && rel != "." && !filepath.IsAbs(rel) && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return filepath.Join("home", rel), nil
		}
		trimmed := strings.TrimPrefix(targetClean, string(filepath.Separator))
		return filepath.Join("abs", trimmed), nil
	}
	return "", fmt.Errorf("cannot derive relative path for %q", target)
}

// ValidateBackupTemplateRel checks that a template_rel may be used as a
// Tier 3 backup relative path.
func ValidateBackupTemplateRel(rel string) error {
	return validateRel(rel)
}

func removeEmptyDirs(root string) error {
	info, err := os.Lstat(root)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		child := filepath.Join(root, entry.Name())
		if entry.IsDir() && entry.Type()&os.ModeSymlink == 0 {
			if err := removeEmptyDirs(child); err != nil {
				return err
			}
		}
	}
	entries, err = os.ReadDir(root)
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		return os.Remove(root)
	}
	return nil
}

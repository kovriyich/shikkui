package state

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ErrProtectedPath reports a candidate path inside a TCC-protected directory.
var ErrProtectedPath = errors.New("path is inside a TCC-protected directory")

var errTooManySymlinks = errors.New("too many symlinks while resolving path")

const maxSymlinkDepth = 40

// ValidateManagedPath rejects paths inside ~/Documents, ~/Desktop, or
// ~/Downloads using the process HOME environment variable. It resolves
// symlinks component by component and folds ASCII case.
func ValidateManagedPath(path string) error {
	home := strings.TrimSpace(os.Getenv(HomeEnv))
	if home == "" {
		return errors.New("HOME is not set")
	}
	if !filepath.IsAbs(home) {
		return fmt.Errorf("HOME must be absolute: %q", home)
	}
	resolvedHome, err := resolvePath(home)
	if err != nil {
		return err
	}
	roots, err := protectedRoots(resolvedHome)
	if err != nil {
		return err
	}
	return validateAgainstRoots(path, roots)
}

// ValidateManagedPath rejects paths inside TCC-protected directories resolved
// from the HOME used when these Paths were created.
func (p Paths) ValidateManagedPath(path string) error {
	roots := p.protectedRoots
	if len(roots) == 0 && p.homeDir != "" {
		var err error
		roots, err = protectedRoots(p.homeDir)
		if err != nil {
			return err
		}
	}
	if len(roots) == 0 {
		home := strings.TrimSpace(os.Getenv(HomeEnv))
		if home == "" || !filepath.IsAbs(home) {
			return errors.New("HOME is not set or not absolute")
		}
		resolvedHome, err := resolvePath(home)
		if err != nil {
			return err
		}
		roots, err = protectedRoots(resolvedHome)
		if err != nil {
			return err
		}
	}
	return validateAgainstRoots(path, roots)
}

func protectedRoots(home string) ([]string, error) {
	names := []string{"Documents", "Desktop", "Downloads"}
	roots := make([]string, 0, len(names))
	for _, name := range names {
		root, err := resolvePath(joinComponent(home, name))
		if err != nil {
			return nil, err
		}
		roots = append(roots, root)
	}
	return roots, nil
}

func validateAgainstRoots(path string, roots []string) error {
	candidate, err := resolvePath(path)
	if err != nil {
		return fmt.Errorf("resolve managed path: %w", err)
	}
	folded := foldASCII(candidate)
	for _, root := range roots {
		foldedRoot := foldASCII(root)
		if folded == foldedRoot || strings.HasPrefix(folded, foldedRoot+string(filepath.Separator)) {
			return fmt.Errorf("%w: %s", ErrProtectedPath, candidate)
		}
	}
	return nil
}

// ResolvePath canonicalizes a filesystem path component-by-component,
// expanding symlinks (including dangling ones) and normalizing missing
// trailing components without requiring them to exist.
func ResolvePath(path string) (string, error) {
	return resolvePath(path)
}

func resolvePath(path string) (string, error) {
	if path == "" {
		wd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		path = wd
	}
	if !isAbsPath(path) {
		wd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		if !isAbsPath(wd) {
			return "", fmt.Errorf("working directory is not absolute: %q", wd)
		}
		path = joinComponent(wd, path)
	}
	root, pending := splitAbsolute(path)
	return resolvePending(path, root, pending)
}

func resolvePending(original, root string, pending []string) (string, error) {
	cur := root
	symlinks := 0
	for len(pending) > 0 {
		comp := pending[0]
		pending = pending[1:]
		switch comp {
		case "", ".":
			continue
		case "..":
			cur = parentPath(cur)
			continue
		}

		candidate := joinComponent(cur, comp)
		info, err := os.Lstat(candidate)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				cur = candidate
				continue
			}
			return "", fmt.Errorf("lstat %q: %w", candidate, err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			symlinks++
			if symlinks > maxSymlinkDepth {
				return "", fmt.Errorf("resolve %q: %w", original, errTooManySymlinks)
			}
			target, err := os.Readlink(candidate)
			if err != nil {
				return "", fmt.Errorf("readlink %q: %w", candidate, err)
			}
			if isAbsPath(target) {
				newRoot, targetParts := splitAbsolute(target)
				cur = newRoot
				pending = append(targetParts, pending...)
			} else {
				pending = append(splitComponents(target), pending...)
			}
			continue
		}
		cur = candidate
	}
	return cur, nil
}

func splitAbsolute(path string) (string, []string) {
	vol := filepath.VolumeName(path)
	rest := strings.TrimPrefix(path, vol)
	sep := string(filepath.Separator)
	rest = strings.TrimPrefix(rest, sep)
	root := vol + sep
	return root, splitComponents(rest)
}

func splitComponents(path string) []string {
	raw := strings.Split(path, string(filepath.Separator))
	parts := make([]string, 0, len(raw))
	for _, part := range raw {
		if part == "" || part == "." {
			continue
		}
		parts = append(parts, part)
	}
	return parts
}

func isAbsPath(path string) bool {
	return filepath.IsAbs(path) || filepath.VolumeName(path) != ""
}

func joinComponent(base, comp string) string {
	sep := string(filepath.Separator)
	if strings.HasSuffix(base, sep) {
		return base + comp
	}
	return base + sep + comp
}

func parentPath(path string) string {
	sep := string(filepath.Separator)
	if path == sep || path == "" {
		return path
	}
	trimmed := strings.TrimSuffix(path, sep)
	idx := strings.LastIndex(trimmed, sep)
	if idx < 0 {
		return path
	}
	if idx == 0 {
		return sep
	}
	return trimmed[:idx]
}

func foldASCII(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + ('a' - 'A')
		}
	}
	return string(b)
}

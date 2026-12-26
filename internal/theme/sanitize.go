// Package theme implements theme source validation, security sanitization,
// and theme generation for shikkui.
package theme

import (
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unicode"
)

// ViolationKind classifies a security_denylist violation in a theme source.
type ViolationKind string

const (
	// ViolationSymlink is a symlink of any kind (file, directory, or dangling).
	ViolationSymlink ViolationKind = "symlink"
	// ViolationExecutable is a file with any executable bit set.
	ViolationExecutable ViolationKind = "executable"
	// ViolationDeniedFile is an entry whose basename is on the denylist.
	ViolationDeniedFile ViolationKind = "denied_file"
	// ViolationGitDir is a .git directory or gitfile at any depth.
	ViolationGitDir ViolationKind = "git_dir"
)

// Violation describes a single denied or stripped item in a theme source.
type Violation struct {
	RelPath string
	Kind    ViolationKind
	Reason  string
}

// SanitizeReport records which files were staged and which items were rejected.
type SanitizeReport struct {
	Copied     []string    // relative paths copied into dstDir
	Violations []Violation // denied/stripped/rejected items
}

var deniedFilenames = map[string]bool{
	"alacritty.toml": true,
	"foot.ini":       true,
	"ghostty.conf":   true,
	"kitty.conf":     true,
	"vscode.json":    true,
}

// IsDeniedFilename reports whether a file basename is forbidden by
// INSTALLED_THEME_DENIED (case-insensitive for macOS APFS safety): *.lua,
// alacritty.toml, foot.ini, ghostty.conf, kitty.conf, vscode.json.
func IsDeniedFilename(name string) bool {
	lower := strings.ToLower(name)
	if strings.HasSuffix(lower, ".lua") {
		return true
	}
	return deniedFilenames[lower]
}

// AuditDir recursively scans root without following symlinks and returns every
// security_denylist violation: symlinks, executable files, denied filenames at
// any depth, and .git entries.
func AuditDir(root string) ([]Violation, error) {
	rootPath, err := cleanDirPath("audit root", root)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(rootPath)
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("audit root %q is a symlink", root)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("audit root %q is not a directory", root)
	}

	var violations []Violation
	if err := auditTree(rootPath, "", &violations); err != nil {
		return nil, err
	}
	return violations, nil
}

func auditTree(dir, rel string, violations *[]Violation) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		childRel := joinRel(rel, name)
		childPath := filepath.Join(dir, name)

		info, err := os.Lstat(childPath)
		if err != nil {
			return err
		}

		if info.Mode()&os.ModeSymlink != 0 {
			*violations = append(*violations, Violation{
				RelPath: childRel,
				Kind:    ViolationSymlink,
				Reason:  "symlinks are not allowed in theme sources",
			})
			continue
		}

		if strings.EqualFold(name, ".git") {
			*violations = append(*violations, Violation{
				RelPath: childRel,
				Kind:    ViolationGitDir,
				Reason:  ".git entries are not allowed in theme sources",
			})
			continue
		}

		if info.IsDir() {
			if IsDeniedFilename(name) {
				*violations = append(*violations, Violation{
					RelPath: childRel,
					Kind:    ViolationDeniedFile,
					Reason:  "directory name is denied by INSTALLED_THEME_DENIED",
				})
				continue
			}
			if err := auditTree(childPath, childRel, violations); err != nil {
				return err
			}
			continue
		}

		if !info.Mode().IsRegular() {
			*violations = append(*violations, Violation{
				RelPath: childRel,
				Kind:    ViolationDeniedFile,
				Reason:  "unsupported file type is not allowed in theme sources",
			})
			continue
		}
		if IsDeniedFilename(name) {
			*violations = append(*violations, Violation{
				RelPath: childRel,
				Kind:    ViolationDeniedFile,
				Reason:  "filename is denied by INSTALLED_THEME_DENIED",
			})
		}
		if info.Mode().Perm()&0o111 != 0 {
			*violations = append(*violations, Violation{
				RelPath: childRel,
				Kind:    ViolationExecutable,
				Reason:  "executable files are not allowed in theme sources",
			})
		}
	}
	return nil
}

// StageSanitized recursively copies allowed regular non-executable files from
// srcDir into dstDir, stripping symlinks, executable files, denied filenames,
// and .git entries at any depth. Regular files are written with mode 0644 and
// directories with mode 0755. It returns an error if srcDir itself is a
// symlink or does not exist, or if dstDir overlaps srcDir, is a symlink,
// is not an empty directory when present, or appears during staging.
func StageSanitized(srcDir, dstDir string) (SanitizeReport, error) {
	srcPath, err := cleanDirPath("source", srcDir)
	if err != nil {
		return SanitizeReport{}, err
	}
	srcInfo, err := os.Lstat(srcPath)
	if err != nil {
		return SanitizeReport{}, err
	}
	if srcInfo.Mode()&os.ModeSymlink != 0 {
		return SanitizeReport{}, fmt.Errorf("source %q is a symlink", srcDir)
	}
	if !srcInfo.IsDir() {
		return SanitizeReport{}, fmt.Errorf("source %q is not a directory", srcDir)
	}

	dstPath, err := cleanDirPath("destination", dstDir)
	if err != nil {
		return SanitizeReport{}, err
	}
	if err := validateDestinationPath(dstPath); err != nil {
		return SanitizeReport{}, err
	}
	if err := ensureNoOverlap(srcInfo, srcPath, dstPath); err != nil {
		return SanitizeReport{}, err
	}
	dstExists, err := inspectDestination(dstPath)
	if err != nil {
		return SanitizeReport{}, err
	}

	parent := filepath.Dir(dstPath)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return SanitizeReport{}, err
	}
	tempDir, err := os.MkdirTemp(parent, "."+filepath.Base(dstPath)+".shikkui-stage-*")
	if err != nil {
		return SanitizeReport{}, err
	}
	if err := prepareStageDir(tempDir); err != nil {
		_ = os.RemoveAll(tempDir)
		return SanitizeReport{}, err
	}

	var report SanitizeReport
	if err := stageTree(srcPath, tempDir, "", &report); err != nil {
		_ = os.RemoveAll(tempDir)
		return SanitizeReport{}, err
	}

	if dstExists {
		exists, err := inspectDestination(dstPath)
		if err != nil {
			_ = os.RemoveAll(tempDir)
			return SanitizeReport{}, err
		}
		if !exists {
			_ = os.RemoveAll(tempDir)
			return SanitizeReport{}, fmt.Errorf("destination %q disappeared during staging", dstDir)
		}
		if err := os.Remove(dstPath); err != nil {
			_ = os.RemoveAll(tempDir)
			return SanitizeReport{}, err
		}
	} else if _, err := os.Lstat(dstPath); err == nil {
		_ = os.RemoveAll(tempDir)
		return SanitizeReport{}, fmt.Errorf("destination %q appeared during staging", dstDir)
	} else if !errors.Is(err, os.ErrNotExist) {
		_ = os.RemoveAll(tempDir)
		return SanitizeReport{}, err
	}

	if err := os.Rename(tempDir, dstPath); err != nil {
		_ = os.RemoveAll(tempDir)
		return SanitizeReport{}, err
	}
	return report, nil
}

func stageTree(srcDir, dstDir, rel string, report *SanitizeReport) error {
	entries, err := os.ReadDir(srcDir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		childRel := joinRel(rel, name)
		srcPath := filepath.Join(srcDir, name)

		info, err := os.Lstat(srcPath)
		if err != nil {
			return err
		}

		if info.Mode()&os.ModeSymlink != 0 {
			report.Violations = append(report.Violations, Violation{
				RelPath: childRel,
				Kind:    ViolationSymlink,
				Reason:  "symlinks are stripped from staged theme sources",
			})
			continue
		}

		if strings.EqualFold(name, ".git") {
			report.Violations = append(report.Violations, Violation{
				RelPath: childRel,
				Kind:    ViolationGitDir,
				Reason:  ".git entries are stripped from staged theme sources",
			})
			continue
		}

		if info.IsDir() {
			if IsDeniedFilename(name) {
				report.Violations = append(report.Violations, Violation{
					RelPath: childRel,
					Kind:    ViolationDeniedFile,
					Reason:  "directory name is denied by INSTALLED_THEME_DENIED",
				})
				continue
			}
			dstPath := filepath.Join(dstDir, name)
			if err := createStageDir(dstPath); err != nil {
				return err
			}
			if err := stageTree(srcPath, dstPath, childRel, report); err != nil {
				return err
			}
			continue
		}

		if !info.Mode().IsRegular() {
			report.Violations = append(report.Violations, Violation{
				RelPath: childRel,
				Kind:    ViolationDeniedFile,
				Reason:  "unsupported file type is stripped from staged theme sources",
			})
			continue
		}

		denied := IsDeniedFilename(name)
		executable := info.Mode().Perm()&0o111 != 0
		if denied {
			report.Violations = append(report.Violations, Violation{
				RelPath: childRel,
				Kind:    ViolationDeniedFile,
				Reason:  "filename is denied by INSTALLED_THEME_DENIED",
			})
		}
		if executable {
			report.Violations = append(report.Violations, Violation{
				RelPath: childRel,
				Kind:    ViolationExecutable,
				Reason:  "executable files are stripped from staged theme sources",
			})
		}
		if denied || executable {
			continue
		}

		dstPath := filepath.Join(dstDir, name)
		if err := copyRegularFile(srcPath, dstPath); err != nil {
			return err
		}
		report.Copied = append(report.Copied, childRel)
	}
	return nil
}

func joinRel(parent, name string) string {
	if parent == "" {
		return name
	}
	return parent + "/" + name
}

func cleanDirPath(label, path string) (string, error) {
	if path == "" {
		return "", fmt.Errorf("%s path is empty", label)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("resolve %s path %q: %w", label, path, err)
	}
	return abs, nil
}

func validateDestinationPath(dstPath string) error {
	if filepath.Dir(dstPath) == dstPath {
		return fmt.Errorf("destination %q must not be a filesystem root", dstPath)
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	if dstPath == cwd {
		return fmt.Errorf("destination %q must not be the current working directory", dstPath)
	}
	cwdInfo, cwdErr := os.Stat(cwd)
	dstInfo, dstErr := os.Stat(dstPath)
	if cwdErr == nil && dstErr == nil && os.SameFile(cwdInfo, dstInfo) {
		return fmt.Errorf("destination %q must not be the current working directory", dstPath)
	}
	return nil
}

func ensureNoOverlap(srcInfo os.FileInfo, srcDir, dstDir string) error {
	srcCanon, err := canonicalPath(srcDir)
	if err != nil {
		return err
	}
	dstCanon, err := canonicalPath(dstDir)
	if err != nil {
		return err
	}
	if pathWithinOrEqual(srcCanon, dstCanon) {
		return fmt.Errorf("destination %q overlaps source %q", dstDir, srcDir)
	}
	for _, candidate := range []string{dstDir, dstCanon} {
		overlaps, err := overlapsByInode(srcInfo, candidate)
		if err != nil {
			return err
		}
		if overlaps {
			return fmt.Errorf("destination %q overlaps source %q", dstDir, srcDir)
		}
	}
	return nil
}

func pathWithinOrEqual(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

func overlapsByInode(srcInfo os.FileInfo, path string) (bool, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return false, err
	}
	cur := filepath.Clean(abs)
	for {
		info, err := os.Stat(cur)
		if err == nil {
			if os.SameFile(info, srcInfo) {
				return true, nil
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return false, err
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return false, nil
		}
		cur = parent
	}
}

func canonicalPath(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	var suffix []string
	cur := abs
	for {
		resolved, err := filepath.EvalSymlinks(cur)
		if err == nil {
			parts := append([]string{resolved}, suffix...)
			return filepath.Join(parts...), nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return abs, nil
		}
		suffix = append([]string{filepath.Base(cur)}, suffix...)
		cur = parent
	}
}

func inspectDestination(path string) (bool, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return false, fmt.Errorf("destination %q is a symlink", path)
	}
	if !info.IsDir() {
		return false, fmt.Errorf("destination %q is not a directory", path)
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return false, err
	}
	if len(entries) != 0 {
		return false, fmt.Errorf("destination %q is not empty", path)
	}
	return true, nil
}

func prepareStageDir(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("stage directory %q is a symlink", path)
	}
	if !info.IsDir() {
		return fmt.Errorf("stage directory %q is not a directory", path)
	}
	return os.Chmod(path, 0o755)
}

func createStageDir(path string) error {
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("destination path %q already exists", path)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Mkdir(path, 0o755); err != nil {
		return err
	}
	return os.Chmod(path, 0o755)
}

func copyRegularFile(src, dst string) error {
	in, err := os.OpenFile(src, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()

	inInfo, err := in.Stat()
	if err != nil {
		return err
	}
	if !inInfo.Mode().IsRegular() || inInfo.Mode().Perm()&0o111 != 0 {
		return fmt.Errorf("source file %q is not a regular non-executable file", src)
	}

	if _, err := os.Lstat(dst); err == nil {
		return fmt.Errorf("destination file %q already exists", dst)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(dst)
		return errors.Join(copyErr, closeErr)
	}
	if err := os.Chmod(dst, 0o644); err != nil {
		_ = os.Remove(dst)
		return err
	}
	return nil
}

// ValidateSlug checks that slug matches ^[a-z0-9][a-z0-9._-]*$ (ASCII only),
// is not "." or "..", and contains no path separators or control characters.
func ValidateSlug(slug string) error {
	if slug == "" {
		return errors.New("theme slug is empty")
	}
	if slug == "." || slug == ".." {
		return fmt.Errorf("invalid theme slug %q", slug)
	}
	for i := 0; i < len(slug); i++ {
		c := slug[i]
		if isLowerAlnum(c) {
			continue
		}
		if i > 0 && (c == '.' || c == '_' || c == '-') {
			continue
		}
		return fmt.Errorf("invalid theme slug %q: must match ^[a-z0-9][a-z0-9._-]*$", slug)
	}
	return nil
}

func isLowerAlnum(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')
}

// ValidateGitURL validates a remote Git URL for community theme installs.
// Allowed forms are https://... and scp-style git@<host>:<path>; it rejects
// leading '-', file://, ext::, ssh option injection, whitespace, and control
// characters.
func ValidateGitURL(raw string) error {
	if raw == "" {
		return errors.New("git URL is empty")
	}
	if strings.HasPrefix(raw, "-") {
		return fmt.Errorf("git URL must not start with '-': %q", raw)
	}
	for _, r := range raw {
		if r <= 0x20 || r == 0x7f || unicode.IsSpace(r) || unicode.IsControl(r) {
			return fmt.Errorf("git URL contains whitespace or control characters: %q", raw)
		}
	}

	if strings.HasPrefix(raw, "https://") {
		parsed, err := url.Parse(raw)
		if err != nil {
			return fmt.Errorf("invalid git URL %q: %w", raw, err)
		}
		if parsed.Scheme != "https" || parsed.Opaque != "" || parsed.Host == "" || parsed.Hostname() == "" {
			return fmt.Errorf("invalid https git URL %q", raw)
		}
		if strings.HasPrefix(parsed.Hostname(), "-") {
			return fmt.Errorf("invalid git URL host %q", parsed.Hostname())
		}
		return nil
	}

	if strings.HasPrefix(raw, "git@") {
		rest := raw[len("git@"):]
		colon := strings.IndexByte(rest, ':')
		if colon <= 0 {
			return fmt.Errorf("invalid scp-style git URL %q", raw)
		}
		host := rest[:colon]
		repoPath := rest[colon+1:]
		if !validSCPHost(host) {
			return fmt.Errorf("invalid git URL host %q", host)
		}
		if repoPath == "" || strings.HasPrefix(repoPath, "-") {
			return fmt.Errorf("invalid scp-style git URL path %q", repoPath)
		}
		return nil
	}

	return fmt.Errorf("unsupported git URL %q: expected https:// or git@<host>:<path>", raw)
}

func validSCPHost(host string) bool {
	if host == "" || strings.HasPrefix(host, "-") {
		return false
	}
	for i := 0; i < len(host); i++ {
		c := host[i]
		ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') || c == '.' || c == '-'
		if !ok {
			return false
		}
	}
	return true
}

// DeriveSlugFromSource extracts a normalized theme slug from a local path or
// Git URL (stripping trailing .git, leading "omarchy-", trailing "-theme",
// lowercasing) and validates it.
func DeriveSlugFromSource(source string) (string, error) {
	if source == "" {
		return "", errors.New("theme source is empty")
	}
	trimmed := strings.TrimRight(source, `/\`)
	if trimmed == "" {
		return "", fmt.Errorf("cannot derive theme slug from %q", source)
	}

	var base string
	if isGitSource(trimmed) {
		if err := ValidateGitURL(trimmed); err != nil {
			return "", err
		}
		base = gitSourceBase(trimmed)
	} else {
		base = pathBase(trimmed)
	}
	if base == "" {
		return "", fmt.Errorf("cannot derive theme slug from %q", source)
	}

	slug := strings.ToLower(base)
	slug = strings.TrimSuffix(slug, ".git")
	slug = strings.TrimPrefix(slug, "omarchy-")
	slug = strings.TrimSuffix(slug, "-theme")
	if err := ValidateSlug(slug); err != nil {
		return "", fmt.Errorf("derive theme slug from %q: %w", source, err)
	}
	return slug, nil
}

func isGitSource(source string) bool {
	return strings.HasPrefix(source, "git@") || strings.Contains(source, "://")
}

func gitSourceBase(source string) string {
	if strings.HasPrefix(source, "git@") && !strings.Contains(source, "://") {
		colon := strings.IndexByte(source, ':')
		if colon < 0 {
			return ""
		}
		return lastPathComponent(source[colon+1:])
	}
	parsed, err := url.Parse(source)
	if err != nil {
		return ""
	}
	path := strings.TrimRight(parsed.Path, "/")
	if path == "" {
		return ""
	}
	return lastPathComponent(path)
}

func pathBase(path string) string {
	path = strings.TrimRight(path, `/\`)
	if i := strings.LastIndexAny(path, `/\`); i >= 0 {
		return path[i+1:]
	}
	return path
}

func lastPathComponent(path string) string {
	path = strings.TrimRight(path, "/")
	if i := strings.LastIndexByte(path, '/'); i >= 0 {
		return path[i+1:]
	}
	return path
}

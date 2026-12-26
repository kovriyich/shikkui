package theme

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"testing"
)

func writeTestFile(t *testing.T, path string, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("MkdirAll(%q): %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatalf("WriteFile(%q): %v", path, err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatalf("Chmod(%q): %v", path, err)
	}
}

func TestIsDeniedFilename(t *testing.T) {
	t.Parallel()

	denied := []string{
		"neovim.lua",
		"Evil.LUA",
		"colors.lua",
		".lua",
		"alacritty.toml",
		"ALACRITTY.TOML",
		"foot.ini",
		"ghostty.conf",
		"kitty.conf",
		"vscode.json",
		"VSCODE.JSON",
	}
	for _, name := range denied {
		if !IsDeniedFilename(name) {
			t.Errorf("IsDeniedFilename(%q) = false, want true", name)
		}
	}

	allowed := []string{
		"colors.toml",
		"shell.toml",
		"shell.lock.toml",
		"preview.png",
		"bg.png",
		"alacritty.toml.bak",
		"vscode.json.tpl",
		"ghostty.conf.tmp",
		"note.lua.txt",
		"lua",
		"notlua.txt",
	}
	for _, name := range allowed {
		if IsDeniedFilename(name) {
			t.Errorf("IsDeniedFilename(%q) = true, want false", name)
		}
	}
}

type adversarialFixture struct {
	src           string
	outside       string
	outsideSecret string
	allowed       map[string]string
	denied        []string
	executables   []string
	symlinks      []string
	gitDirs       []string
	allViolations []Violation
	copied        []string
}

func newAdversarialFixture(t *testing.T) adversarialFixture {
	t.Helper()

	root := t.TempDir()
	src := filepath.Join(root, "src")
	outside := filepath.Join(root, "outside")

	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatalf("MkdirAll(src): %v", err)
	}
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatalf("MkdirAll(outside): %v", err)
	}

	f := adversarialFixture{
		src:     src,
		outside: outside,
		allowed: map[string]string{
			"colors.toml":        "background = '#101010'\n",
			"shell.toml":         "font = 'Mono'\n",
			"shell.lock.toml":    "locked = true\n",
			"preview.png":        "\x89PNG\r\n\x1a\npreview",
			"backgrounds/bg.png": "\x89PNG\r\n\x1a\nbg",
		},
		denied: []string{
			"neovim.lua",
			"sub/evil.lua",
			"Evil.LUA",
			"ghostty.conf",
			"alacritty.toml",
			"foot.ini",
			"kitty.conf",
			"vscode.json",
			"nested/VSCODE.JSON",
			"nested/deep/Deep.LUA",
			"sub/both.lua",
		},
		executables: []string{
			"topExec",
			"sub/exec641",
			"sub/both.lua",
		},
		symlinks: []string{
			"link-file",
			"link-dir",
			"dangling",
		},
		gitDirs: []string{
			".git",
			"sub/.git",
		},
	}

	for rel, content := range f.allowed {
		writeTestFile(t, filepath.Join(src, filepath.FromSlash(rel)), content, 0o644)
	}

	writeTestFile(t, filepath.Join(src, "topExec"), "#!/bin/sh\n", 0o755)
	writeTestFile(t, filepath.Join(src, "sub", "exec641"), "#!/bin/sh\n", 0o641)

	for _, rel := range f.denied {
		mode := os.FileMode(0o644)
		if rel == "sub/both.lua" {
			mode = 0o755
		}
		writeTestFile(t, filepath.Join(src, filepath.FromSlash(rel)), "denied\n", mode)
	}

	writeTestFile(t, filepath.Join(src, ".git", "hooks", "post-checkout"), "#!/bin/sh\n", 0o755)
	writeTestFile(t, filepath.Join(src, "sub", ".git", "config"), "[core]\n", 0o644)

	f.outsideSecret = filepath.Join(outside, "secret.lua")
	writeTestFile(t, f.outsideSecret, "TOP SECRET\n", 0o644)
	writeTestFile(t, filepath.Join(outside, "nested", "leak.txt"), "OUTSIDE LEAK\n", 0o644)

	if err := os.Symlink(f.outsideSecret, filepath.Join(src, "link-file")); err != nil {
		t.Fatalf("symlink file: %v", err)
	}
	if err := os.Symlink(outside, filepath.Join(src, "link-dir")); err != nil {
		t.Fatalf("symlink dir: %v", err)
	}
	if err := os.Symlink(filepath.Join(root, "does-not-exist"), filepath.Join(src, "dangling")); err != nil {
		t.Fatalf("dangling symlink: %v", err)
	}

	for _, rel := range f.symlinks {
		f.allViolations = append(f.allViolations, Violation{RelPath: rel, Kind: ViolationSymlink})
	}
	for _, rel := range f.denied {
		f.allViolations = append(f.allViolations, Violation{RelPath: rel, Kind: ViolationDeniedFile})
	}
	for _, rel := range f.executables {
		f.allViolations = append(f.allViolations, Violation{RelPath: rel, Kind: ViolationExecutable})
	}
	for _, rel := range f.gitDirs {
		f.allViolations = append(f.allViolations, Violation{RelPath: rel, Kind: ViolationGitDir})
	}

	for rel := range f.allowed {
		f.copied = append(f.copied, rel)
	}
	sort.Strings(f.copied)
	return f
}

func violationKey(v Violation) string {
	return string(v.Kind) + ":" + v.RelPath
}

func assertViolations(t *testing.T, got, want []Violation) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("violation count = %d, want %d\ngot: %#v", len(got), len(want), got)
	}
	gotSet := make(map[string]int, len(got))
	for _, v := range got {
		if v.Reason == "" {
			t.Errorf("violation %s has empty Reason", violationKey(v))
		}
		gotSet[violationKey(v)]++
	}
	wantSet := make(map[string]int, len(want))
	for _, v := range want {
		wantSet[violationKey(v)]++
	}
	for key, count := range wantSet {
		if gotSet[key] != count {
			t.Errorf("violation %s count = %d, want %d", key, gotSet[key], count)
		}
	}
	for key := range gotSet {
		if _, ok := wantSet[key]; !ok {
			t.Errorf("unexpected violation %s", key)
		}
	}
}

func TestAuditDirFindsAllViolationsAtAnyDepth(t *testing.T) {
	t.Parallel()

	f := newAdversarialFixture(t)
	got, err := AuditDir(f.src)
	if err != nil {
		t.Fatalf("AuditDir: %v", err)
	}
	assertViolations(t, got, f.allViolations)

	for _, v := range got {
		if strings.HasPrefix(v.RelPath, "link-dir/") || strings.HasPrefix(v.RelPath, "link-file/") {
			t.Errorf("AuditDir traversed symlink: %s", violationKey(v))
		}
		if strings.HasSuffix(v.RelPath, "secret.lua") || strings.Contains(v.RelPath, "leak.txt") {
			t.Errorf("AuditDir reported outside target: %s", violationKey(v))
		}
	}
}

func TestAuditDirRootEdgeCases(t *testing.T) {
	t.Parallel()

	root := t.TempDir()

	if _, err := AuditDir(""); err == nil {
		t.Fatal("AuditDir(empty) error = nil, want error")
	}
	if _, err := AuditDir(filepath.Join(root, "missing")); err == nil {
		t.Fatal("AuditDir(missing) error = nil, want error")
	}

	file := filepath.Join(root, "file")
	writeTestFile(t, file, "x", 0o644)
	if _, err := AuditDir(file); err == nil {
		t.Fatal("AuditDir(file) error = nil, want error")
	}

	realDir := filepath.Join(root, "real")
	if err := os.Mkdir(realDir, 0o755); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(realDir, link); err != nil {
		t.Fatalf("Symlink: %v", err)
	}
	for _, variant := range []string{link, link + "/", link + "/.", link + "//"} {
		if _, err := AuditDir(variant); err == nil {
			t.Errorf("AuditDir(%q) error = nil, want symlink-root error", variant)
		}
	}

	empty := filepath.Join(root, "empty")
	if err := os.Mkdir(empty, 0o755); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}
	got, err := AuditDir(empty)
	if err != nil {
		t.Fatalf("AuditDir(empty): %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("AuditDir(empty) = %#v, want no violations", got)
	}
}

func TestStageSanitizedCopiesAllowedFilesWithModes(t *testing.T) {
	t.Parallel()

	src := t.TempDir()
	dst := filepath.Join(t.TempDir(), "staged")

	files := map[string]string{
		"colors.toml":        "background = '#101010'\n",
		"shell.toml":         "font = 'Mono'\n",
		"shell.lock.toml":    "locked = true\n",
		"preview.png":        "\x89PNG\r\n\x1a\npreview",
		"backgrounds/bg.png": "\x89PNG\r\n\x1a\nbg",
	}
	for rel, content := range files {
		writeTestFile(t, filepath.Join(src, filepath.FromSlash(rel)), content, 0o644)
	}

	report, err := StageSanitized(src, dst)
	if err != nil {
		t.Fatalf("StageSanitized: %v", err)
	}
	if len(report.Violations) != 0 {
		t.Fatalf("Violations = %#v, want none", report.Violations)
	}

	var wantCopied []string
	for rel := range files {
		wantCopied = append(wantCopied, rel)
	}
	sort.Strings(wantCopied)
	gotCopied := append([]string(nil), report.Copied...)
	sort.Strings(gotCopied)
	if strings.Join(gotCopied, ",") != strings.Join(wantCopied, ",") {
		t.Fatalf("Copied = %v, want %v", gotCopied, wantCopied)
	}

	for rel, content := range files {
		dstPath := filepath.Join(dst, filepath.FromSlash(rel))
		got, err := os.ReadFile(dstPath)
		if err != nil {
			t.Fatalf("ReadFile(%q): %v", dstPath, err)
		}
		if string(got) != content {
			t.Errorf("content of %s = %q, want %q", rel, string(got), content)
		}
		info, err := os.Lstat(dstPath)
		if err != nil {
			t.Fatalf("Lstat(%q): %v", dstPath, err)
		}
		if info.Mode().Perm() != 0o644 {
			t.Errorf("mode of %s = %o, want 0644", rel, info.Mode().Perm())
		}
	}

	dstRootInfo, err := os.Lstat(dst)
	if err != nil {
		t.Fatalf("Lstat(dst): %v", err)
	}
	if dstRootInfo.Mode().Perm() != 0o755 {
		t.Errorf("mode of dstDir = %o, want 0755", dstRootInfo.Mode().Perm())
	}
	bgDirInfo, err := os.Lstat(filepath.Join(dst, "backgrounds"))
	if err != nil {
		t.Fatalf("Lstat(backgrounds): %v", err)
	}
	if bgDirInfo.Mode().Perm() != 0o755 {
		t.Errorf("mode of backgrounds dir = %o, want 0755", bgDirInfo.Mode().Perm())
	}
}

func TestStageSanitizedStripsAdversarialEntries(t *testing.T) {
	t.Parallel()

	f := newAdversarialFixture(t)
	dst := filepath.Join(t.TempDir(), "staged")

	report, err := StageSanitized(f.src, dst)
	if err != nil {
		t.Fatalf("StageSanitized: %v", err)
	}
	assertViolations(t, report.Violations, f.allViolations)

	gotCopied := append([]string(nil), report.Copied...)
	sort.Strings(gotCopied)
	if strings.Join(gotCopied, ",") != strings.Join(f.copied, ",") {
		t.Fatalf("Copied = %v, want %v", gotCopied, f.copied)
	}

	for _, rel := range f.copied {
		content, err := os.ReadFile(filepath.Join(dst, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("allowed file %s not staged: %v", rel, err)
		}
		if string(content) != f.allowed[rel] {
			t.Errorf("staged content of %s = %q, want %q", rel, string(content), f.allowed[rel])
		}
	}

	forbidden := append([]string{}, f.denied...)
	forbidden = append(forbidden, f.executables...)
	forbidden = append(forbidden, f.symlinks...)
	forbidden = append(forbidden, ".git", "sub/.git")
	for _, rel := range forbidden {
		if _, err := os.Lstat(filepath.Join(dst, filepath.FromSlash(rel))); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("forbidden path %s exists in staged output or Lstat failed unexpectedly: %v", rel, err)
		}
	}

	if err := filepath.WalkDir(dst, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			t.Errorf("staged output contains symlink %s", path)
		}
		if info.Mode().IsRegular() {
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if strings.Contains(string(data), "TOP SECRET") || strings.Contains(string(data), "OUTSIDE LEAK") {
				t.Errorf("outside content leaked into %s", path)
			}
		}
		return nil
	}); err != nil {
		t.Fatalf("WalkDir(dst): %v", err)
	}
}

func TestStageSanitizedRejectsInvalidSource(t *testing.T) {
	t.Parallel()

	root := t.TempDir()

	t.Run("empty paths", func(t *testing.T) {
		if _, err := StageSanitized("", filepath.Join(root, "dst-empty-src")); err == nil {
			t.Fatal("StageSanitized(empty src) error = nil, want error")
		}
		if _, err := StageSanitized(root, ""); err == nil {
			t.Fatal("StageSanitized(empty dst) error = nil, want error")
		}
	})

	t.Run("missing", func(t *testing.T) {
		dst := filepath.Join(root, "dst-missing")
		if _, err := StageSanitized(filepath.Join(root, "missing"), dst); err == nil {
			t.Fatal("StageSanitized(missing) error = nil, want error")
		}
		if _, err := os.Lstat(dst); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("dst was created for missing source: %v", err)
		}
	})

	t.Run("symlink root", func(t *testing.T) {
		realSrc := filepath.Join(root, "real-src")
		if err := os.Mkdir(realSrc, 0o755); err != nil {
			t.Fatalf("Mkdir: %v", err)
		}
		writeTestFile(t, filepath.Join(realSrc, "colors.toml"), "x", 0o644)
		link := filepath.Join(root, "src-link")
		if err := os.Symlink(realSrc, link); err != nil {
			t.Fatalf("Symlink: %v", err)
		}
		for i, variant := range []string{link, link + "/", link + "/.", link + "//"} {
			dst := filepath.Join(root, "dst-link")
			if i > 0 {
				dst = filepath.Join(root, "dst-link-"+string(rune('a'+i)))
			}
			if _, err := StageSanitized(variant, dst); err == nil {
				t.Errorf("StageSanitized(%q) error = nil, want symlink-root error", variant)
			}
			if _, err := os.Lstat(dst); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("dst was created for symlink source %q: %v", variant, err)
			}
		}
	})

	t.Run("regular file root", func(t *testing.T) {
		file := filepath.Join(root, "file-src")
		writeTestFile(t, file, "x", 0o644)
		if _, err := StageSanitized(file, filepath.Join(root, "dst-file")); err == nil {
			t.Fatal("StageSanitized(file root) error = nil, want error")
		}
	})
}

func TestValidateSlug(t *testing.T) {
	t.Parallel()

	valid := []string{
		"foo",
		"a",
		"0",
		"foo-bar_baz.1",
		"a.b",
		"9lives",
		"omarchy-foo",
	}
	for _, slug := range valid {
		if err := ValidateSlug(slug); err != nil {
			t.Errorf("ValidateSlug(%q) = %v, want nil", slug, err)
		}
	}

	invalid := []string{
		"",
		".",
		"..",
		".hidden",
		"-flag",
		"a/b",
		"a\\b",
		"UPPER",
		"a';id",
		"тема",
		"foo bar",
		"foo\nbar",
		"foo\x00bar",
		"a:b",
		"_under",
		"foo!",
	}
	for _, slug := range invalid {
		if err := ValidateSlug(slug); err == nil {
			t.Errorf("ValidateSlug(%q) = nil, want error", slug)
		}
	}
}

func TestValidateGitURL(t *testing.T) {
	t.Parallel()

	valid := []string{
		"https://github.com/org/repo.git",
		"https://github.com/org/repo",
		"https://gitlab.example.com/group/sub/repo.git",
		"git@github.com:org/repo.git",
		"git@github.com:org/repo",
		"git@git.example.com:group/sub/repo.git",
	}
	for _, raw := range valid {
		if err := ValidateGitURL(raw); err != nil {
			t.Errorf("ValidateGitURL(%q) = %v, want nil", raw, err)
		}
	}

	invalid := []string{
		"",
		"-u",
		"--upload-pack=evil",
		"https://github.com/org/repo.git --upload-pack=evil",
		"https://github.com/org/repo.git\n--upload-pack=evil",
		"https://github.com/org/repo.git\t",
		" https://github.com/org/repo.git",
		"https://github.com/org/repo\x7f.git",
		"git@github.com:-oProxyCommand=evil:repo",
		"git@-oProxyCommand=evil:repo",
		"git@github.com:-repo",
		"git@github.com:repo name",
		"git@github.com:",
		"git@:repo",
		"git@github.com/org/repo.git",
		"file:///etc/passwd",
		"ext::sh -c id",
		"ext::sh",
		"ext::",
		"ssh://github.com/org/repo.git",
		"http://github.com/org/repo.git",
		"https:///etc/passwd",
		"https://",
		"https://-evil.com/repo",
	}
	for _, raw := range invalid {
		if err := ValidateGitURL(raw); err == nil {
			t.Errorf("ValidateGitURL(%q) = nil, want error", raw)
		}
	}
}

func TestDeriveSlugFromSource(t *testing.T) {
	t.Parallel()

	valid := map[string]string{
		"https://github.com/org/omarchy-foo-theme.git":    "foo",
		"git@github.com:org/omarchy-foo-theme.git":        "foo",
		"https://github.com/org/bar.git":                  "bar",
		"git@github.com:org/Bar.git":                      "bar",
		"/tmp/themes/MyTheme":                             "mytheme",
		"relative/omarchy-Cat-Themes-theme":               "cat-themes",
		"omarchy-demo-theme":                              "demo",
		"demo-theme/":                                     "demo",
		"https://github.com/org/omarchy-demo-theme.git/":  "demo",
		"git@github.com:org/Demo.git":                     "demo",
		"https://github.com/org/demo-theme":               "demo",
		"https://github.com/org/theme-without-suffix.git": "theme-without-suffix",
	}
	for source, want := range valid {
		got, err := DeriveSlugFromSource(source)
		if err != nil {
			t.Errorf("DeriveSlugFromSource(%q) error = %v, want %q", source, err, want)
			continue
		}
		if got != want {
			t.Errorf("DeriveSlugFromSource(%q) = %q, want %q", source, got, want)
		}
	}

	invalid := []string{
		"",
		"/",
		".",
		"..",
		"https://github.com/org/omarchy-.git",
		"https://github.com/org/.git",
		"/tmp/.hidden",
		"/tmp/-flag",
		"file:///tmp/omarchy-foo",
		"https://github.com/org/bad slug",
		"git@github.com:org/-bad",
	}
	for _, source := range invalid {
		if got, err := DeriveSlugFromSource(source); err == nil {
			t.Errorf("DeriveSlugFromSource(%q) = %q, nil; want error", source, got)
		}
	}
}

func TestSanitizerHandlesCaseInsensitiveGitAndDeniedDirectories(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	src := filepath.Join(root, "src")

	writeTestFile(t, filepath.Join(src, "colors.toml"), "colors\n", 0o644)
	writeTestFile(t, filepath.Join(src, ".GIT", "config"), "[core]\n", 0o644)
	writeTestFile(t, filepath.Join(src, "other", ".Git", "HEAD"), "ref: refs/heads/main\n", 0o644)
	writeTestFile(t, filepath.Join(src, "worktree", ".git"), "gitdir: /tmp/evil\n", 0o644)
	writeTestFile(t, filepath.Join(src, "ghostty.conf", "evil.txt"), "x", 0o644)
	writeTestFile(t, filepath.Join(src, "nested", "neovim.lua", "evil.txt"), "x", 0o644)
	writeTestFile(t, filepath.Join(src, "vscode.json", "evil.txt"), "x", 0o644)

	want := []Violation{
		{RelPath: ".GIT", Kind: ViolationGitDir},
		{RelPath: "other/.Git", Kind: ViolationGitDir},
		{RelPath: "worktree/.git", Kind: ViolationGitDir},
		{RelPath: "ghostty.conf", Kind: ViolationDeniedFile},
		{RelPath: "nested/neovim.lua", Kind: ViolationDeniedFile},
		{RelPath: "vscode.json", Kind: ViolationDeniedFile},
	}

	audited, err := AuditDir(src)
	if err != nil {
		t.Fatalf("AuditDir: %v", err)
	}
	assertViolations(t, audited, want)

	dst := filepath.Join(root, "staged")
	report, err := StageSanitized(src, dst)
	if err != nil {
		t.Fatalf("StageSanitized: %v", err)
	}
	assertViolations(t, report.Violations, want)
	if len(report.Copied) != 1 || report.Copied[0] != "colors.toml" {
		t.Fatalf("Copied = %v, want [colors.toml]", report.Copied)
	}
	for _, rel := range []string{".GIT", "other/.Git", "worktree/.git", "ghostty.conf", "nested/neovim.lua", "vscode.json"} {
		if _, err := os.Lstat(filepath.Join(dst, filepath.FromSlash(rel))); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("denied path %s exists in staged output: %v", rel, err)
		}
	}
	if data, err := os.ReadFile(filepath.Join(dst, "colors.toml")); err != nil || string(data) != "colors\n" {
		t.Errorf("allowed colors.toml = %q, %v; want copied content", data, err)
	}
}

func TestSanitizerReportsNonRegularFiles(t *testing.T) {
	t.Parallel()

	src := t.TempDir()
	fifo := filepath.Join(src, "pipe")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Skipf("mkfifo unsupported: %v", err)
	}

	want := []Violation{{RelPath: "pipe", Kind: ViolationDeniedFile}}

	audited, err := AuditDir(src)
	if err != nil {
		t.Fatalf("AuditDir: %v", err)
	}
	assertViolations(t, audited, want)

	dst := filepath.Join(t.TempDir(), "staged")
	report, err := StageSanitized(src, dst)
	if err != nil {
		t.Fatalf("StageSanitized: %v", err)
	}
	assertViolations(t, report.Violations, want)
	if len(report.Copied) != 0 {
		t.Fatalf("Copied = %v, want none", report.Copied)
	}
	if _, err := os.Lstat(filepath.Join(dst, "pipe")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("FIFO was materialized in staged output: %v", err)
	}
}

func TestStageSanitizedRejectsOverlap(t *testing.T) {
	t.Parallel()

	t.Run("destination equals source", func(t *testing.T) {
		src := t.TempDir()
		writeTestFile(t, filepath.Join(src, "colors.toml"), "keep me\n", 0o644)

		if _, err := StageSanitized(src, src); err == nil {
			t.Fatal("StageSanitized(src, src) error = nil, want error")
		}
		data, err := os.ReadFile(filepath.Join(src, "colors.toml"))
		if err != nil || string(data) != "keep me\n" {
			t.Errorf("source file truncated: %q, %v", data, err)
		}
		assertDirEntries(t, src, []string{"colors.toml"})
	})

	t.Run("destination inside source", func(t *testing.T) {
		src := t.TempDir()
		writeTestFile(t, filepath.Join(src, "colors.toml"), "keep me\n", 0o644)
		dst := filepath.Join(src, "out")

		if _, err := StageSanitized(src, dst); err == nil {
			t.Fatal("StageSanitized(src, src/out) error = nil, want error")
		}
		data, err := os.ReadFile(filepath.Join(src, "colors.toml"))
		if err != nil || string(data) != "keep me\n" {
			t.Errorf("source file modified: %q, %v", data, err)
		}
		if _, err := os.Lstat(dst); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("destination inside source was created: %v", err)
		}
		assertDirEntries(t, src, []string{"colors.toml"})
	})

	t.Run("destination inside source via symlink alias", func(t *testing.T) {
		root := t.TempDir()
		src := filepath.Join(root, "real-src")
		if err := os.Mkdir(src, 0o755); err != nil {
			t.Fatalf("Mkdir: %v", err)
		}
		writeTestFile(t, filepath.Join(src, "colors.toml"), "keep me\n", 0o644)
		alias := filepath.Join(root, "alias")
		if err := os.Symlink(src, alias); err != nil {
			t.Fatalf("Symlink: %v", err)
		}
		dst := filepath.Join(alias, "out")

		if _, err := StageSanitized(src, dst); err == nil {
			t.Fatal("StageSanitized(src, alias/out) error = nil, want error")
		}
		data, err := os.ReadFile(filepath.Join(src, "colors.toml"))
		if err != nil || string(data) != "keep me\n" {
			t.Errorf("source file modified: %q, %v", data, err)
		}
		if _, err := os.Lstat(filepath.Join(src, "out")); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("destination via alias was created: %v", err)
		}
		assertDirEntries(t, src, []string{"colors.toml"})
	})

	t.Run("existing empty destination", func(t *testing.T) {
		src := t.TempDir()
		writeTestFile(t, filepath.Join(src, "colors.toml"), "staged\n", 0o644)
		dst := filepath.Join(t.TempDir(), "existing")
		if err := os.Mkdir(dst, 0o700); err != nil {
			t.Fatalf("Mkdir: %v", err)
		}

		report, err := StageSanitized(src, dst)
		if err != nil {
			t.Fatalf("StageSanitized into existing empty dst: %v", err)
		}
		if len(report.Copied) != 1 || report.Copied[0] != "colors.toml" {
			t.Fatalf("Copied = %v, want [colors.toml]", report.Copied)
		}
		if data, err := os.ReadFile(filepath.Join(dst, "colors.toml")); err != nil || string(data) != "staged\n" {
			t.Errorf("staged file = %q, %v", data, err)
		}
		info, err := os.Lstat(dst)
		if err != nil {
			t.Fatalf("Lstat(dst): %v", err)
		}
		if info.Mode().Perm() != 0o755 {
			t.Errorf("dst mode = %o, want 0755", info.Mode().Perm())
		}
	})
}

func TestStageSanitizedRejectsUnsafeDestination(t *testing.T) {
	t.Parallel()

	newSrc := func(t *testing.T, root string, sub string) string {
		t.Helper()
		src := filepath.Join(root, "src-"+sub)
		writeTestFile(t, filepath.Join(src, "colors.toml"), "new theme\n", 0o644)
		return src
	}

	t.Run("destination is symlink", func(t *testing.T) {
		root := t.TempDir()
		src := newSrc(t, root, "dst-link")
		outside := filepath.Join(root, "outside")
		writeTestFile(t, filepath.Join(outside, "colors.toml"), "original\n", 0o644)
		dst := filepath.Join(root, "dst")
		if err := os.Symlink(outside, dst); err != nil {
			t.Fatalf("Symlink: %v", err)
		}

		if _, err := StageSanitized(src, dst); err == nil {
			t.Fatal("StageSanitized(dst symlink) error = nil, want error")
		}
		if data, err := os.ReadFile(filepath.Join(outside, "colors.toml")); err != nil || string(data) != "original\n" {
			t.Errorf("outside file modified via dst symlink: %q, %v", data, err)
		}
		if info, err := os.Lstat(dst); err != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Errorf("destination symlink was replaced: %v, %v", info, err)
		}
	})

	t.Run("destination contains symlink file", func(t *testing.T) {
		root := t.TempDir()
		src := newSrc(t, root, "dst-file-link")
		outsideFile := filepath.Join(root, "outside.txt")
		writeTestFile(t, outsideFile, "untouched\n", 0o644)
		dst := filepath.Join(root, "dst")
		if err := os.MkdirAll(dst, 0o755); err != nil {
			t.Fatalf("MkdirAll: %v", err)
		}
		if err := os.Symlink(outsideFile, filepath.Join(dst, "colors.toml")); err != nil {
			t.Fatalf("Symlink: %v", err)
		}

		if _, err := StageSanitized(src, dst); err == nil {
			t.Fatal("StageSanitized(dst symlink file) error = nil, want error")
		}
		if data, err := os.ReadFile(outsideFile); err != nil || string(data) != "untouched\n" {
			t.Errorf("outside file overwritten through dst symlink: %q, %v", data, err)
		}
	})

	t.Run("destination contains symlink directory", func(t *testing.T) {
		root := t.TempDir()
		src := filepath.Join(root, "src-dst-dir-link")
		writeTestFile(t, filepath.Join(src, "sub", "bg.png"), "new bg\n", 0o644)
		outsideDir := filepath.Join(root, "outside-dir")
		if err := os.Mkdir(outsideDir, 0o755); err != nil {
			t.Fatalf("Mkdir: %v", err)
		}
		dst := filepath.Join(root, "dst")
		if err := os.MkdirAll(dst, 0o755); err != nil {
			t.Fatalf("MkdirAll: %v", err)
		}
		if err := os.Symlink(outsideDir, filepath.Join(dst, "sub")); err != nil {
			t.Fatalf("Symlink: %v", err)
		}

		if _, err := StageSanitized(src, dst); err == nil {
			t.Fatal("StageSanitized(dst symlink dir) error = nil, want error")
		}
		assertDirEntries(t, outsideDir, nil)
	})

	t.Run("destination is non-empty", func(t *testing.T) {
		root := t.TempDir()
		src := newSrc(t, root, "dst-non-empty")
		dst := filepath.Join(root, "dst")
		writeTestFile(t, filepath.Join(dst, "stale.txt"), "stale\n", 0o644)
		writeTestFile(t, filepath.Join(dst, "readonly.toml"), "readonly\n", 0o444)

		if _, err := StageSanitized(src, dst); err == nil {
			t.Fatal("StageSanitized(non-empty dst) error = nil, want error")
		}
		if data, err := os.ReadFile(filepath.Join(dst, "stale.txt")); err != nil || string(data) != "stale\n" {
			t.Errorf("stale file changed: %q, %v", data, err)
		}
		if data, err := os.ReadFile(filepath.Join(dst, "readonly.toml")); err != nil || string(data) != "readonly\n" {
			t.Errorf("read-only file changed: %q, %v", data, err)
		}
		if _, err := os.Lstat(filepath.Join(dst, "colors.toml")); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("colors.toml was written into non-empty dst: %v", err)
		}
	})

	t.Run("destination is regular file", func(t *testing.T) {
		root := t.TempDir()
		src := newSrc(t, root, "dst-regular")
		dst := filepath.Join(root, "dst")
		writeTestFile(t, dst, "file content\n", 0o644)

		if _, err := StageSanitized(src, dst); err == nil {
			t.Fatal("StageSanitized(dst file) error = nil, want error")
		}
		if data, err := os.ReadFile(dst); err != nil || string(data) != "file content\n" {
			t.Errorf("destination file modified: %q, %v", data, err)
		}
	})
}

func TestStageSanitizedCleansUpOnStagingError(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permission-based failure requires non-root user")
	}
	t.Parallel()

	root := t.TempDir()
	src := filepath.Join(root, "src")
	writeTestFile(t, filepath.Join(src, "a-allowed.txt"), "allowed\n", 0o644)

	blocked := filepath.Join(src, "zblocked")
	writeTestFile(t, filepath.Join(blocked, "hidden.txt"), "hidden\n", 0o644)
	if err := os.Chmod(blocked, 0); err != nil {
		t.Fatalf("Chmod: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(blocked, 0o755) })

	dst := filepath.Join(root, "staged")
	report, err := StageSanitized(src, dst)
	if err == nil {
		t.Fatal("StageSanitized error = nil, want staging error")
	}
	if len(report.Copied) != 0 || len(report.Violations) != 0 {
		t.Errorf("report on error = %#v, want zero report", report)
	}
	if _, err := os.Lstat(dst); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("destination was published despite staging error: %v", err)
	}
	assertDirEntries(t, root, []string{"src"})
}

func assertDirEntries(t *testing.T, dir string, want []string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir(%q): %v", dir, err)
	}
	var got []string
	for _, entry := range entries {
		got = append(got, entry.Name())
	}
	sort.Strings(got)
	sort.Strings(want)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("entries of %s = %v, want %v", dir, got, want)
	}
}

func TestStageSanitizedRejectsCaseVariantOverlap(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	src := filepath.Join(root, "MyTheme")
	writeTestFile(t, filepath.Join(src, "colors.toml"), "keep me\n", 0o644)
	srcInfo, err := os.Stat(src)
	if err != nil {
		t.Fatalf("Stat(src): %v", err)
	}
	var aliasInfo os.FileInfo
	aliasInfo, err = os.Stat(filepath.Join(root, "mytheme"))
	if err != nil || !os.SameFile(srcInfo, aliasInfo) {
		t.Skip("filesystem is case-sensitive; case-variant alias is a distinct path")
	}

	for _, dst := range []string{
		filepath.Join(root, "mytheme"),
		filepath.Join(root, "mytheme", "out"),
		filepath.Join(root, "mytheme", "nested", "out"),
	} {
		if _, err := StageSanitized(src, dst); err == nil {
			t.Errorf("StageSanitized(%q) error = nil, want overlap error", dst)
		}
		assertDirEntries(t, src, []string{"colors.toml"})
		if data, err := os.ReadFile(filepath.Join(src, "colors.toml")); err != nil || string(data) != "keep me\n" {
			t.Errorf("source file modified for dst %q: %q, %v", dst, data, err)
		}
		assertDirEntries(t, root, []string{"MyTheme"})
	}

	emptySrc := filepath.Join(root, "MyEmpty")
	if err := os.Mkdir(emptySrc, 0o755); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}
	if _, err := StageSanitized(emptySrc, filepath.Join(root, "myempty")); err == nil {
		t.Fatal("StageSanitized(MyEmpty, myempty) error = nil, want overlap error")
	}
	info, err := os.Lstat(emptySrc)
	if err != nil {
		t.Fatalf("empty source was removed/replaced: %v", err)
	}
	if !info.IsDir() {
		t.Fatalf("empty source is no longer a directory: %v", info.Mode())
	}
	assertDirEntries(t, emptySrc, nil)
}

func TestStageSanitizedRejectsCurrentWorkingDirectory(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src")
	writeTestFile(t, filepath.Join(src, "colors.toml"), "keep me\n", 0o644)
	cwdDir := filepath.Join(root, "cwd")
	if err := os.Mkdir(cwdDir, 0o755); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}

	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	if err := os.Chdir(cwdDir); err != nil {
		t.Fatalf("Chdir: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(oldWD) })

	for _, dst := range []string{".", "./", "sub/..", cwdDir} {
		_, err := StageSanitized(src, dst)
		if err == nil {
			t.Errorf("StageSanitized(%q) error = nil, want current-working-directory rejection", dst)
			continue
		}
		if strings.Contains(strings.ToLower(err.Error()), "not empty") {
			t.Errorf("StageSanitized(%q) returned misleading error: %v", dst, err)
		}
	}
	assertDirEntries(t, cwdDir, nil)
	if data, err := os.ReadFile(filepath.Join(src, "colors.toml")); err != nil || string(data) != "keep me\n" {
		t.Errorf("source file modified: %q, %v", data, err)
	}

	if _, err := StageSanitized(src, string(filepath.Separator)); err == nil {
		t.Errorf("StageSanitized(src, filesystem root) error = nil, want error")
	}
}

func TestCopyRegularFileRejectsUnsafeSource(t *testing.T) {
	t.Parallel()

	root := t.TempDir()

	t.Run("symlink", func(t *testing.T) {
		target := filepath.Join(root, "secret.txt")
		writeTestFile(t, target, "secret\n", 0o644)
		link := filepath.Join(root, "link")
		if err := os.Symlink(target, link); err != nil {
			t.Fatalf("Symlink: %v", err)
		}
		dst := filepath.Join(root, "dst-symlink")
		if err := copyRegularFile(link, dst); err == nil {
			t.Fatal("copyRegularFile(symlink) error = nil, want error")
		}
		if _, err := os.Lstat(dst); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("symlink target was copied to dst: %v", err)
		}
	})

	t.Run("executable", func(t *testing.T) {
		src := filepath.Join(root, "exec.sh")
		writeTestFile(t, src, "#!/bin/sh\n", 0o755)
		dst := filepath.Join(root, "dst-exec")
		if err := copyRegularFile(src, dst); err == nil {
			t.Fatal("copyRegularFile(executable) error = nil, want error")
		}
		if _, err := os.Lstat(dst); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("executable was copied to dst: %v", err)
		}
	})

	t.Run("non-regular", func(t *testing.T) {
		if _, err := os.Stat("/dev/null"); err != nil {
			t.Skip("/dev/null unavailable")
		}
		dst := filepath.Join(root, "dst-device")
		if err := copyRegularFile("/dev/null", dst); err == nil {
			t.Fatal("copyRegularFile(/dev/null) error = nil, want error")
		}
		if _, err := os.Lstat(dst); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("device was copied to dst: %v", err)
		}
	})
}

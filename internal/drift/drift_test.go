package drift

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kovriyich/shikkui/internal/state"
)

func setupPaths(t *testing.T) (state.Paths, string) {
	t.Helper()
	home := t.TempDir()
	share := t.TempDir()
	writeFile := func(path, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("write: %v", err)
		}
	}
	writeFile(filepath.Join(share, "default", "compat-matrix.json"), `{"schema_version":1}`)
	paths, err := state.Resolve(func(key string) string {
		switch key {
		case state.HomeEnv:
			return home
		case state.ShareEnv:
			return share
		}
		return ""
	}, "", "")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	return paths, share
}

func writeFileAt(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestClassifyHashes(t *testing.T) {
	cases := []struct {
		name                   string
		shipped, applied, disk string
		want                   Status
	}{
		{"clean", "a", "a", "a", Clean},
		{"safe update", "b", "a", "a", SafeUpdate},
		{"user modified", "a", "a", "b", UserModified},
		{"conflict", "b", "a", "c", Conflict},
		{"already matches shipped", "b", "a", "b", AlreadyMatchesShipped},
		{"deleted on disk", "a", "a", "", DeletedOnDisk},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ClassifyHashes(tc.shipped, tc.applied, tc.disk); got != tc.want {
				t.Fatalf("ClassifyHashes(%q,%q,%q) = %q, want %q", tc.shipped, tc.applied, tc.disk, got, tc.want)
			}
		})
	}
}

func TestUnifiedDiff(t *testing.T) {
	old := []byte("line1\nold-value\nline3\n")
	newData := []byte("line1\nnew-value\nline3\n")
	diff := UnifiedDiff(old, newData, "disk/file", "shipped/file")
	if !strings.Contains(diff, "--- disk/file") || !strings.Contains(diff, "+++ shipped/file") {
		t.Fatalf("diff headers missing:\n%s", diff)
	}
	if !strings.Contains(diff, "-old-value") || !strings.Contains(diff, "+new-value") {
		t.Fatalf("diff changes missing:\n%s", diff)
	}
	if !strings.Contains(diff, " line1") || !strings.Contains(diff, " line3") {
		t.Fatalf("diff context missing:\n%s", diff)
	}
	if UnifiedDiff(old, old, "a", "b") != "" {
		t.Fatal("identical input produced non-empty diff")
	}
	added := UnifiedDiff(nil, []byte("new\n"), "a", "b")
	if !strings.Contains(added, "+new") {
		t.Fatalf("added diff = %q", added)
	}
}

func TestRefreshConfigStatuses(t *testing.T) {
	const templateRel = "theme/local.toml"

	t.Run("clean is a no-op", func(t *testing.T) {
		paths, share := setupPaths(t)
		writeFileAt(t, filepath.Join(share, templateRel), "same\n")
		target := paths.ConfigPath(templateRel)
		writeFileAt(t, target, "same\n")
		store := New(paths)
		if err := store.RecordApplied(target, templateRel, []byte("same\n")); err != nil {
			t.Fatal(err)
		}
		res, err := store.RefreshConfig(target, templateRel, false)
		if err != nil {
			t.Fatalf("RefreshConfig: %v", err)
		}
		if res.Status != Clean || res.Wrote || res.Diff != "" || res.BackupPath != "" {
			t.Fatalf("result = %+v", res)
		}
		if _, err := os.Stat(paths.StatePath("backups")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("clean created backups dir: %v", err)
		}
	})

	t.Run("safe update writes shipped without backup", func(t *testing.T) {
		paths, share := setupPaths(t)
		writeFileAt(t, filepath.Join(share, templateRel), "new\n")
		target := paths.ConfigPath(templateRel)
		writeFileAt(t, target, "old\n")
		store := New(paths)
		if err := store.RecordApplied(target, templateRel, []byte("old\n")); err != nil {
			t.Fatal(err)
		}
		res, err := store.RefreshConfig(target, templateRel, false)
		if err != nil {
			t.Fatalf("RefreshConfig: %v", err)
		}
		if res.Status != SafeUpdate || !res.Wrote || res.BackupPath != "" {
			t.Fatalf("result = %+v", res)
		}
		if !strings.Contains(res.Diff, "-old") || !strings.Contains(res.Diff, "+new") {
			t.Fatalf("diff = %q", res.Diff)
		}
		if got := mustRead(t, target); got != "new\n" {
			t.Fatalf("file = %q, want new", got)
		}
		db, err := store.Load()
		if err != nil {
			t.Fatal(err)
		}
		if db.Files[target].Applied != HashBytes([]byte("new\n")) {
			t.Fatalf("applied = %q", db.Files[target].Applied)
		}
		if _, err := os.Stat(paths.StatePath("backups")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("safe update created backups dir: %v", err)
		}
	})

	t.Run("user modified dry run then backup write", func(t *testing.T) {
		paths, share := setupPaths(t)
		writeFileAt(t, filepath.Join(share, templateRel), "shipped\n")
		target := paths.ConfigPath(templateRel)
		writeFileAt(t, target, "user-edit\n")
		store := New(paths)
		fixed := time.Unix(1700000000, 0).UTC()
		store.SetClock(func() time.Time { return fixed })
		if err := store.RecordApplied(target, templateRel, []byte("shipped\n")); err != nil {
			t.Fatal(err)
		}
		dry, err := store.RefreshConfig(target, templateRel, true)
		if err != nil {
			t.Fatalf("dry run: %v", err)
		}
		if dry.Status != UserModified || dry.Wrote || dry.BackupPath != "" {
			t.Fatalf("dry result = %+v", dry)
		}
		if !strings.Contains(dry.Diff, "-user-edit") || !strings.Contains(dry.Diff, "+shipped") {
			t.Fatalf("dry diff = %q", dry.Diff)
		}
		if got := mustRead(t, target); got != "user-edit\n" {
			t.Fatalf("dry run modified file: %q", got)
		}
		if _, err := os.Stat(paths.StatePath("backups")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("dry run created backups dir: %v", err)
		}
		db, err := store.Load()
		if err != nil {
			t.Fatal(err)
		}
		if db.Files[target].Applied != HashBytes([]byte("shipped\n")) {
			t.Fatalf("dry run changed applied: %q", db.Files[target].Applied)
		}

		res, err := store.RefreshConfig(target, templateRel, false)
		if err != nil {
			t.Fatalf("real refresh: %v", err)
		}
		if res.Status != UserModified || !res.Wrote {
			t.Fatalf("result = %+v", res)
		}
		wantBackup := paths.StatePath("backups", "theme/local.toml.bak.1700000000")
		if res.BackupPath != wantBackup {
			t.Fatalf("backup path = %q, want %q", res.BackupPath, wantBackup)
		}
		if got := mustRead(t, wantBackup); got != "user-edit\n" {
			t.Fatalf("backup content = %q", got)
		}
		if got := mustRead(t, target); got != "shipped\n" {
			t.Fatalf("target content = %q", got)
		}
		db, err = store.Load()
		if err != nil {
			t.Fatal(err)
		}
		if db.Files[target].Applied != HashBytes([]byte("shipped\n")) {
			t.Fatalf("applied = %q", db.Files[target].Applied)
		}
	})

	t.Run("conflict writes backup", func(t *testing.T) {
		paths, share := setupPaths(t)
		writeFileAt(t, filepath.Join(share, templateRel), "shipped-v2\n")
		target := paths.ConfigPath(templateRel)
		writeFileAt(t, target, "user\n")
		store := New(paths)
		store.SetClock(func() time.Time { return time.Unix(1700000100, 0).UTC() })
		if err := store.RecordApplied(target, templateRel, []byte("applied-v1\n")); err != nil {
			t.Fatal(err)
		}
		res, err := store.RefreshConfig(target, templateRel, false)
		if err != nil {
			t.Fatal(err)
		}
		if res.Status != Conflict || !res.Wrote || res.BackupPath == "" {
			t.Fatalf("result = %+v", res)
		}
		if got := mustRead(t, res.BackupPath); got != "user\n" {
			t.Fatalf("backup = %q", got)
		}
		if got := mustRead(t, target); got != "shipped-v2\n" {
			t.Fatalf("target = %q", got)
		}
	})

	t.Run("already matches shipped updates applied without overwrite", func(t *testing.T) {
		paths, share := setupPaths(t)
		writeFileAt(t, filepath.Join(share, templateRel), "shipped\n")
		target := paths.ConfigPath(templateRel)
		writeFileAt(t, target, "shipped\n")
		store := New(paths)
		if err := store.RecordApplied(target, templateRel, []byte("old\n")); err != nil {
			t.Fatal(err)
		}
		res, err := store.RefreshConfig(target, templateRel, false)
		if err != nil {
			t.Fatal(err)
		}
		if res.Status != AlreadyMatchesShipped || res.Wrote || res.BackupPath != "" {
			t.Fatalf("result = %+v", res)
		}
		db, err := store.Load()
		if err != nil {
			t.Fatal(err)
		}
		if db.Files[target].Applied != HashBytes([]byte("shipped\n")) {
			t.Fatalf("applied = %q", db.Files[target].Applied)
		}
		if _, err := os.Stat(paths.StatePath("backups")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("already matches created backups dir: %v", err)
		}
	})

	t.Run("deleted on disk restores shipped", func(t *testing.T) {
		paths, share := setupPaths(t)
		writeFileAt(t, filepath.Join(share, templateRel), "shipped\n")
		target := paths.ConfigPath(templateRel)
		store := New(paths)
		if err := store.RecordApplied(target, templateRel, []byte("old\n")); err != nil {
			t.Fatal(err)
		}
		res, err := store.RefreshConfig(target, templateRel, false)
		if err != nil {
			t.Fatal(err)
		}
		if res.Status != DeletedOnDisk || !res.Wrote || res.BackupPath != "" {
			t.Fatalf("result = %+v", res)
		}
		if got := mustRead(t, target); got != "shipped\n" {
			t.Fatalf("restored = %q", got)
		}
		db, err := store.Load()
		if err != nil {
			t.Fatal(err)
		}
		if db.Files[target].Applied != HashBytes([]byte("shipped\n")) {
			t.Fatalf("applied = %q", db.Files[target].Applied)
		}
	})
}

func mustRead(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func TestRefreshConfigValidationAndBackupContainment(t *testing.T) {
	paths, share := setupPaths(t)
	store := New(paths)
	target := paths.ConfigPath("theme/local.toml")
	writeFileAt(t, filepath.Join(share, "theme/local.toml"), "x\n")
	writeFileAt(t, target, "y\n")

	if _, err := store.RefreshConfig(target, "../escape", true); err == nil {
		t.Fatal("template traversal accepted")
	}
	if _, err := store.RefreshConfig(target, "theme/missing.toml", true); err == nil {
		t.Fatal("missing template accepted")
	}
	if _, err := store.RefreshConfig(filepath.Join(paths.HomeDir(), "Documents", "bad"), "theme/local.toml", true); !errors.Is(err, state.ErrProtectedPath) {
		t.Fatalf("TCC path error = %v, want ErrProtectedPath", err)
	}
}

func TestResolveConfigPathAndBackupRel(t *testing.T) {
	paths, _ := setupPaths(t)
	resolved, err := ResolveConfigPath(paths, "theme/local.toml")
	if err != nil {
		t.Fatalf("ResolveConfigPath: %v", err)
	}
	if want := paths.ConfigPath("theme/local.toml"); resolved != want {
		t.Fatalf("resolved = %q, want %q", resolved, want)
	}
	if _, err := ResolveConfigPath(paths, "../escape"); err == nil {
		t.Fatal("relative traversal accepted")
	}
	if _, err := ResolveConfigPath(paths, filepath.Join(paths.HomeDir(), "Documents", "x")); !errors.Is(err, state.ErrProtectedPath) {
		t.Fatalf("TCC error = %v, want ErrProtectedPath", err)
	}
	outside := t.TempDir()
	if err := os.MkdirAll(paths.ConfigDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, paths.ConfigPath("link")); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveConfigPath(paths, "link/file"); err == nil {
		t.Fatal("symlink escape accepted")
	}
	if err := os.Symlink(filepath.Join(outside, "missing-target"), paths.ConfigPath("dangling")); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveConfigPath(paths, "dangling/file"); err == nil {
		t.Fatal("dangling symlink escape accepted")
	}
	absManaged := filepath.Join(paths.HomeDir(), ".zshrc")
	if got, err := ResolveConfigPath(paths, absManaged); err != nil || got != absManaged {
		t.Fatalf("absolute managed path = %q, %v", got, err)
	}

	rel, err := BackupRel(paths, "theme/local.toml", dotfileForTest(paths, "ignored"))
	if err != nil || rel != "theme/local.toml" {
		t.Fatalf("BackupRel template = %q, %v", rel, err)
	}
	dotfile := filepath.Join(paths.HomeDir(), ".zshrc")
	rel, err = BackupRel(paths, "", dotfile)
	if err != nil || rel != "home/.zshrc" {
		t.Fatalf("BackupRel home = %q, %v", rel, err)
	}
	outsideTarget := filepath.Join(t.TempDir(), "other", "file")
	rel, err = BackupRel(paths, "../bad", outsideTarget)
	if err != nil || !strings.HasPrefix(rel, "abs/") {
		t.Fatalf("BackupRel abs = %q, %v", rel, err)
	}
	if err := validateRel(rel); err != nil {
		t.Fatalf("derived rel invalid: %v", err)
	}
}

func dotfileForTest(paths state.Paths, name string) string {
	return filepath.Join(paths.HomeDir(), name)
}

func TestRefreshConfigCanonicalizesSymlinkedPaths(t *testing.T) {
	realHome := t.TempDir()
	outer := t.TempDir()
	aliasHome := filepath.Join(outer, "home-alias")
	if err := os.Symlink(realHome, aliasHome); err != nil {
		t.Fatal(err)
	}
	share := t.TempDir()
	const templateRel = "theme/local.toml"
	writeFileAt(t, filepath.Join(share, "default", "compat-matrix.json"), `{"schema_version":1}`)
	writeFileAt(t, filepath.Join(share, templateRel), "shipped\n")
	paths, err := state.Resolve(func(key string) string {
		switch key {
		case state.HomeEnv:
			return aliasHome
		case state.ShareEnv:
			return share
		}
		return ""
	}, "", "")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	canonicalTarget := paths.ConfigPath(templateRel)
	aliasTarget := filepath.Join(aliasHome, ".config", "shikkui", templateRel)
	writeFileAt(t, canonicalTarget, "user-edit\n")

	resolvedAlias, err := ResolveConfigPath(paths, aliasTarget)
	if err != nil {
		t.Fatalf("ResolveConfigPath(alias): %v", err)
	}
	if resolvedAlias != canonicalTarget {
		t.Fatalf("ResolveConfigPath(alias) = %q, want canonical %q", resolvedAlias, canonicalTarget)
	}
	resolvedRelative, err := ResolveConfigPath(paths, templateRel)
	if err != nil || resolvedRelative != canonicalTarget {
		t.Fatalf("ResolveConfigPath(relative) = %q, %v, want %q", resolvedRelative, err, canonicalTarget)
	}

	store := New(paths)
	store.SetClock(func() time.Time { return time.Unix(1700000200, 0).UTC() })
	if err := store.RecordApplied(aliasTarget, templateRel, []byte("base\n")); err != nil {
		t.Fatalf("RecordApplied(alias): %v", err)
	}
	db, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := db.Files[canonicalTarget]; !ok {
		t.Fatalf("drift db keys not canonicalized: %+v", db.Files)
	}
	if _, ok := db.Files[aliasTarget]; ok && aliasTarget != canonicalTarget {
		t.Fatalf("drift db stored alias key: %+v", db.Files)
	}

	res, err := store.RefreshConfig(aliasTarget, templateRel, false)
	if err != nil {
		t.Fatalf("RefreshConfig(alias): %v", err)
	}
	if res.Path != canonicalTarget || res.Status != Conflict || !res.Wrote || res.BackupPath == "" {
		t.Fatalf("result = %+v", res)
	}
	if got := mustRead(t, canonicalTarget); got != "shipped\n" {
		t.Fatalf("canonical target = %q", got)
	}
	if got := mustRead(t, res.BackupPath); got != "user-edit\n" {
		t.Fatalf("backup = %q", got)
	}
}

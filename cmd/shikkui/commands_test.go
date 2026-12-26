package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kovriyich/shikkui/internal/drift"
	"github.com/kovriyich/shikkui/internal/snapshot"
	"github.com/kovriyich/shikkui/internal/state"
)

func envMap(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func makeShareFixture(t *testing.T, files map[string]string) string {
	t.Helper()
	share := t.TempDir()
	writeFile := func(rel, content string) {
		t.Helper()
		path := filepath.Join(share, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}
	writeFile(filepath.Join("default", "compat-matrix.json"), `{"schema_version":1}`)
	for rel, content := range files {
		writeFile(rel, content)
	}
	return share
}

func TestImplementedRoutesHelpJSON(t *testing.T) {
	cases := []struct {
		cmd     string
		usage   string
		summary string
	}{
		{"refresh-config", "shikkui refresh-config <path> [--dry-run]", "Re-render managed configs from current settings and defaults"},
		{"rollback", "shikkui rollback [id] [--list]", "Restore a pre-update or pre-install snapshot"},
		{"uninstall", "shikkui uninstall [--restore]", "Remove shikkui-managed config and restore original macOS defaults"},
	}
	for _, tc := range cases {
		code, stdout, stderr := runWithArgs(t, tc.cmd, "--help", "--json")
		if code != 0 || stderr != "" {
			t.Fatalf("%s: code=%d stderr=%q", tc.cmd, code, stderr)
		}
		doc := decodeHelpJSON(t, stdout)
		if doc["status"] != "implemented" {
			t.Fatalf("%s status = %#v, want implemented", tc.cmd, doc["status"])
		}
		if _, ok := doc["milestone"]; ok {
			t.Fatalf("%s unexpectedly has milestone %#v", tc.cmd, doc["milestone"])
		}
		if doc["usage"] != tc.usage {
			t.Fatalf("%s usage = %#v, want %q", tc.cmd, doc["usage"], tc.usage)
		}
		if doc["summary"] != tc.summary {
			t.Fatalf("%s summary = %#v", tc.cmd, doc["summary"])
		}
	}
	for _, planned := range []string{"install", "update", "doctor", "menu", "setup", "theme", "webapp"} {
		code, stdout, stderr := runWithArgs(t, planned, "--help", "--json")
		if code != 0 || stderr != "" {
			t.Fatalf("%s help: code=%d stderr=%q", planned, code, stderr)
		}
		doc := decodeHelpJSON(t, stdout)
		if doc["status"] != "planned" {
			t.Fatalf("%s status = %#v, want planned", planned, doc["status"])
		}
	}
}

func TestJSONRejectedForImplementedCommands(t *testing.T) {
	home := t.TempDir()
	share := makeShareFixture(t, nil)
	env := envMap(map[string]string{
		state.HomeEnv:  home,
		state.ShareEnv: share,
	})
	argsList := [][]string{
		{"rollback", "--json"},
		{"uninstall", "--json"},
		{"--json", "uninstall", "--restore"},
		{"refresh-config", "theme/local.toml", "--json"},
		{"--json", "refresh-config", "theme/local.toml"},
	}
	for _, args := range argsList {
		var stdout, stderr bytes.Buffer
		code := run(args, &stdout, &stderr, env, "", "")
		if code != 1 {
			t.Fatalf("run(%v) code = %d, want 1", args, code)
		}
		if stdout.Len() != 0 {
			t.Fatalf("run(%v) stdout = %q, want empty", args, stdout.String())
		}
		if !strings.Contains(stderr.String(), "--json is only supported with --help") {
			t.Fatalf("run(%v) stderr = %q", args, stderr.String())
		}
	}
	entries, err := os.ReadDir(home)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("json guard created host mutations: %v", entries)
	}
}

func TestRunRollbackAndUninstallCLI(t *testing.T) {
	home := t.TempDir()
	env := envMap(map[string]string{
		state.HomeEnv:  home,
		state.ShareEnv: filepath.Join(t.TempDir(), "missing-share"),
	})
	paths, err := state.ResolveUser(env)
	if err != nil {
		t.Fatal(err)
	}
	manager := snapshot.New(paths)
	manager.SetClock(func() time.Time { return time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC) })
	target := paths.ConfigPath("dotfile")
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("orig"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := manager.RegisterFile(snapshot.FileRegistration{Path: target, TemplateRel: "dotfile"}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("mutated"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.CaptureWithID("20261226T120001Z-manual", snapshot.KindManual); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("later"), 0o644); err != nil {
		t.Fatal(err)
	}

	// rollback --list is newest-first with pre-install last and does not mutate.
	var stdout, stderr bytes.Buffer
	code := run([]string{"rollback", "--list"}, &stdout, &stderr, env, "", "")
	if code != 0 || stderr.Len() != 0 {
		t.Fatalf("rollback --list: code=%d stderr=%q", code, stderr.String())
	}
	lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("rollback --list lines = %q", stdout.String())
	}
	if !strings.HasPrefix(lines[0], "20261226T120001Z-manual\tmanual\t") {
		t.Fatalf("first list line = %q", lines[0])
	}
	if !strings.HasPrefix(lines[1], "pre-install\tpre-install\t") {
		t.Fatalf("second list line = %q", lines[1])
	}
	if got, _ := os.ReadFile(target); string(got) != "later" {
		t.Fatalf("--list mutated target: %q", got)
	}

	// Bare rollback selects the newest snapshot, not pre-install, without ShareDir.
	stdout.Reset()
	stderr.Reset()
	code = run([]string{"rollback"}, &stdout, &stderr, env, "", "")
	if code != 0 {
		t.Fatalf("rollback: code=%d stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "20261226T120001Z-manual") {
		t.Fatalf("rollback stdout = %q", stdout.String())
	}
	if got, _ := os.ReadFile(target); string(got) != "mutated" {
		t.Fatalf("rollback target = %q, want mutated", got)
	}

	// Pre-install rollback via explicit id.
	stdout.Reset()
	stderr.Reset()
	code = run([]string{"rollback", "pre-install"}, &stdout, &stderr, env, "", "")
	if code != 0 {
		t.Fatalf("rollback pre-install: code=%d stderr=%q", code, stderr.String())
	}
	if got, _ := os.ReadFile(target); string(got) != "orig" {
		t.Fatalf("rollback pre-install target = %q, want orig", got)
	}

	// Traversal id is rejected without touching state.
	for _, bad := range []string{"../evil", "..", "a/b"} {
		stdout.Reset()
		stderr.Reset()
		code = run([]string{"rollback", bad}, &stdout, &stderr, env, "", "")
		if code != 1 || stdout.Len() != 0 {
			t.Fatalf("rollback %q: code=%d stdout=%q", bad, code, stdout.String())
		}
	}
	if got, _ := os.ReadFile(target); string(got) != "orig" {
		t.Fatalf("traversal rollback mutated target: %q", got)
	}

	// uninstall --restore removes state and empty shikkui-created subdirs.
	emptySubdir := paths.ConfigPath("emptydir")
	if err := os.MkdirAll(emptySubdir, 0o755); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	code = run([]string{"uninstall", "--restore"}, &stdout, &stderr, env, "", "")
	if code != 0 {
		t.Fatalf("uninstall --restore: code=%d stderr=%q", code, stderr.String())
	}
	if _, err := os.Stat(paths.StateDir()); !os.IsNotExist(err) {
		t.Fatalf("state dir still exists: %v", err)
	}
	if _, err := os.Stat(emptySubdir); !os.IsNotExist(err) {
		t.Fatalf("empty shikkui dir still exists: %v", err)
	}
	if got, _ := os.ReadFile(target); string(got) != "orig" {
		t.Fatalf("pre-existing dotfile not restored: %q", got)
	}
}

func TestRunRefreshConfigCLI(t *testing.T) {
	home := t.TempDir()
	const templateRel = "theme/local.toml"
	share := makeShareFixture(t, map[string]string{templateRel: "shipped\n"})
	env := envMap(map[string]string{
		state.HomeEnv:  home,
		state.ShareEnv: share,
	})
	paths, err := state.Resolve(env, "", "")
	if err != nil {
		t.Fatal(err)
	}
	manager := snapshot.New(paths)
	target := paths.ConfigPath(templateRel)
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("user-edit\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := manager.RegisterFile(snapshot.FileRegistration{Path: target, TemplateRel: templateRel}); err != nil {
		t.Fatal(err)
	}
	store := drift.New(paths)
	store.SetClock(func() time.Time { return time.Unix(1700000000, 0).UTC() })
	if err := store.RecordApplied(target, templateRel, []byte("base\n")); err != nil {
		t.Fatal(err)
	}

	// Dry run prints classification and diff without writing or backup.
	var stdout, stderr bytes.Buffer
	code := run([]string{"refresh-config", templateRel, "--dry-run"}, &stdout, &stderr, env, "", "")
	if code != 0 {
		t.Fatalf("refresh-config dry-run: code=%d stderr=%q", code, stderr.String())
	}
	out := stdout.String()
	if !strings.Contains(out, "conflict") || !strings.Contains(out, "-user-edit") || !strings.Contains(out, "+shipped") {
		t.Fatalf("dry-run stdout = %q", out)
	}
	if strings.Contains(out, "backup:") {
		t.Fatalf("dry-run printed backup: %q", out)
	}
	if got, _ := os.ReadFile(target); string(got) != "user-edit\n" {
		t.Fatalf("dry run changed file: %q", got)
	}
	if _, err := os.Stat(paths.StatePath("backups")); !os.IsNotExist(err) {
		t.Fatalf("dry run created backups: %v", err)
	}

	// Real run writes backup and updates config.
	stdout.Reset()
	stderr.Reset()
	code = run([]string{"refresh-config", templateRel}, &stdout, &stderr, env, "", "")
	if code != 0 {
		t.Fatalf("refresh-config: code=%d stderr=%q", code, stderr.String())
	}
	out = stdout.String()
	if !strings.Contains(out, "conflict") || !strings.Contains(out, "backup:") {
		t.Fatalf("refresh-config stdout = %q", out)
	}
	if got, _ := os.ReadFile(target); string(got) != "shipped\n" {
		t.Fatalf("refreshed file = %q", got)
	}
	var backupPath string
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "backup: ") {
			backupPath = strings.TrimPrefix(line, "backup: ")
		}
	}
	wantBackupPrefix := paths.StatePath("backups", "theme/local.toml.bak.")
	if backupPath == "" || !strings.HasPrefix(backupPath, wantBackupPrefix) {
		t.Fatalf("backup path = %q, want prefix %q", backupPath, wantBackupPrefix)
	}
	if got, err := os.ReadFile(backupPath); err != nil || string(got) != "user-edit\n" {
		t.Fatalf("backup = %q, %v", got, err)
	}

	// Traversal, unregistered, and missing args errors.
	for _, args := range [][]string{
		{"refresh-config", "../escape"},
		{"refresh-config", "unregistered.toml"},
		{"refresh-config"},
		{"refresh-config", templateRel, "--bogus"},
	} {
		stdout.Reset()
		stderr.Reset()
		code = run(args, &stdout, &stderr, env, "", "")
		if code != 1 || stdout.Len() != 0 || stderr.Len() == 0 {
			t.Fatalf("run(%v): code=%d stdout=%q stderr=%q", args, code, stdout.String(), stderr.String())
		}
	}

	// Missing ShareDir fails closed.
	missingEnv := envMap(map[string]string{
		state.HomeEnv:  home,
		state.ShareEnv: filepath.Join(t.TempDir(), "missing"),
	})
	stdout.Reset()
	stderr.Reset()
	code = run([]string{"refresh-config", templateRel}, &stdout, &stderr, missingEnv, "", "")
	if code != 1 || stdout.Len() != 0 {
		t.Fatalf("missing share: code=%d stdout=%q", code, stdout.String())
	}
}

func TestPlannedCommandsRemainExitTwo(t *testing.T) {
	for _, cmd := range []string{"install", "update", "doctor", "menu", "setup", "theme", "webapp"} {
		code, stdout, stderr := runWithArgs(t, cmd)
		if code != 2 || stdout != "" || !strings.Contains(stderr, milestonesURL) {
			t.Fatalf("%s: code=%d stdout=%q stderr=%q", cmd, code, stdout, stderr)
		}
	}
}

func TestRefreshConfigRequiresManifestEntry(t *testing.T) {
	t.Run("drift-only path rejected", func(t *testing.T) {
		home := t.TempDir()
		const templateRel = "theme/local.toml"
		share := makeShareFixture(t, map[string]string{templateRel: "shipped\n"})
		env := envMap(map[string]string{
			state.HomeEnv:  home,
			state.ShareEnv: share,
		})
		paths, err := state.Resolve(env, "", "")
		if err != nil {
			t.Fatal(err)
		}
		target := paths.ConfigPath(templateRel)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte("user-edit\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		store := drift.New(paths)
		if err := store.RecordApplied(target, templateRel, []byte("base\n")); err != nil {
			t.Fatal(err)
		}
		var stdout, stderr bytes.Buffer
		code := run([]string{"refresh-config", templateRel}, &stdout, &stderr, env, "", "")
		if code != 1 || stdout.Len() != 0 {
			t.Fatalf("refresh-config drift-only: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
		}
		if !strings.Contains(stderr.String(), "not a registered managed config entry") {
			t.Fatalf("stderr = %q, want registration error", stderr.String())
		}
		if got, _ := os.ReadFile(target); string(got) != "user-edit\n" {
			t.Fatalf("drift-only path was mutated: %q", got)
		}
		if _, err := os.Stat(paths.StatePath("backups")); !os.IsNotExist(err) {
			t.Fatalf("backup directory created for rejected path: %v", err)
		}
		db, err := store.Load()
		if err != nil {
			t.Fatal(err)
		}
		if db.Files[target].Applied != drift.HashBytes([]byte("base\n")) {
			t.Fatalf("applied changed for rejected path: %+v", db.Files[target])
		}
	})

	t.Run("manifest entry with empty template uses drift template_rel", func(t *testing.T) {
		home := t.TempDir()
		const templateRel = "theme/local.toml"
		share := makeShareFixture(t, map[string]string{templateRel: "shipped\n"})
		env := envMap(map[string]string{
			state.HomeEnv:  home,
			state.ShareEnv: share,
		})
		paths, err := state.Resolve(env, "", "")
		if err != nil {
			t.Fatal(err)
		}
		target := paths.ConfigPath(templateRel)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte("user-edit\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		manager := snapshot.New(paths)
		if err := manager.RegisterFile(snapshot.FileRegistration{Path: target, TemplateRel: ""}); err != nil {
			t.Fatalf("RegisterFile empty template: %v", err)
		}
		store := drift.New(paths)
		if err := store.RecordApplied(target, templateRel, []byte("base\n")); err != nil {
			t.Fatal(err)
		}
		var stdout, stderr bytes.Buffer
		code := run([]string{"refresh-config", templateRel}, &stdout, &stderr, env, "", "")
		if code != 0 {
			t.Fatalf("refresh-config: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
		}
		if !strings.Contains(stdout.String(), "conflict") || !strings.Contains(stdout.String(), "backup:") {
			t.Fatalf("stdout = %q, want conflict and backup", stdout.String())
		}
		if got, _ := os.ReadFile(target); string(got) != "shipped\n" {
			t.Fatalf("target = %q, want shipped", got)
		}
		entries, err := os.ReadDir(paths.StatePath("backups", "theme"))
		if err != nil || len(entries) != 1 || !strings.HasPrefix(entries[0].Name(), "local.toml.bak.") {
			t.Fatalf("backup entries = %v, %v", entries, err)
		}
	})

	t.Run("manifest entry path canonicalized for lookup", func(t *testing.T) {
		realHome := t.TempDir()
		outer := t.TempDir()
		aliasHome := filepath.Join(outer, "home-alias")
		if err := os.Symlink(realHome, aliasHome); err != nil {
			t.Fatal(err)
		}
		const templateRel = "theme/local.toml"
		share := makeShareFixture(t, map[string]string{templateRel: "shipped\n"})
		env := envMap(map[string]string{
			state.HomeEnv:  aliasHome,
			state.ShareEnv: share,
		})
		paths, err := state.Resolve(env, "", "")
		if err != nil {
			t.Fatal(err)
		}
		canonicalTarget := paths.ConfigPath(templateRel)
		aliasTarget := filepath.Join(aliasHome, ".config", "shikkui", templateRel)
		if err := os.MkdirAll(filepath.Dir(canonicalTarget), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(canonicalTarget, []byte("user-edit\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		manager := snapshot.New(paths)
		if err := manager.RegisterFile(snapshot.FileRegistration{Path: aliasTarget, TemplateRel: templateRel}); err != nil {
			t.Fatal(err)
		}
		store := drift.New(paths)
		if err := store.RecordApplied(aliasTarget, templateRel, []byte("base\n")); err != nil {
			t.Fatal(err)
		}
		var stdout, stderr bytes.Buffer
		code := run([]string{"refresh-config", aliasTarget}, &stdout, &stderr, env, "", "")
		if code != 0 {
			t.Fatalf("refresh-config alias: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
		}
		if got, _ := os.ReadFile(canonicalTarget); string(got) != "shipped\n" {
			t.Fatalf("canonical target = %q, want shipped", got)
		}
		if !strings.Contains(stdout.String(), "conflict") {
			t.Fatalf("stdout = %q, want conflict", stdout.String())
		}
	})
}

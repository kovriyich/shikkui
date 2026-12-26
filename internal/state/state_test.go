package state

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func canonical(t *testing.T, path string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatalf("EvalSymlinks(%q): %v", path, err)
	}
	return resolved
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %q: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %q: %v", path, err)
	}
}

func makeShareDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "default", "compat-matrix.json"), `{"schema_version":1}`)
	return canonical(t, dir)
}

func envFunc(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestFindShareDirPrecedence(t *testing.T) {
	t.Run("relative override resolves against cwd", func(t *testing.T) {
		root := t.TempDir()
		cwd := filepath.Join(root, "work")
		share := filepath.Join(cwd, "relative-share")
		if err := os.MkdirAll(share, 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		getenv := envFunc(map[string]string{ShareEnv: "relative-share"})
		got, err := FindShareDir(getenv, cwd, "")
		if err != nil {
			t.Fatalf("FindShareDir() error = %v", err)
		}
		if want := canonical(t, share); got != want {
			t.Fatalf("FindShareDir() = %q, want %q", got, want)
		}
	})

	t.Run("missing override errors instead of falling back", func(t *testing.T) {
		cwd := makeShareDir(t)
		getenv := envFunc(map[string]string{ShareEnv: filepath.Join(t.TempDir(), "missing")})
		if got, err := FindShareDir(getenv, cwd, ""); err == nil {
			t.Fatalf("FindShareDir() = %q, want error", got)
		}
	})

	t.Run("override must be a directory", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "not-a-dir")
		writeFile(t, file, "x")
		getenv := envFunc(map[string]string{ShareEnv: file})
		if got, err := FindShareDir(getenv, "", ""); err == nil {
			t.Fatalf("FindShareDir() = %q, want error", got)
		}
	})

	t.Run("symlinked pkgshare beats cwd marker", func(t *testing.T) {
		prefix := t.TempDir()
		versionDir := filepath.Join(prefix, "Cellar", "shikkui", "0.1.0")
		realExe := filepath.Join(versionDir, "bin", "shikkui")
		writeFile(t, realExe, "binary")
		pkgShare := filepath.Join(versionDir, "share", "shikkui")
		writeFile(t, filepath.Join(pkgShare, "default", "compat-matrix.json"), `{"schema_version":1}`)

		binDir := filepath.Join(prefix, "bin")
		if err := os.MkdirAll(binDir, 0o755); err != nil {
			t.Fatalf("mkdir bin: %v", err)
		}
		linkExe := filepath.Join(binDir, "shikkui")
		if err := os.Symlink(realExe, linkExe); err != nil {
			t.Fatalf("symlink exe: %v", err)
		}

		cwd := makeShareDir(t)
		if got, err := FindShareDir(envFunc(nil), cwd, linkExe); err != nil {
			t.Fatalf("FindShareDir() error = %v", err)
		} else if want := canonical(t, pkgShare); got != want {
			t.Fatalf("FindShareDir() = %q, want installed pkgshare %q", got, want)
		}
	})

	t.Run("falls back to raw exePath when symlink resolution fails", func(t *testing.T) {
		prefix := t.TempDir()
		pkgShare := filepath.Join(prefix, "share", "shikkui")
		writeFile(t, filepath.Join(pkgShare, "upstream", "lock.json"), `{}`)
		missingExe := filepath.Join(prefix, "bin", "shikkui")
		if got, err := FindShareDir(envFunc(nil), "", missingExe); err != nil {
			t.Fatalf("FindShareDir() error = %v", err)
		} else if want := canonical(t, pkgShare); got != want {
			t.Fatalf("FindShareDir() = %q, want %q", got, want)
		}
	})

	t.Run("pkgshare candidate requires marker", func(t *testing.T) {
		prefix := t.TempDir()
		exe := filepath.Join(prefix, "bin", "shikkui")
		writeFile(t, exe, "binary")
		if err := os.MkdirAll(filepath.Join(prefix, "share", "shikkui"), 0o755); err != nil {
			t.Fatalf("mkdir unmarked share: %v", err)
		}
		cwd := makeShareDir(t)
		if got, err := FindShareDir(envFunc(nil), cwd, exe); err != nil {
			t.Fatalf("FindShareDir() error = %v", err)
		} else if got != cwd {
			t.Fatalf("FindShareDir() = %q, want cwd fallback %q", got, cwd)
		}
	})

	t.Run("no candidates errors", func(t *testing.T) {
		if got, err := FindShareDir(envFunc(nil), t.TempDir(), ""); err == nil {
			t.Fatalf("FindShareDir() = %q, want error", got)
		}
	})
}

func TestResolveXDGAndTiers(t *testing.T) {
	share := makeShareDir(t)
	home := t.TempDir()
	homeCanonical := canonical(t, home)

	t.Run("defaults", func(t *testing.T) {
		getenv := envFunc(map[string]string{HomeEnv: home})
		paths, err := Resolve(getenv, share, "")
		if err != nil {
			t.Fatalf("Resolve() error = %v", err)
		}
		if paths.ShareDir() != share {
			t.Fatalf("ShareDir() = %q, want %q", paths.ShareDir(), share)
		}
		wantConfig := filepath.Join(homeCanonical, ".config", "shikkui")
		wantState := filepath.Join(homeCanonical, ".local", "state", "shikkui")
		if paths.ConfigDir() != wantConfig {
			t.Fatalf("ConfigDir() = %q, want %q", paths.ConfigDir(), wantConfig)
		}
		if paths.StateDir() != wantState {
			t.Fatalf("StateDir() = %q, want %q", paths.StateDir(), wantState)
		}
		if got := paths.ConfigPath("theme", "local.toml"); got != filepath.Join(wantConfig, "theme", "local.toml") {
			t.Fatalf("ConfigPath() = %q", got)
		}
		if got := paths.StatePath("migrations", "001.json"); got != filepath.Join(wantState, "migrations", "001.json") {
			t.Fatalf("StatePath() = %q", got)
		}
		if got := paths.CurrentDir(); got != filepath.Join(wantState, "current") {
			t.Fatalf("CurrentDir() = %q", got)
		}
	})

	t.Run("absolute XDG overrides", func(t *testing.T) {
		root := t.TempDir()
		configBase := filepath.Join(root, "cfg")
		stateBase := filepath.Join(root, "st")
		getenv := envFunc(map[string]string{
			HomeEnv:   home,
			ConfigEnv: configBase,
			StateEnv:  stateBase,
		})
		paths, err := Resolve(getenv, share, "")
		if err != nil {
			t.Fatalf("Resolve() error = %v", err)
		}
		if want := filepath.Join(canonical(t, root), "cfg", "shikkui"); paths.ConfigDir() != want {
			t.Fatalf("ConfigDir() = %q, want %q", paths.ConfigDir(), want)
		}
		if want := filepath.Join(canonical(t, root), "st", "shikkui"); paths.StateDir() != want {
			t.Fatalf("StateDir() = %q, want %q", paths.StateDir(), want)
		}
	})

	t.Run("relative XDG values are ignored", func(t *testing.T) {
		getenv := envFunc(map[string]string{
			HomeEnv:   home,
			ConfigEnv: "relative/config",
			StateEnv:  "relative/state",
		})
		paths, err := Resolve(getenv, share, "")
		if err != nil {
			t.Fatalf("Resolve() error = %v", err)
		}
		if want := filepath.Join(homeCanonical, ".config", "shikkui"); paths.ConfigDir() != want {
			t.Fatalf("ConfigDir() = %q, want %q", paths.ConfigDir(), want)
		}
		if want := filepath.Join(homeCanonical, ".local", "state", "shikkui"); paths.StateDir() != want {
			t.Fatalf("StateDir() = %q, want %q", paths.StateDir(), want)
		}
	})

	t.Run("HOME unset, empty, or relative errors", func(t *testing.T) {
		for _, env := range []map[string]string{
			{},
			{HomeEnv: ""},
			{HomeEnv: "relative/home"},
		} {
			if _, err := Resolve(envFunc(env), share, ""); err == nil {
				t.Fatalf("Resolve(%v) succeeded, want error", env)
			}
		}
	})

	t.Run("invalid share override errors", func(t *testing.T) {
		getenv := envFunc(map[string]string{
			HomeEnv:  home,
			ShareEnv: filepath.Join(t.TempDir(), "missing"),
		})
		if _, err := Resolve(getenv, share, ""); err == nil {
			t.Fatalf("Resolve() succeeded, want share error")
		}
	})

	t.Run("Tier 1 share inside Documents is allowed", func(t *testing.T) {
		documentsShare := filepath.Join(home, "Documents", "share")
		writeFile(t, filepath.Join(documentsShare, "upstream", "lock.json"), `{}`)
		getenv := envFunc(map[string]string{
			HomeEnv:  home,
			ShareEnv: documentsShare,
		})
		paths, err := Resolve(getenv, share, "")
		if err != nil {
			t.Fatalf("Resolve() error = %v", err)
		}
		if want := canonical(t, documentsShare); paths.ShareDir() != want {
			t.Fatalf("ShareDir() = %q, want %q", paths.ShareDir(), want)
		}
	})

	t.Run("Tier 2 and Tier 3 TCC roots are rejected", func(t *testing.T) {
		cases := []struct {
			name string
			env  map[string]string
		}{
			{
				name: "config in Documents",
				env:  map[string]string{HomeEnv: home, ConfigEnv: filepath.Join(home, "Documents", "cfg")},
			},
			{
				name: "state in Desktop",
				env:  map[string]string{HomeEnv: home, StateEnv: filepath.Join(home, "Desktop", "state")},
			},
			{
				name: "state in Downloads",
				env:  map[string]string{HomeEnv: home, StateEnv: filepath.Join(home, "Downloads", "state")},
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				tc.env[ShareEnv] = share
				_, err := Resolve(envFunc(tc.env), share, "")
				if !errors.Is(err, ErrProtectedPath) {
					t.Fatalf("Resolve() error = %v, want ErrProtectedPath", err)
				}
			})
		}
	})

	t.Run("symlinked state directory escaping into Documents is rejected", func(t *testing.T) {
		escapeHome := t.TempDir()
		stateBase := filepath.Join(escapeHome, ".local", "state")
		if err := os.MkdirAll(stateBase, 0o755); err != nil {
			t.Fatalf("mkdir state base: %v", err)
		}
		documentsTarget := filepath.Join(escapeHome, "Documents", "escaped")
		if err := os.MkdirAll(documentsTarget, 0o755); err != nil {
			t.Fatalf("mkdir target: %v", err)
		}
		if err := os.Symlink(documentsTarget, filepath.Join(stateBase, "shikkui")); err != nil {
			t.Fatalf("symlink state: %v", err)
		}
		getenv := envFunc(map[string]string{
			HomeEnv:  escapeHome,
			ShareEnv: share,
		})
		if _, err := Resolve(getenv, share, ""); !errors.Is(err, ErrProtectedPath) {
			t.Fatalf("Resolve() error = %v, want ErrProtectedPath", err)
		}
	})

	t.Run("dangling symlink escape into Documents is rejected", func(t *testing.T) {
		escapeHome := t.TempDir()
		stateBase := filepath.Join(escapeHome, ".local", "state")
		if err := os.MkdirAll(stateBase, 0o755); err != nil {
			t.Fatalf("mkdir state base: %v", err)
		}
		if err := os.Symlink(filepath.Join(escapeHome, "Documents", "future"), filepath.Join(stateBase, "shikkui")); err != nil {
			t.Fatalf("symlink state: %v", err)
		}
		getenv := envFunc(map[string]string{
			HomeEnv:  escapeHome,
			ShareEnv: share,
		})
		if _, err := Resolve(getenv, share, ""); !errors.Is(err, ErrProtectedPath) {
			t.Fatalf("Resolve() error = %v, want ErrProtectedPath", err)
		}
	})

	t.Run("lexical dotdot after symlink cannot bypass Documents guard", func(t *testing.T) {
		escapeHome := t.TempDir()
		docSub := filepath.Join(escapeHome, "Documents", "sub")
		if err := os.MkdirAll(docSub, 0o755); err != nil {
			t.Fatalf("mkdir Documents/sub: %v", err)
		}
		configDir := filepath.Join(escapeHome, ".config", "shikkui")
		if err := os.MkdirAll(configDir, 0o755); err != nil {
			t.Fatalf("mkdir config dir: %v", err)
		}
		if err := os.Symlink(docSub, filepath.Join(configDir, "link")); err != nil {
			t.Fatalf("symlink link: %v", err)
		}
		paths, err := Resolve(envFunc(map[string]string{HomeEnv: escapeHome, ShareEnv: share}), share, "")
		if err != nil {
			t.Fatalf("Resolve() error = %v", err)
		}
		sep := string(filepath.Separator)
		candidate := strings.Join([]string{escapeHome, ".config", "shikkui", "link", "..", "state.json"}, sep)
		if err := paths.ValidateManagedPath(candidate); !errors.Is(err, ErrProtectedPath) {
			t.Fatalf("ValidateManagedPath(%q) error = %v, want ErrProtectedPath", candidate, err)
		}
	})

	t.Run("symlink target containing symlink and dotdot is rejected", func(t *testing.T) {
		escapeHome := t.TempDir()
		docSub := filepath.Join(escapeHome, "Documents", "sub")
		if err := os.MkdirAll(docSub, 0o755); err != nil {
			t.Fatalf("mkdir Documents/sub: %v", err)
		}
		stateBase := filepath.Join(escapeHome, ".local", "state")
		if err := os.MkdirAll(stateBase, 0o755); err != nil {
			t.Fatalf("mkdir state base: %v", err)
		}
		if err := os.Symlink(docSub, filepath.Join(stateBase, "sublink")); err != nil {
			t.Fatalf("symlink sublink: %v", err)
		}
		stateDir := filepath.Join(stateBase, "shikkui")
		if err := os.Symlink("sublink/..", stateDir); err != nil {
			t.Fatalf("symlink state dir: %v", err)
		}
		_, err := Resolve(envFunc(map[string]string{HomeEnv: escapeHome, ShareEnv: share}), share, "")
		if !errors.Is(err, ErrProtectedPath) {
			t.Fatalf("Resolve() error = %v, want ErrProtectedPath", err)
		}
	})

	t.Run("current symlink through nested symlink and dotdot is rejected", func(t *testing.T) {
		escapeHome := t.TempDir()
		docSub := filepath.Join(escapeHome, "Documents", "sub")
		if err := os.MkdirAll(docSub, 0o755); err != nil {
			t.Fatalf("mkdir Documents/sub: %v", err)
		}
		stateDir := filepath.Join(escapeHome, ".local", "state", "shikkui")
		if err := os.MkdirAll(stateDir, 0o755); err != nil {
			t.Fatalf("mkdir state dir: %v", err)
		}
		if err := os.Symlink(docSub, filepath.Join(stateDir, "sublink")); err != nil {
			t.Fatalf("symlink sublink: %v", err)
		}
		if err := os.Symlink("sublink/..", filepath.Join(stateDir, "current")); err != nil {
			t.Fatalf("symlink current: %v", err)
		}
		paths, err := Resolve(envFunc(map[string]string{HomeEnv: escapeHome, ShareEnv: share}), share, "")
		if err != nil {
			t.Fatalf("Resolve() error = %v", err)
		}
		sep := string(filepath.Separator)
		candidate := strings.Join([]string{stateDir, "current", "file.json"}, sep)
		if err := paths.ValidateManagedPath(candidate); !errors.Is(err, ErrProtectedPath) {
			t.Fatalf("ValidateManagedPath(%q) error = %v, want ErrProtectedPath", candidate, err)
		}
	})

	t.Run("symlink loop fails closed", func(t *testing.T) {
		loopHome := t.TempDir()
		stateBase := filepath.Join(loopHome, ".local", "state")
		if err := os.MkdirAll(stateBase, 0o755); err != nil {
			t.Fatalf("mkdir state base: %v", err)
		}
		if err := os.Symlink("a", filepath.Join(stateBase, "shikkui")); err != nil {
			t.Fatalf("symlink shikkui: %v", err)
		}
		if err := os.Symlink("shikkui", filepath.Join(stateBase, "a")); err != nil {
			t.Fatalf("symlink a: %v", err)
		}
		if _, err := Resolve(envFunc(map[string]string{HomeEnv: loopHome, ShareEnv: share}), share, ""); err == nil {
			t.Fatalf("Resolve() with symlink loop succeeded, want error")
		}
	})

	t.Run("symlinked home is canonicalized", func(t *testing.T) {
		root := t.TempDir()
		realHome := filepath.Join(root, "real-home")
		if err := os.MkdirAll(realHome, 0o755); err != nil {
			t.Fatalf("mkdir real home: %v", err)
		}
		linkHome := filepath.Join(root, "link-home")
		if err := os.Symlink(realHome, linkHome); err != nil {
			t.Fatalf("symlink home: %v", err)
		}
		getenv := envFunc(map[string]string{HomeEnv: linkHome, ShareEnv: share})
		paths, err := Resolve(getenv, share, "")
		if err != nil {
			t.Fatalf("Resolve() error = %v", err)
		}
		want := filepath.Join(canonical(t, realHome), ".config", "shikkui")
		if paths.ConfigDir() != want {
			t.Fatalf("ConfigDir() = %q, want canonical %q", paths.ConfigDir(), want)
		}
	})
}

func TestValidateManagedPathTCC(t *testing.T) {
	home := t.TempDir()
	homeCanonical := canonical(t, home)

	if err := os.MkdirAll(filepath.Join(home, "Documents"), 0o755); err != nil {
		t.Fatalf("mkdir Documents: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(home, "Desktop"), 0o755); err != nil {
		t.Fatalf("mkdir Desktop: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(home, "Downloads"), 0o755); err != nil {
		t.Fatalf("mkdir Downloads: %v", err)
	}

	share := makeShareDir(t)
	paths, err := Resolve(envFunc(map[string]string{HomeEnv: home, ShareEnv: share}), share, "")
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}

	blocked := []string{
		filepath.Join(home, "Documents"),
		filepath.Join(home, "Documents", "file.txt"),
		filepath.Join(home, "documents", "file.txt"),
		filepath.Join(home, "DESKTOP", "plist"),
		filepath.Join(home, "DownLoads", "archive.zip"),
		filepath.Join(home, "Documents", "..", "Documents", "nested"),
	}
	allowed := []string{
		filepath.Join(home, "Documents2", "file.txt"),
		filepath.Join(home, "Desktop-extra", "file.txt"),
		filepath.Join(home, "Downloads.bak", "file.txt"),
		filepath.Join(home, ".config", "shikkui"),
		filepath.Join(home, "other", "..", "Documents2", "file.txt"),
	}

	for _, candidate := range blocked {
		if err := paths.ValidateManagedPath(candidate); !errors.Is(err, ErrProtectedPath) {
			t.Fatalf("Paths.ValidateManagedPath(%q) error = %v, want ErrProtectedPath", candidate, err)
		}
	}
	for _, candidate := range allowed {
		if err := paths.ValidateManagedPath(candidate); err != nil {
			t.Fatalf("Paths.ValidateManagedPath(%q) error = %v, want nil", candidate, err)
		}
	}

	t.Run("exported helper uses process HOME", func(t *testing.T) {
		t.Setenv(HomeEnv, home)
		if err := ValidateManagedPath(filepath.Join(home, "Documents", "x")); !errors.Is(err, ErrProtectedPath) {
			t.Fatalf("ValidateManagedPath() error = %v, want ErrProtectedPath", err)
		}
		if err := ValidateManagedPath(filepath.Join(home, "safe", "x")); err != nil {
			t.Fatalf("ValidateManagedPath(safe) error = %v", err)
		}
	})

	t.Run("ancestor symlink escaping into Documents is rejected", func(t *testing.T) {
		link := filepath.Join(home, "alias")
		if err := os.Symlink(filepath.Join(home, "Documents"), link); err != nil {
			t.Fatalf("symlink alias: %v", err)
		}
		candidate := filepath.Join(link, "not-created", "deep", "file")
		if err := paths.ValidateManagedPath(candidate); !errors.Is(err, ErrProtectedPath) {
			t.Fatalf("ValidateManagedPath(%q) error = %v, want ErrProtectedPath", candidate, err)
		}
	})

	t.Run("case-insensitive check uses ASCII folding", func(t *testing.T) {
		if err := paths.ValidateManagedPath(filepath.Join(homeCanonical, "dOcUmEnTs", "x")); !errors.Is(err, ErrProtectedPath) {
			t.Fatalf("mixed-case Documents error = %v, want ErrProtectedPath", err)
		}
	})

	t.Run("missing or relative HOME errors", func(t *testing.T) {
		t.Setenv(HomeEnv, "")
		if err := ValidateManagedPath(filepath.Join(home, "Documents", "x")); err == nil {
			t.Fatalf("ValidateManagedPath() succeeded with empty HOME")
		}
		t.Setenv(HomeEnv, "relative/home")
		if err := ValidateManagedPath(filepath.Join(home, "Documents", "x")); err == nil {
			t.Fatalf("ValidateManagedPath() succeeded with relative HOME")
		}
	})
}

func TestResolveUser(t *testing.T) {
	home := t.TempDir()
	homeCanonical := canonical(t, home)

	paths, err := ResolveUser(envFunc(map[string]string{HomeEnv: home}))
	if err != nil {
		t.Fatalf("ResolveUser() error = %v", err)
	}
	if paths.ShareDir() != "" {
		t.Fatalf("ResolveUser().ShareDir() = %q, want empty", paths.ShareDir())
	}
	if paths.HomeDir() != homeCanonical {
		t.Fatalf("HomeDir() = %q, want %q", paths.HomeDir(), homeCanonical)
	}
	if want := filepath.Join(homeCanonical, ".config", "shikkui"); paths.ConfigDir() != want {
		t.Fatalf("ConfigDir() = %q, want %q", paths.ConfigDir(), want)
	}
	if want := filepath.Join(homeCanonical, ".local", "state", "shikkui"); paths.StateDir() != want {
		t.Fatalf("StateDir() = %q, want %q", paths.StateDir(), want)
	}

	t.Run("XDG overrides apply", func(t *testing.T) {
		root := t.TempDir()
		configBase := filepath.Join(root, "cfg")
		stateBase := filepath.Join(root, "st")
		got, err := ResolveUser(envFunc(map[string]string{
			HomeEnv:   home,
			ConfigEnv: configBase,
			StateEnv:  stateBase,
		}))
		if err != nil {
			t.Fatalf("ResolveUser() error = %v", err)
		}
		if want := filepath.Join(canonical(t, root), "cfg", "shikkui"); got.ConfigDir() != want {
			t.Fatalf("ConfigDir() = %q, want %q", got.ConfigDir(), want)
		}
		if want := filepath.Join(canonical(t, root), "st", "shikkui"); got.StateDir() != want {
			t.Fatalf("StateDir() = %q, want %q", got.StateDir(), want)
		}
	})

	t.Run("HOME unset, empty, or relative errors", func(t *testing.T) {
		for _, env := range []map[string]string{{}, {HomeEnv: ""}, {HomeEnv: "relative/home"}} {
			if _, err := ResolveUser(envFunc(env)); err == nil {
				t.Fatalf("ResolveUser(%v) succeeded, want error", env)
			}
		}
	})

	t.Run("TCC protected directories rejected", func(t *testing.T) {
		for _, env := range []map[string]string{
			{HomeEnv: home, ConfigEnv: filepath.Join(home, "Documents", "cfg")},
			{HomeEnv: home, StateEnv: filepath.Join(home, "Desktop", "state")},
			{HomeEnv: home, StateEnv: filepath.Join(home, "Downloads", "state")},
		} {
			if _, err := ResolveUser(envFunc(env)); !errors.Is(err, ErrProtectedPath) {
				t.Fatalf("ResolveUser(%v) error = %v, want ErrProtectedPath", env, err)
			}
		}
	})

	t.Run("symlinked home canonicalized", func(t *testing.T) {
		root := t.TempDir()
		realHome := filepath.Join(root, "real-home")
		if err := os.MkdirAll(realHome, 0o755); err != nil {
			t.Fatal(err)
		}
		linkHome := filepath.Join(root, "link-home")
		if err := os.Symlink(realHome, linkHome); err != nil {
			t.Fatal(err)
		}
		got, err := ResolveUser(envFunc(map[string]string{HomeEnv: linkHome}))
		if err != nil {
			t.Fatalf("ResolveUser() error = %v", err)
		}
		if want := canonical(t, realHome); got.HomeDir() != want {
			t.Fatalf("HomeDir() = %q, want %q", got.HomeDir(), want)
		}
	})

	t.Run("ignores broken share override", func(t *testing.T) {
		got, err := ResolveUser(envFunc(map[string]string{
			HomeEnv:  home,
			ShareEnv: filepath.Join(t.TempDir(), "missing"),
		}))
		if err != nil {
			t.Fatalf("ResolveUser() error = %v", err)
		}
		if got.ShareDir() != "" {
			t.Fatalf("ShareDir() = %q, want empty", got.ShareDir())
		}
	})
}

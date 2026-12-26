//go:build integration

package integration_test

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/kovriyich/shikkui/internal/drift"
	"github.com/kovriyich/shikkui/internal/snapshot"
	"github.com/kovriyich/shikkui/internal/state"
)

func buildShikkui(t *testing.T) string {
	t.Helper()
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	bin := filepath.Join(t.TempDir(), "shikkui")
	cmd := exec.Command("go", "build", "-o", bin, "./cmd/shikkui")
	cmd.Dir = repoRoot
	cmd.Env = append(os.Environ(), "GOPROXY=off", "GOSUMDB=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build shikkui: %v\n%s", err, out)
	}
	return bin
}

func filteredEnv(overrides map[string]string) []string {
	drop := map[string]bool{
		"HOME":                    true,
		"SHIKKUI_SHARE_DIR":       true,
		"XDG_CONFIG_HOME":         true,
		"XDG_STATE_HOME":          true,
		"PATH":                    true,
		"STUB_LOG":                true,
		"STUB_FAIL_BOOTOUT":       true,
		"HOMEBREW_NO_AUTO_UPDATE": true,
		"HOMEBREW_NO_ENV_HINTS":   true,
	}
	for key := range overrides {
		drop[key] = true
	}
	env := make([]string, 0, len(os.Environ())+len(overrides))
	for _, entry := range os.Environ() {
		key := entry
		if idx := strings.IndexByte(entry, '='); idx >= 0 {
			key = entry[:idx]
		}
		if drop[key] {
			continue
		}
		env = append(env, entry)
	}
	keys := make([]string, 0, len(overrides))
	for key := range overrides {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		env = append(env, key+"="+overrides[key])
	}
	return env
}

func runShikkui(t *testing.T, bin string, env []string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err == nil {
		return 0, stdout.String(), stderr.String()
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode(), stdout.String(), stderr.String()
	}
	t.Fatalf("run shikkui %v: %v", args, err)
	return -1, "", ""
}

func integrationPaths(t *testing.T, home, share string) state.Paths {
	t.Helper()
	getenv := func(key string) string {
		switch key {
		case state.HomeEnv:
			return home
		case state.ShareEnv:
			return share
		}
		return ""
	}
	if info, err := os.Stat(share); err == nil && info.IsDir() {
		paths, err := state.Resolve(getenv, "", "")
		if err != nil {
			t.Fatalf("state.Resolve: %v", err)
		}
		return paths
	}
	paths, err := state.ResolveUser(getenv)
	if err != nil {
		t.Fatalf("state.ResolveUser: %v", err)
	}
	return paths
}

func writeIntegrationFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func runDefaultsCLI(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.Command("/usr/bin/defaults", args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err == nil {
		return 0, stdout.String(), stderr.String()
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode(), stdout.String(), stderr.String()
	}
	t.Fatalf("defaults %v: %v", args, err)
	return -1, "", ""
}

func TestIntegrationDefaultsRestoreRealDefaults(t *testing.T) {
	bin := buildShikkui(t)
	home := t.TempDir()
	paths := integrationPaths(t, home, filepath.Join(t.TempDir(), "unused-share"))
	target := filepath.Join(home, "prefs", "com.example.shikkui-it.plist")
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := runDefaultsCLI(t, "write", target, "origKey", "-string", "origValue"); code != 0 {
		t.Fatalf("defaults write origKey: %s", stderr)
	}
	if code, _, stderr := runDefaultsCLI(t, "write", target, "keepKey", "-string", "keepValue"); code != 0 {
		t.Fatalf("defaults write keepKey: %s", stderr)
	}

	manager := snapshot.New(paths)
	if err := manager.RegisterDefaults(snapshot.DefaultsRegistration{Domain: "com.example.shikkui-it", Target: target}); err != nil {
		t.Fatalf("RegisterDefaults: %v", err)
	}

	// Mutate: change an existing key and add a new one that defaults import alone
	// would leak forever.
	if code, _, stderr := runDefaultsCLI(t, "write", target, "origKey", "-string", "changed"); code != 0 {
		t.Fatalf("defaults write changed: %s", stderr)
	}
	if code, _, stderr := runDefaultsCLI(t, "write", target, "addedKey", "-string", "leak"); code != 0 {
		t.Fatalf("defaults write added: %s", stderr)
	}

	env := filteredEnv(map[string]string{
		"HOME":              home,
		"SHIKKUI_SHARE_DIR": filepath.Join(t.TempDir(), "missing-share"),
	})
	code, stdout, stderr := runShikkui(t, bin, env, "rollback", "pre-install")
	if code != 0 {
		t.Fatalf("rollback pre-install: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if code, out, _ := runDefaultsCLI(t, "read", target, "origKey"); code != 0 || strings.TrimSpace(out) != "origValue" {
		t.Fatalf("origKey after rollback = %q (code %d), want origValue", out, code)
	}
	if code, out, _ := runDefaultsCLI(t, "read", target, "keepKey"); code != 0 || strings.TrimSpace(out) != "keepValue" {
		t.Fatalf("keepKey after rollback = %q (code %d)", out, code)
	}
	if code, out, _ := runDefaultsCLI(t, "read", target, "addedKey"); code == 0 {
		t.Fatalf("addedKey leaked after rollback: %q", out)
	}

	// rollback --list works without ShareDir and keeps pre-install last.
	code, stdout, stderr = runShikkui(t, bin, env, "rollback", "--list")
	if code != 0 {
		t.Fatalf("rollback --list: code=%d stderr=%q", code, stderr)
	}
	if !strings.Contains(stdout, "pre-install\tpre-install\t") {
		t.Fatalf("rollback --list output = %q", stdout)
	}

	// uninstall --restore reverts again and removes Tier 3 state.
	if code, _, stderr := runDefaultsCLI(t, "write", target, "addedAgain", "-string", "leak2"); code != 0 {
		t.Fatalf("defaults write addedAgain: %s", stderr)
	}
	code, stdout, stderr = runShikkui(t, bin, env, "uninstall", "--restore")
	if code != 0 {
		t.Fatalf("uninstall --restore: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if code, out, _ := runDefaultsCLI(t, "read", target, "addedAgain"); code == 0 {
		t.Fatalf("addedAgain leaked after uninstall --restore: %q", out)
	}
	if _, err := os.Stat(paths.StateDir()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("state dir still exists after uninstall: %v", err)
	}

	t.Run("absent explicit plist target removed", func(t *testing.T) {
		home2 := t.TempDir()
		paths2 := integrationPaths(t, home2, filepath.Join(t.TempDir(), "unused-share"))
		absentTarget := filepath.Join(home2, "prefs", "com.example.shikkui-absent.plist")
		mgr := snapshot.New(paths2)
		if err := mgr.RegisterDefaults(snapshot.DefaultsRegistration{Domain: "com.example.shikkui-absent", Target: absentTarget}); err != nil {
			t.Fatalf("RegisterDefaults absent: %v", err)
		}
		if code, _, stderr := runDefaultsCLI(t, "write", absentTarget, "x", "-string", "1"); code != 0 {
			t.Fatalf("defaults write absent: %s", stderr)
		}
		env2 := filteredEnv(map[string]string{"HOME": home2})
		code, stdout, stderr := runShikkui(t, bin, env2, "rollback", "pre-install")
		if code != 0 {
			t.Fatalf("rollback absent: code=%d stdout=%q stderr=%q", code, stdout, stderr)
		}
		if _, err := os.Stat(absentTarget); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("absent plist file still exists: %v", err)
		}
	})
}

func makeStubScript(t *testing.T, dir, name, body string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatalf("write stub %s: %v", name, err)
	}
}

func TestIntegrationLaunchctlStubsAndBrewBaseline(t *testing.T) {
	bin := buildShikkui(t)
	home := t.TempDir()
	stubDir := t.TempDir()
	logPath := filepath.Join(t.TempDir(), "stub.log")
	makeStubScript(t, stubDir, "launchctl", `#!/bin/sh
printf 'launchctl %s\n' "$*" >> "$STUB_LOG"
if [ "$1" = "bootout" ] && [ -n "$STUB_FAIL_BOOTOUT" ]; then
  echo "Boot-out failed: 3: No such process" >&2
  exit 3
fi
exit 0
`)
	makeStubScript(t, stubDir, "brew", `#!/bin/sh
printf 'brew %s\n' "$*" >> "$STUB_LOG"
for arg in "$@"; do
  case "$arg" in
    --file=*) target="${arg#--file=}"; printf 'brew "jq"\n' > "$target" ;;
  esac
done
printf 'env HOMEBREW_NO_AUTO_UPDATE=%s HOMEBREW_NO_ENV_HINTS=%s\n' "$HOMEBREW_NO_AUTO_UPDATE" "$HOMEBREW_NO_ENV_HINTS" >> "$STUB_LOG"
exit 0
`)
	paths := integrationPaths(t, home, filepath.Join(t.TempDir(), "unused-share"))
	manager := snapshot.New(paths)
	plistDir := filepath.Join(home, "Library", "LaunchAgents")
	existingPlist := filepath.Join(plistDir, "com.example.existing.plist")
	createdPlist := filepath.Join(plistDir, "com.example.created.plist")
	program := filepath.Join(home, "bin", "agent")
	writeIntegrationFile(t, existingPlist, "orig-plist")
	writeIntegrationFile(t, program, "#!/bin/sh\n")
	if err := manager.RegisterLaunchAgent(snapshot.LaunchAgentRegistration{Label: "com.example.existing", PlistPath: existingPlist, ProgramPaths: []string{program}}); err != nil {
		t.Fatalf("RegisterLaunchAgent existing: %v", err)
	}
	writeIntegrationFile(t, existingPlist, "mutated-plist")
	if err := manager.RegisterLaunchAgent(snapshot.LaunchAgentRegistration{Label: "com.example.created", PlistPath: createdPlist, ProgramPaths: []string{program}}); err != nil {
		t.Fatalf("RegisterLaunchAgent created: %v", err)
	}
	writeIntegrationFile(t, createdPlist, "created-plist")

	pathWithStubs := stubDir + string(os.PathListSeparator) + os.Getenv("PATH")
	env := filteredEnv(map[string]string{
		"HOME":     home,
		"PATH":     pathWithStubs,
		"STUB_LOG": logPath,
	})
	code, stdout, stderr := runShikkui(t, bin, env, "rollback", "pre-install")
	if code != 0 {
		t.Fatalf("rollback pre-install: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if got, err := os.ReadFile(existingPlist); err != nil || string(got) != "orig-plist" {
		t.Fatalf("existing plist = %q, %v", got, err)
	}
	if _, err := os.Stat(createdPlist); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("created plist still exists: %v", err)
	}
	logData, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read stub log: %v", err)
	}
	logText := string(logData)
	canonicalHome, err := filepath.EvalSymlinks(home)
	if err != nil {
		t.Fatal(err)
	}
	canonicalExisting := filepath.Join(canonicalHome, "Library", "LaunchAgents", "com.example.existing.plist")
	canonicalCreated := filepath.Join(canonicalHome, "Library", "LaunchAgents", "com.example.created.plist")
	for _, want := range []string{
		"launchctl bootout gui/",
		"launchctl bootstrap gui/",
		" " + canonicalExisting,
		" " + canonicalCreated,
	} {
		if !strings.Contains(logText, want) {
			t.Fatalf("stub log missing %q:\n%s", want, logText)
		}
	}
	if strings.Contains(logText, " -w") {
		t.Fatalf("stub log contains -w:\n%s", logText)
	}
	if strings.Contains(logText, "brew ") {
		t.Fatalf("rollback invoked brew:\n%s", logText)
	}

	t.Run("bootout failure falls back to unload without -w", func(t *testing.T) {
		home2 := t.TempDir()
		stub2 := t.TempDir()
		log2 := filepath.Join(t.TempDir(), "stub2.log")
		makeStubScript(t, stub2, "launchctl", `#!/bin/sh
printf 'launchctl %s\n' "$*" >> "$STUB_LOG"
if [ "$1" = "bootout" ]; then
  echo "Boot-out failed: 1: Operation not permitted" >&2
  exit 1
fi
exit 0
`)
		paths2 := integrationPaths(t, home2, filepath.Join(t.TempDir(), "unused-share"))
		mgr := snapshot.New(paths2)
		plist := filepath.Join(home2, "Library", "LaunchAgents", "com.example.fallback.plist")
		writeIntegrationFile(t, plist, "orig")
		if err := mgr.RegisterLaunchAgent(snapshot.LaunchAgentRegistration{Label: "com.example.fallback", PlistPath: plist, ProgramPaths: []string{filepath.Join(home2, "bin", "p")}}); err != nil {
			t.Fatal(err)
		}
		writeIntegrationFile(t, plist, "mutated")
		env2 := filteredEnv(map[string]string{
			"HOME":     home2,
			"PATH":     stub2 + string(os.PathListSeparator) + os.Getenv("PATH"),
			"STUB_LOG": log2,
		})
		code, stdout, stderr := runShikkui(t, bin, env2, "rollback", "pre-install")
		if code != 0 {
			t.Fatalf("rollback fallback: code=%d stdout=%q stderr=%q", code, stdout, stderr)
		}
		data, err := os.ReadFile(log2)
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		canonicalHome2, err := filepath.EvalSymlinks(home2)
		if err != nil {
			t.Fatal(err)
		}
		canonicalPlist := filepath.Join(canonicalHome2, "Library", "LaunchAgents", "com.example.fallback.plist")
		if !strings.Contains(text, "launchctl unload "+canonicalPlist) {
			t.Fatalf("fallback log missing unload:\n%s", text)
		}
		if strings.Contains(text, " -w") {
			t.Fatalf("fallback log contains -w:\n%s", text)
		}
	})

	t.Run("stub brew baseline argv env and missing brew degradation", func(t *testing.T) {
		home3 := t.TempDir()
		paths3 := integrationPaths(t, home3, filepath.Join(t.TempDir(), "unused-share"))
		stub3 := t.TempDir()
		log3 := filepath.Join(t.TempDir(), "brew.log")
		makeStubScript(t, stub3, "brew", `#!/bin/sh
printf 'brew %s\n' "$*" >> "$STUB_LOG"
printf 'env %s %s\n' "$HOMEBREW_NO_AUTO_UPDATE" "$HOMEBREW_NO_ENV_HINTS" >> "$STUB_LOG"
for arg in "$@"; do
  case "$arg" in
    --file=*) target="${arg#--file=}"; printf 'brew "jq"\n' > "$target" ;;
  esac
done
exit 0
`)
		t.Setenv("PATH", stub3+string(os.PathListSeparator)+os.Getenv("PATH"))
		t.Setenv("STUB_LOG", log3)
		runner := &defaultsStubRunner{delegate: snapshot.ExecRunner{}}
		mgr := snapshot.NewWithRunner(paths3, runner, nil)
		snap, err := mgr.CapturePreInstall()
		if err != nil {
			t.Fatalf("CapturePreInstall with stub brew: %v", err)
		}
		if snap.Manifest.BrewBaseline == nil || snap.Manifest.BrewBaseline.Status != snapshot.BrewStatusCaptured {
			t.Fatalf("brew baseline = %+v", snap.Manifest.BrewBaseline)
		}
		baselinePath := paths3.StatePath("snapshots", "pre-install", "baseline.Brewfile")
		if got, err := os.ReadFile(baselinePath); err != nil || string(got) != "brew \"jq\"\n" {
			t.Fatalf("baseline.Brewfile = %q, %v", got, err)
		}
		logData, err := os.ReadFile(log3)
		if err != nil {
			t.Fatal(err)
		}
		text := string(logData)
		if !strings.Contains(text, "brew bundle dump --file=") || !strings.Contains(text, string(filepath.Separator)+"baseline.Brewfile --force") {
			t.Fatalf("brew args log = %q, want bundle dump --file=<snapshot-dir>/baseline.Brewfile --force", text)
		}
		if !strings.Contains(text, "env 1 1") {
			t.Fatalf("brew env log = %q, want HOMEBREW_NO_AUTO_UPDATE=1 and HOMEBREW_NO_ENV_HINTS=1", text)
		}

		home4 := t.TempDir()
		paths4 := integrationPaths(t, home4, filepath.Join(t.TempDir(), "unused-share"))
		noBrew := &defaultsStubRunner{delegate: snapshot.ExecRunner{}, noBrew: true}
		mgr2 := snapshot.NewWithRunner(paths4, noBrew, nil)
		snap2, err := mgr2.CapturePreInstall()
		if err != nil {
			t.Fatalf("CapturePreInstall without brew: %v", err)
		}
		if snap2.Manifest.BrewBaseline == nil || snap2.Manifest.BrewBaseline.Status != snapshot.BrewStatusSkippedNoBrew {
			t.Fatalf("missing brew baseline = %+v", snap2.Manifest.BrewBaseline)
		}
	})
}

// defaultsStubRunner fakes only /usr/bin/defaults (all core domains absent) and
// delegates every other command to ExecRunner, so real brew stubs on PATH run
// without touching host cfprefsd domains.
type defaultsStubRunner struct {
	delegate snapshot.ExecRunner
	noBrew   bool
}

func (r *defaultsStubRunner) LookPath(file string) (string, error) {
	if r.noBrew && file == "brew" {
		return "", errors.New("not found")
	}
	return r.delegate.LookPath(file)
}

func (r *defaultsStubRunner) Run(name string, args []string, extraEnv []string) (snapshot.CommandResult, error) {
	if name == "/usr/bin/defaults" {
		if len(args) > 0 && args[0] == "read" {
			return snapshot.CommandResult{ExitCode: 1, Stderr: []byte("Domain does not exist")}, nil
		}
		return snapshot.CommandResult{Stdout: []byte("<?xml version=\"1.0\"?><plist version=\"1.0\"><dict/></plist>")}, nil
	}
	return r.delegate.Run(name, args, extraEnv)
}

func TestIntegrationUninstallRestoreAndJSONGuard(t *testing.T) {
	bin := buildShikkui(t)
	home := t.TempDir()
	paths := integrationPaths(t, home, filepath.Join(t.TempDir(), "unused-share"))
	manager := snapshot.New(paths)
	manager.SetClock(func() time.Time { return time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC) })

	configDir := paths.ConfigDir()
	dotfile := filepath.Join(configDir, "dotfile")
	writeIntegrationFile(t, dotfile, "orig")
	if err := manager.RegisterFile(snapshot.FileRegistration{Path: dotfile, TemplateRel: "dotfile"}); err != nil {
		t.Fatal(err)
	}
	writeIntegrationFile(t, dotfile, "managed")
	created := filepath.Join(configDir, "created.conf")
	if err := manager.RegisterFile(snapshot.FileRegistration{Path: created, TemplateRel: "created.conf"}); err != nil {
		t.Fatal(err)
	}
	writeIntegrationFile(t, created, "created")
	zshrc := filepath.Join(configDir, "zshrc")
	writeIntegrationFile(t, zshrc, "user-line\n")
	if err := manager.RegisterManagedBlock(snapshot.ManagedBlockRegistration{Path: zshrc, BlockID: "env"}); err != nil {
		t.Fatal(err)
	}
	if err := snapshot.WriteManagedBlock(zshrc, "env", "", "", "export SHIKKUI=1\n"); err != nil {
		t.Fatal(err)
	}
	untracked := filepath.Join(configDir, "untracked.txt")
	writeIntegrationFile(t, untracked, "keep")
	emptyDir := filepath.Join(configDir, "empty")
	if err := os.MkdirAll(emptyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeIntegrationFile(t, paths.StatePath("drift.json"), `{"schema_version":1,"files":{}}`)
	writeIntegrationFile(t, paths.StatePath("backups", "dotfile.bak.1"), "backup")

	env := filteredEnv(map[string]string{"HOME": home})

	// --json guard rejects implemented commands with exit 1, empty stdout, and
	// zero host mutations.
	stateBefore, err := os.ReadFile(filepath.Join(paths.StateDir(), "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"rollback", "--json"},
		{"uninstall", "--json"},
		{"--json", "uninstall", "--restore"},
		{"refresh-config", "theme/local.toml", "--json"},
	} {
		code, stdout, stderr := runShikkui(t, bin, env, args...)
		if code != 1 || stdout != "" || !strings.Contains(stderr, "--json is only supported with --help") {
			t.Fatalf("%v: code=%d stdout=%q stderr=%q", args, code, stdout, stderr)
		}
	}
	if got, _ := os.ReadFile(dotfile); string(got) != "managed" {
		t.Fatalf("--json mutated dotfile: %q", got)
	}
	if _, err := os.Stat(created); err != nil {
		t.Fatalf("--json mutated created file: %v", err)
	}
	stateAfter, err := os.ReadFile(filepath.Join(paths.StateDir(), "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(stateBefore, stateAfter) {
		t.Fatal("--json mutated manifest")
	}

	// uninstall --restore reverts everything and removes Tier 3 and empty dirs.
	code, stdout, stderr := runShikkui(t, bin, env, "uninstall", "--restore")
	if code != 0 {
		t.Fatalf("uninstall --restore: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if got, _ := os.ReadFile(dotfile); string(got) != "orig" {
		t.Fatalf("dotfile = %q, want orig", got)
	}
	if _, err := os.Stat(created); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("created file exists: %v", err)
	}
	if got, _ := os.ReadFile(zshrc); strings.Contains(string(got), "shikkui:env") || !strings.Contains(string(got), "user-line") {
		t.Fatalf("zshrc = %q", got)
	}
	if got, _ := os.ReadFile(untracked); string(got) != "keep" {
		t.Fatalf("untracked = %q", got)
	}
	if _, err := os.Stat(emptyDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("empty dir remains: %v", err)
	}
	if _, err := os.Stat(paths.StateDir()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("state dir remains: %v", err)
	}

	t.Run("uninstall without restore keeps pre-existing dotfile", func(t *testing.T) {
		home2 := t.TempDir()
		paths2 := integrationPaths(t, home2, filepath.Join(t.TempDir(), "unused-share"))
		mgr := snapshot.New(paths2)
		dot := filepath.Join(paths2.ConfigDir(), "dot")
		writeIntegrationFile(t, dot, "orig")
		if err := mgr.RegisterFile(snapshot.FileRegistration{Path: dot, TemplateRel: "dot"}); err != nil {
			t.Fatal(err)
		}
		writeIntegrationFile(t, dot, "managed")
		created2 := filepath.Join(paths2.ConfigDir(), "created")
		if err := mgr.RegisterFile(snapshot.FileRegistration{Path: created2, TemplateRel: "created"}); err != nil {
			t.Fatal(err)
		}
		writeIntegrationFile(t, created2, "created")
		env2 := filteredEnv(map[string]string{"HOME": home2})
		code, stdout, stderr := runShikkui(t, bin, env2, "uninstall")
		if code != 0 {
			t.Fatalf("uninstall: code=%d stdout=%q stderr=%q", code, stdout, stderr)
		}
		if got, _ := os.ReadFile(dot); string(got) != "managed" {
			t.Fatalf("pre-existing dotfile = %q, want managed", got)
		}
		if _, err := os.Stat(created2); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("created file exists: %v", err)
		}
		if _, err := os.Stat(paths2.StateDir()); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("state dir remains: %v", err)
		}
	})

	t.Run("refresh-config with synthetic share fixture", func(t *testing.T) {
		home3 := t.TempDir()
		share := t.TempDir()
		writeIntegrationFile(t, filepath.Join(share, "default", "compat-matrix.json"), `{"schema_version":1}`)
		const templateRel = "theme/local.toml"
		writeIntegrationFile(t, filepath.Join(share, templateRel), "shipped\n")
		paths3 := integrationPaths(t, home3, share)
		target := paths3.ConfigPath(templateRel)
		writeIntegrationFile(t, target, "user-edit\n")
		mgr := snapshot.New(paths3)
		if err := mgr.RegisterFile(snapshot.FileRegistration{Path: target, TemplateRel: templateRel}); err != nil {
			t.Fatal(err)
		}
		store := drift.New(paths3)
		if err := store.RecordApplied(target, templateRel, []byte("base\n")); err != nil {
			t.Fatal(err)
		}
		env3 := filteredEnv(map[string]string{"HOME": home3, "SHIKKUI_SHARE_DIR": share})
		dryCode, dryOut, dryErr := runShikkui(t, bin, env3, "refresh-config", templateRel, "--dry-run")
		if dryCode != 0 || !strings.Contains(dryOut, "conflict") || !strings.Contains(dryOut, "-user-edit") {
			t.Fatalf("dry-run: code=%d stdout=%q stderr=%q", dryCode, dryOut, dryErr)
		}
		if got, _ := os.ReadFile(target); string(got) != "user-edit\n" {
			t.Fatalf("dry run changed file: %q", got)
		}
		code, stdout, stderr := runShikkui(t, bin, env3, "refresh-config", templateRel)
		if code != 0 {
			t.Fatalf("refresh-config: code=%d stdout=%q stderr=%q", code, stdout, stderr)
		}
		if got, _ := os.ReadFile(target); string(got) != "shipped\n" {
			t.Fatalf("refreshed file = %q", got)
		}
		backupsDir := paths3.StatePath("backups", "theme")
		entries, err := os.ReadDir(backupsDir)
		if err != nil || len(entries) != 1 || !strings.HasPrefix(entries[0].Name(), "local.toml.bak.") {
			t.Fatalf("backup entries = %v, %v", entries, err)
		}
		backupData, err := os.ReadFile(filepath.Join(backupsDir, entries[0].Name()))
		if err != nil || string(backupData) != "user-edit\n" {
			t.Fatalf("backup content = %q, %v", backupData, err)
		}
		// uninstall --restore removes .bak backups along with Tier 3 state.
		code, stdout, stderr = runShikkui(t, bin, env3, "uninstall", "--restore")
		if code != 0 {
			t.Fatalf("uninstall after refresh: code=%d stdout=%q stderr=%q", code, stdout, stderr)
		}
		if _, err := os.Stat(paths3.StateDir()); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("state dir remains after uninstall: %v", err)
		}
		if got, err := os.ReadFile(target); err != nil || string(got) != "user-edit\n" {
			t.Fatalf("pre-existing config after uninstall = %q, %v, want restored user-edit", got, err)
		}
	})
}

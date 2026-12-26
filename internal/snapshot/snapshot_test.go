package snapshot

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/kovriyich/shikkui/internal/state"
)

type recordedCommand struct {
	name string
	args []string
	env  []string
}

type fakeRunner struct {
	t                   *testing.T
	lookPaths           map[string]string
	defaults            map[string]map[string]string
	commands            []recordedCommand
	brewExit            int
	brewStderr          string
	launchctlHandler    func(args []string) CommandResult
	defaultsReadFailure *CommandResult
}

func newFakeRunner(t *testing.T) *fakeRunner {
	return &fakeRunner{
		t:         t,
		lookPaths: map[string]string{"brew": "/fake/brew", "launchctl": "/fake/launchctl", "plutil": "/fake/plutil"},
		defaults:  map[string]map[string]string{},
	}
}

func (f *fakeRunner) LookPath(file string) (string, error) {
	if path, ok := f.lookPaths[file]; ok {
		if path == "" {
			return "", errors.New("not found")
		}
		return path, nil
	}
	return file, nil
}

func (f *fakeRunner) Run(name string, args []string, extraEnv []string) (CommandResult, error) {
	f.commands = append(f.commands, recordedCommand{name: name, args: append([]string{}, args...), env: append([]string{}, extraEnv...)})
	switch name {
	case defaultsBinary:
		return f.runDefaults(args), nil
	case plutilBinary:
		if len(args) >= 1 {
			path := args[len(args)-1]
			data, err := os.ReadFile(path)
			if err != nil {
				return CommandResult{ExitCode: 1, Stderr: []byte(err.Error())}, nil
			}
			return CommandResult{Stdout: data}, nil
		}
		return CommandResult{ExitCode: 1}, nil
	case "brew", "/fake/brew":
		if f.brewExit != 0 {
			return CommandResult{ExitCode: f.brewExit, Stderr: []byte(f.brewStderr)}, nil
		}
		for _, arg := range args {
			if strings.HasPrefix(arg, "--file=") {
				path := strings.TrimPrefix(arg, "--file=")
				if err := os.WriteFile(path, []byte("brew \"jq\"\n"), 0o644); err != nil {
					return CommandResult{}, err
				}
			}
		}
		return CommandResult{}, nil
	case "launchctl", "/fake/launchctl":
		if f.launchctlHandler != nil {
			return f.launchctlHandler(args), nil
		}
		return CommandResult{}, nil
	default:
		return CommandResult{}, fmt.Errorf("unexpected command %q %v", name, args)
	}
}

func renderSimplePlist(values map[string]string) []byte {
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">` + "\n")
	b.WriteString(`<plist version="1.0">` + "\n<dict>\n")
	for _, k := range keys {
		fmt.Fprintf(&b, "\t<key>%s</key>\n\t<string>%s</string>\n", k, values[k])
	}
	b.WriteString("</dict>\n</plist>\n")
	return []byte(b.String())
}

func parseSimplePlist(data []byte) (map[string]string, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	out := map[string]string{}
	dictDepth := 0
	currentKey := ""
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "dict":
				dictDepth++
			case "key":
				if dictDepth == 1 {
					var key string
					if err := dec.DecodeElement(&key, &t); err != nil {
						return nil, err
					}
					currentKey = key
				}
			case "string":
				if dictDepth == 1 && currentKey != "" {
					var value string
					if err := dec.DecodeElement(&value, &t); err != nil {
						return nil, err
					}
					out[currentKey] = value
					currentKey = ""
				}
			}
		case xml.EndElement:
			if t.Name.Local == "dict" {
				dictDepth--
			}
		}
	}
	return out, nil
}

func (f *fakeRunner) runDefaults(args []string) CommandResult {
	if len(args) == 0 {
		return CommandResult{ExitCode: 1}
	}
	switch args[0] {
	case "read":
		if f.defaultsReadFailure != nil {
			return *f.defaultsReadFailure
		}
		target := args[1]
		if _, ok := f.defaults[target]; !ok {
			return CommandResult{ExitCode: 1, Stderr: []byte("Domain " + target + " does not exist")}
		}
		data := renderSimplePlist(f.defaults[target])
		return CommandResult{Stdout: data}
	case "export":
		target := args[1]
		values, ok := f.defaults[target]
		if !ok {
			return CommandResult{Stdout: []byte("<?xml version=\"1.0\"?><plist version=\"1.0\"><dict/></plist>")}
		}
		return CommandResult{Stdout: renderSimplePlist(values)}
	case "delete":
		target := args[1]
		if len(args) == 2 {
			if _, ok := f.defaults[target]; !ok {
				return CommandResult{ExitCode: 1, Stderr: []byte("Domain " + target + " does not exist")}
			}
			delete(f.defaults, target)
			return CommandResult{}
		}
		key := args[2]
		values, ok := f.defaults[target]
		if !ok {
			return CommandResult{ExitCode: 1, Stderr: []byte("Domain " + target + " does not exist")}
		}
		if _, ok := values[key]; !ok {
			return CommandResult{ExitCode: 1, Stderr: []byte("The domain/default pair of (" + target + ", " + key + ") does not exist")}
		}
		delete(values, key)
		return CommandResult{}
	case "import":
		target, path := args[1], args[2]
		data, err := os.ReadFile(path)
		if err != nil {
			return CommandResult{ExitCode: 1, Stderr: []byte(err.Error())}
		}
		values, err := parseSimplePlist(data)
		if err != nil {
			return CommandResult{ExitCode: 1, Stderr: []byte(err.Error())}
		}
		if f.defaults[target] == nil {
			f.defaults[target] = map[string]string{}
		}
		for k, v := range values {
			f.defaults[target][k] = v
		}
		return CommandResult{}
	default:
		return CommandResult{ExitCode: 1, Stderr: []byte("unsupported defaults command")}
	}
}

type fakeLaunchctl struct {
	unloaded []string
	loaded   []string
	uids     []int
}

func (f *fakeLaunchctl) Unload(uid int, plistPath string) error {
	f.uids = append(f.uids, uid)
	f.unloaded = append(f.unloaded, plistPath)
	return nil
}

func (f *fakeLaunchctl) Load(uid int, plistPath string) error {
	f.uids = append(f.uids, uid)
	f.loaded = append(f.loaded, plistPath)
	return nil
}

func newTestPaths(t *testing.T) (state.Paths, string) {
	t.Helper()
	home := t.TempDir()
	real, err := filepath.EvalSymlinks(home)
	if err != nil {
		t.Fatalf("eval symlinks: %v", err)
	}
	paths, err := state.ResolveUser(func(key string) string {
		if key == state.HomeEnv {
			return home
		}
		return ""
	})
	if err != nil {
		t.Fatalf("ResolveUser: %v", err)
	}
	return paths, real
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func TestCapturePreInstallAndWriteOnce(t *testing.T) {
	paths, _ := newTestPaths(t)
	runner := newFakeRunner(t)
	runner.defaults["NSGlobalDomain"] = map[string]string{"AppleShowAllExtensions": "1"}
	runner.defaults["com.apple.dock"] = map[string]string{"autohide": "1"}
	clockTime := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	manager := NewWithRunner(paths, runner, &fakeLaunchctl{})
	manager.SetClock(func() time.Time { return clockTime })

	snap, err := manager.CapturePreInstall()
	if err != nil {
		t.Fatalf("CapturePreInstall: %v", err)
	}
	if snap.ID != "pre-install" || snap.Kind != KindPreInstall {
		t.Fatalf("snapshot id/kind = %q/%q", snap.ID, snap.Kind)
	}
	if snap.SchemaVersion != 1 || snap.HasDrift {
		t.Fatalf("schema/has_drift = %d/%v", snap.SchemaVersion, snap.HasDrift)
	}
	if len(snap.Manifest.Defaults) != 4 {
		t.Fatalf("defaults entries = %d, want 4", len(snap.Manifest.Defaults))
	}
	byDomain := map[string]DefaultsEntry{}
	for _, entry := range snap.Manifest.Defaults {
		byDomain[entry.Domain] = entry
	}
	if !byDomain["NSGlobalDomain"].ExistedBefore || byDomain["NSGlobalDomain"].BackupRel != "NSGlobalDomain.plist" {
		t.Fatalf("NSGlobalDomain entry = %+v", byDomain["NSGlobalDomain"])
	}
	if !byDomain["com.apple.dock"].ExistedBefore {
		t.Fatalf("com.apple.dock entry = %+v", byDomain["com.apple.dock"])
	}
	if byDomain["com.apple.spaces"].ExistedBefore || byDomain["com.apple.WindowManager"].ExistedBefore {
		t.Fatalf("absent domains marked existed: %+v", byDomain)
	}
	if snap.Manifest.BrewBaseline == nil || snap.Manifest.BrewBaseline.Status != BrewStatusCaptured || snap.Manifest.BrewBaseline.Path != brewBaselineFile {
		t.Fatalf("brew baseline = %+v", snap.Manifest.BrewBaseline)
	}
	if _, err := os.Stat(filepath.Join(paths.StatePath("snapshots", "pre-install"), brewBaselineFile)); err != nil {
		t.Fatalf("baseline.Brewfile missing: %v", err)
	}
	plistPath := paths.StatePath("snapshots", "pre-install", "defaults", "NSGlobalDomain.plist")
	if _, err := os.Stat(plistPath); err != nil {
		t.Fatalf("defaults plist missing: %v", err)
	}
	var brewCmd *recordedCommand
	for i := range runner.commands {
		if runner.commands[i].name == "brew" {
			brewCmd = &runner.commands[i]
		}
	}
	if brewCmd == nil {
		t.Fatal("brew was not invoked")
	}
	foundFileArg := false
	for _, arg := range brewCmd.args {
		if strings.HasPrefix(arg, "--file=") && strings.HasSuffix(arg, string(filepath.Separator)+brewBaselineFile) {
			foundFileArg = true
		}
	}
	if !foundFileArg {
		t.Fatalf("brew args = %v, want --file=<snapshot-dir>/%s", brewCmd.args, brewBaselineFile)
	}
	envJoined := strings.Join(brewCmd.env, "\n")
	if !strings.Contains(envJoined, "HOMEBREW_NO_AUTO_UPDATE=1") || !strings.Contains(envJoined, "HOMEBREW_NO_ENV_HINTS=1") {
		t.Fatalf("brew env = %v", brewCmd.env)
	}
	manifestPath := paths.StatePath("manifest.json")
	if _, err := os.Stat(manifestPath); err != nil {
		t.Fatalf("active manifest missing: %v", err)
	}

	// Second pre-install capture must not overwrite existing keys or backups.
	originalPlist := readFile(t, plistPath)
	originalSnapshot := readFile(t, paths.StatePath("snapshots", "pre-install", "snapshot.json"))
	runner.defaults["NSGlobalDomain"] = map[string]string{"AppleShowAllExtensions": "0", "ExtraKey": "x"}
	again, err := manager.CapturePreInstall()
	if err != nil {
		t.Fatalf("second CapturePreInstall: %v", err)
	}
	if readFile(t, plistPath) != originalPlist {
		t.Fatal("pre-install defaults plist was overwritten")
	}
	if readFile(t, paths.StatePath("snapshots", "pre-install", "snapshot.json")) != originalSnapshot {
		t.Fatal("pre-install snapshot.json was overwritten")
	}
	if !again.CreatedAt.Equal(snap.CreatedAt) || again.Seq != snap.Seq {
		t.Fatalf("second pre-install changed metadata: %+v", again)
	}

	// Point-in-time capture copies drift.json verbatim and leaves pre-install intact.
	driftBytes := []byte("{\"schema_version\":1,\"files\":{}}\n")
	writeTestFile(t, paths.StatePath("drift.json"), string(driftBytes))
	pointInTime, err := manager.CaptureWithID("20261226T120000Z-pre-update", KindPreUpdate)
	if err != nil {
		t.Fatalf("CaptureWithID: %v", err)
	}
	if !pointInTime.HasDrift {
		t.Fatal("point-in-time snapshot HasDrift = false")
	}
	filesSnapshotDrift, err := os.ReadFile(paths.StatePath("snapshots", pointInTime.ID, "drift.json"))
	if err != nil || !bytes.Equal(filesSnapshotDrift, driftBytes) {
		t.Fatalf("snapshot drift copy = %q, %v", filesSnapshotDrift, err)
	}
	if readFile(t, paths.StatePath("snapshots", "pre-install", "snapshot.json")) != originalSnapshot {
		t.Fatal("point-in-time capture overwrote pre-install snapshot")
	}

	t.Run("missing brew degrades gracefully", func(t *testing.T) {
		paths2, _ := newTestPaths(t)
		runner2 := newFakeRunner(t)
		runner2.lookPaths["brew"] = ""
		mgr := NewWithRunner(paths2, runner2, &fakeLaunchctl{})
		s, err := mgr.CapturePreInstall()
		if err != nil {
			t.Fatalf("CapturePreInstall without brew: %v", err)
		}
		if s.Manifest.BrewBaseline == nil || s.Manifest.BrewBaseline.Status != BrewStatusSkippedNoBrew || s.Manifest.BrewBaseline.Path != brewBaselineFile {
			t.Fatalf("brew baseline = %+v", s.Manifest.BrewBaseline)
		}
		for _, cmd := range runner2.commands {
			if cmd.name == "brew" {
				t.Fatal("brew should not run when absent")
			}
		}
	})

	t.Run("brew failure surfaces error", func(t *testing.T) {
		paths3, _ := newTestPaths(t)
		runner3 := newFakeRunner(t)
		runner3.brewExit = 1
		runner3.brewStderr = "network down"
		mgr := NewWithRunner(paths3, runner3, &fakeLaunchctl{})
		if _, err := mgr.CapturePreInstall(); err == nil || !strings.Contains(err.Error(), "brew bundle dump failed") {
			t.Fatalf("CapturePreInstall brew error = %v", err)
		}
	})
}

func TestSnapshotOrderingAndDefaultRollbackTarget(t *testing.T) {
	paths, _ := newTestPaths(t)
	runner := newFakeRunner(t)
	runner.lookPaths["brew"] = ""
	manager := NewWithRunner(paths, runner, &fakeLaunchctl{})
	base := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	current := base
	manager.SetClock(func() time.Time { return current })

	if _, err := manager.CapturePreInstall(); err != nil {
		t.Fatalf("CapturePreInstall: %v", err)
	}
	if _, err := manager.CaptureWithID("zzz-early", KindManual); err != nil {
		t.Fatalf("capture zzz-early: %v", err)
	}
	current = base.Add(time.Second)
	if _, err := manager.CaptureWithID("aaa-late", KindManual); err != nil {
		t.Fatalf("capture aaa-late: %v", err)
	}
	snapshots, err := manager.ListSnapshots()
	if err != nil {
		t.Fatalf("ListSnapshots: %v", err)
	}
	var ids []string
	for _, snap := range snapshots {
		ids = append(ids, snap.ID)
	}
	want := "pre-install,zzz-early,aaa-late"
	if strings.Join(ids, ",") != want {
		t.Fatalf("snapshot order = %v, want %s", ids, want)
	}
	target, err := manager.Rollback("")
	if err != nil {
		t.Fatalf("Rollback default: %v", err)
	}
	if target.ID != "aaa-late" {
		t.Fatalf("default rollback target = %q, want aaa-late", target.ID)
	}

	t.Run("tie broken by seq then id", func(t *testing.T) {
		paths2, _ := newTestPaths(t)
		runner2 := newFakeRunner(t)
		runner2.lookPaths["brew"] = ""
		mgr := NewWithRunner(paths2, runner2, &fakeLaunchctl{})
		mgr.SetClock(func() time.Time { return base })
		if _, err := mgr.CapturePreInstall(); err != nil {
			t.Fatal(err)
		}
		if _, err := mgr.CaptureWithID("b", KindManual); err != nil {
			t.Fatal(err)
		}
		if _, err := mgr.CaptureWithID("a", KindManual); err != nil {
			t.Fatal(err)
		}
		snaps, err := mgr.ListSnapshots()
		if err != nil {
			t.Fatal(err)
		}
		got := []string{snaps[0].ID, snaps[1].ID, snaps[2].ID}
		if strings.Join(got, ",") != "pre-install,b,a" {
			t.Fatalf("tie order = %v", got)
		}
		if snaps[0].Seq >= snaps[1].Seq || snaps[1].Seq >= snaps[2].Seq {
			t.Fatalf("seq not monotonic: %d %d %d", snaps[0].Seq, snaps[1].Seq, snaps[2].Seq)
		}
	})

	t.Run("pre-install only fallback", func(t *testing.T) {
		paths3, _ := newTestPaths(t)
		runner3 := newFakeRunner(t)
		runner3.lookPaths["brew"] = ""
		mgr := NewWithRunner(paths3, runner3, &fakeLaunchctl{})
		if _, err := mgr.CapturePreInstall(); err != nil {
			t.Fatal(err)
		}
		target, err := mgr.Rollback("")
		if err != nil {
			t.Fatal(err)
		}
		if target.ID != "pre-install" {
			t.Fatalf("rollback target = %q, want pre-install", target.ID)
		}
	})
}

func TestRegisterCaptureRollbackPointInTimeAndPreInstall(t *testing.T) {
	paths, _ := newTestPaths(t)
	runner := newFakeRunner(t)
	runner.lookPaths["brew"] = ""
	launchctl := &fakeLaunchctl{}
	manager := NewWithRunner(paths, runner, launchctl)
	manager.SetClock(func() time.Time { return time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC) })

	configDir := paths.ConfigDir()
	dotfile := filepath.Join(configDir, "theme", "local.toml")
	writeTestFile(t, dotfile, "orig")
	if err := manager.RegisterFile(FileRegistration{Path: dotfile, TemplateRel: "theme/local.toml", Mode: 0o600}); err != nil {
		t.Fatalf("RegisterFile dotfile: %v", err)
	}
	writeTestFile(t, dotfile, "v1")

	blockFile := filepath.Join(configDir, "zshrc")
	writeTestFile(t, blockFile, "user-before\n")
	if err := manager.RegisterManagedBlock(ManagedBlockRegistration{Path: blockFile, BlockID: "env"}); err != nil {
		t.Fatalf("RegisterManagedBlock: %v", err)
	}
	start, end := defaultMarkers("env")
	if err := WriteManagedBlock(blockFile, "env", start, end, "export A=1\n"); err != nil {
		t.Fatalf("WriteManagedBlock: %v", err)
	}
	writeTestFile(t, blockFile, readFile(t, blockFile)+"user-after\n")

	createdFile := filepath.Join(configDir, "created.conf")
	if err := manager.RegisterFile(FileRegistration{Path: createdFile, TemplateRel: "created.conf"}); err != nil {
		t.Fatalf("RegisterFile created: %v", err)
	}
	writeTestFile(t, createdFile, "created")

	createdBlock := filepath.Join(configDir, "created-dot")
	if err := manager.RegisterManagedBlock(ManagedBlockRegistration{Path: createdBlock, BlockID: "only"}); err != nil {
		t.Fatalf("RegisterManagedBlock created: %v", err)
	}
	startOnly, endOnly := defaultMarkers("only")
	if err := WriteManagedBlock(createdBlock, "only", startOnly, endOnly, "only-block\n"); err != nil {
		t.Fatalf("WriteManagedBlock created: %v", err)
	}

	preDir := paths.StatePath("snapshots", "pre-install")
	preSnapshotBefore := readFile(t, filepath.Join(preDir, "snapshot.json"))
	if got := readFile(t, filepath.Join(preDir, "files", "home", strings.TrimPrefix(dotfile, paths.HomeDir()+string(filepath.Separator)))); got != "orig" {
		t.Fatalf("pre-install backup = %q, want orig", got)
	}

	// Re-registering after mutation must not rewrite pre-install backup.
	writeTestFile(t, dotfile, "v1-mutated")
	if err := manager.RegisterFile(FileRegistration{Path: dotfile, TemplateRel: "theme/local.toml", Mode: 0o600}); err != nil {
		t.Fatalf("re-register file: %v", err)
	}
	if readFile(t, filepath.Join(preDir, "snapshot.json")) != preSnapshotBefore {
		t.Fatal("re-registration modified pre-install snapshot")
	}
	writeTestFile(t, dotfile, "v1")

	driftOriginal := `{"schema_version":1,"files":{"x":{"template_rel":"x","applied":"abc"}}}` + "\n"
	writeTestFile(t, paths.StatePath("drift.json"), driftOriginal)

	snap, err := manager.CaptureWithID("snap1", KindManual)
	if err != nil {
		t.Fatalf("CaptureWithID: %v", err)
	}
	if len(snap.Manifest.Files) != 2 || len(snap.Manifest.ManagedBlocks) != 2 {
		t.Fatalf("snapshot manifest counts = %d files, %d blocks", len(snap.Manifest.Files), len(snap.Manifest.ManagedBlocks))
	}
	for _, entry := range snap.Manifest.Files {
		if entry.Path == dotfile && (!entry.OnDisk || entry.BackupRel == "") {
			t.Fatalf("dotfile snapshot entry = %+v", entry)
		}
	}
	for _, entry := range snap.Manifest.ManagedBlocks {
		if entry.Path == blockFile && !strings.Contains(entry.BlockContent, "export A=1") {
			t.Fatalf("block content = %q", entry.BlockContent)
		}
	}
	// Dot/template mode preserved in snapshot backup.
	backupInfo, err := os.Stat(filepath.Join(paths.StatePath("snapshots", "snap1"), "files", "home", strings.TrimPrefix(dotfile, paths.HomeDir()+string(filepath.Separator))))
	if err != nil {
		t.Fatalf("snapshot backup missing: %v", err)
	}
	if backupInfo.Mode().Perm() != 0o600 {
		t.Fatalf("snapshot backup mode = %v, want 0600", backupInfo.Mode().Perm())
	}

	// Mutate everything after snapshot.
	writeTestFile(t, dotfile, "v2")
	writeTestFile(t, createdFile, "created2")
	if err := WriteManagedBlock(blockFile, "env", start, end, "export A=2\n"); err != nil {
		t.Fatalf("WriteManagedBlock: %v", err)
	}
	writeTestFile(t, blockFile, strings.Replace(readFile(t, blockFile), "user-after\n", "user-after-edited\n", 1))
	writeTestFile(t, paths.StatePath("drift.json"), "changed-drift")

	// Add a file after the snapshot; point-in-time rollback must undo it.
	lateFile := filepath.Join(configDir, "late.conf")
	if err := manager.RegisterFile(FileRegistration{Path: lateFile, TemplateRel: "late.conf"}); err != nil {
		t.Fatalf("RegisterFile late: %v", err)
	}
	writeTestFile(t, lateFile, "late")

	if _, err := manager.Rollback("snap1"); err != nil {
		t.Fatalf("Rollback snap1: %v", err)
	}
	if got := readFile(t, dotfile); got != "v1" {
		t.Fatalf("dotfile after point-in-time rollback = %q, want v1", got)
	}
	if got := readFile(t, createdFile); got != "created" {
		t.Fatalf("created file after rollback = %q, want created", got)
	}
	if _, err := os.Stat(lateFile); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("late file still exists after point-in-time rollback: %v", err)
	}
	blockAfter := readFile(t, blockFile)
	if !strings.Contains(blockAfter, "export A=1") || strings.Contains(blockAfter, "export A=2") {
		t.Fatalf("block after point-in-time rollback:\n%s", blockAfter)
	}
	if !strings.Contains(blockAfter, "user-after-edited") || !strings.Contains(blockAfter, "user-before") {
		t.Fatalf("user edits outside markers clobbered:\n%s", blockAfter)
	}
	if got := readFile(t, paths.StatePath("drift.json")); got != driftOriginal {
		t.Fatalf("drift.json after rollback = %q, want verbatim snapshot", got)
	}
	manifest, err := manager.LoadManifest()
	if err != nil {
		t.Fatal(err)
	}
	if len(manifest.Files) != 2 || len(manifest.ManagedBlocks) != 2 {
		t.Fatalf("manifest after rollback = %+v", manifest)
	}

	// Pre-install rollback restores pre-state, strips blocks preserving edits,
	// deletes created files, and clears drift.
	if _, err := manager.Rollback("pre-install"); err != nil {
		t.Fatalf("Rollback pre-install: %v", err)
	}
	if got := readFile(t, dotfile); got != "orig" {
		t.Fatalf("dotfile after pre-install rollback = %q, want orig", got)
	}
	if _, err := os.Stat(createdFile); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("created file exists after pre-install rollback: %v", err)
	}
	if _, err := os.Stat(createdBlock); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("created block file exists after pre-install rollback: %v", err)
	}
	blockAfter = readFile(t, blockFile)
	if strings.Contains(blockAfter, "export A=") || strings.Contains(blockAfter, "shikkui:env") {
		t.Fatalf("block still present after pre-install rollback:\n%s", blockAfter)
	}
	if !strings.Contains(blockAfter, "user-before") || !strings.Contains(blockAfter, "user-after-edited") {
		t.Fatalf("user edits lost after pre-install rollback:\n%s", blockAfter)
	}
	if _, err := os.Stat(paths.StatePath("drift.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("drift.json not removed: %v", err)
	}
	manifest, err = manager.LoadManifest()
	if err != nil {
		t.Fatal(err)
	}
	if len(manifest.Files) != 0 || len(manifest.ManagedBlocks) != 0 || len(manifest.LaunchAgents) != 0 || len(manifest.Defaults) != 0 {
		t.Fatalf("manifest not empty after pre-install rollback: %+v", manifest)
	}
	// Snapshot history remains intact for uninstall --restore.
	if _, err := manager.ListSnapshots(); err != nil {
		t.Fatalf("ListSnapshots after rollback: %v", err)
	}
	if _, err := os.Stat(filepath.Join(preDir, "snapshot.json")); err != nil {
		t.Fatalf("pre-install snapshot removed: %v", err)
	}
}

func TestLaunchAgentRollbackAndLaunchctlFallbacks(t *testing.T) {
	paths, home := newTestPaths(t)
	runner := newFakeRunner(t)
	runner.lookPaths["brew"] = ""
	runner.launchctlHandler = func(args []string) CommandResult { return CommandResult{} }
	manager := NewWithRunner(paths, runner, nil)
	manager.SetUID(func() int { return 501 })
	manager.SetClock(func() time.Time { return time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC) })

	plist := filepath.Join(home, "Library", "LaunchAgents", "com.example.agent.plist")
	program := filepath.Join(home, "bin", "agent")
	writeTestFile(t, plist, "orig-plist")
	writeTestFile(t, program, "#!/bin/sh\n")
	if err := manager.RegisterLaunchAgent(LaunchAgentRegistration{Label: "com.example.agent", PlistPath: plist, ProgramPaths: []string{program}}); err != nil {
		t.Fatalf("RegisterLaunchAgent: %v", err)
	}
	writeTestFile(t, plist, "mutated-plist")
	if _, err := manager.CaptureWithID("snap", KindManual); err != nil {
		t.Fatalf("CaptureWithID: %v", err)
	}
	writeTestFile(t, plist, "later-plist")
	if _, err := manager.Rollback("snap"); err != nil {
		t.Fatalf("Rollback snap: %v", err)
	}
	if got := readFile(t, plist); got != "mutated-plist" {
		t.Fatalf("plist after snap rollback = %q", got)
	}
	if _, err := manager.Rollback("pre-install"); err != nil {
		t.Fatalf("Rollback pre-install: %v", err)
	}
	if got := readFile(t, plist); got != "orig-plist" {
		t.Fatalf("plist after pre-install rollback = %q", got)
	}
	var launchctlCalls [][]string
	for _, cmd := range runner.commands {
		if cmd.name == "launchctl" {
			for _, arg := range cmd.args {
				if arg == "-w" {
					t.Fatalf("launchctl called with -w: %v", cmd.args)
				}
			}
			launchctlCalls = append(launchctlCalls, cmd.args)
		}
	}
	if len(launchctlCalls) < 4 {
		t.Fatalf("launchctl calls = %v", launchctlCalls)
	}
	if got := strings.Join(launchctlCalls[0], " "); got != "bootout gui/501 "+plist {
		t.Fatalf("first launchctl call = %q", got)
	}
	if got := strings.Join(launchctlCalls[1], " "); got != "bootstrap gui/501 "+plist {
		t.Fatalf("second launchctl call = %q", got)
	}

	t.Run("unload already unloaded no fallback", func(t *testing.T) {
		var calls [][]string
		r := &scriptRunner{run: func(name string, args []string, env []string) (CommandResult, error) {
			calls = append(calls, append([]string{name}, args...))
			return CommandResult{ExitCode: 3, Stderr: []byte("Boot-out failed: 3: No such process")}, nil
		}}
		lc := newExecLaunchctl(r)
		if err := lc.Unload(501, "/tmp/a.plist"); err != nil {
			t.Fatalf("Unload: %v", err)
		}
		if len(calls) != 1 {
			t.Fatalf("calls = %v, want only bootout", calls)
		}
	})

	t.Run("unload fallback without -w", func(t *testing.T) {
		var calls [][]string
		r := &scriptRunner{run: func(name string, args []string, env []string) (CommandResult, error) {
			calls = append(calls, append([]string{name}, args...))
			if args[0] == "bootout" {
				return CommandResult{ExitCode: 1, Stderr: []byte("operation not permitted")}, nil
			}
			return CommandResult{}, nil
		}}
		lc := newExecLaunchctl(r)
		if err := lc.Unload(501, "/tmp/a.plist"); err != nil {
			t.Fatalf("Unload: %v", err)
		}
		if len(calls) != 2 || strings.Join(calls[1], " ") != "launchctl unload /tmp/a.plist" {
			t.Fatalf("calls = %v", calls)
		}
		if strings.Contains(strings.Join(calls[1], " "), "-w") {
			t.Fatalf("fallback passed -w: %v", calls[1])
		}
	})

	t.Run("load already loaded no fallback", func(t *testing.T) {
		var calls [][]string
		r := &scriptRunner{run: func(name string, args []string, env []string) (CommandResult, error) {
			calls = append(calls, append([]string{name}, args...))
			return CommandResult{ExitCode: 1, Stderr: []byte("service already loaded")}, nil
		}}
		lc := newExecLaunchctl(r)
		if err := lc.Load(501, "/tmp/a.plist"); err != nil {
			t.Fatalf("Load: %v", err)
		}
		if len(calls) != 1 {
			t.Fatalf("calls = %v, want only bootstrap", calls)
		}
	})

	t.Run("load fallback without -w", func(t *testing.T) {
		var calls [][]string
		r := &scriptRunner{run: func(name string, args []string, env []string) (CommandResult, error) {
			calls = append(calls, append([]string{name}, args...))
			if args[0] == "bootstrap" {
				return CommandResult{ExitCode: 5, Stderr: []byte("bad bootstrap")}, nil
			}
			return CommandResult{}, nil
		}}
		lc := newExecLaunchctl(r)
		if err := lc.Load(501, "/tmp/a.plist"); err != nil {
			t.Fatalf("Load: %v", err)
		}
		if len(calls) != 2 || strings.Join(calls[1], " ") != "launchctl load /tmp/a.plist" {
			t.Fatalf("calls = %v", calls)
		}
	})
}

type scriptRunner struct {
	run func(name string, args []string, env []string) (CommandResult, error)
}

func (s *scriptRunner) LookPath(file string) (string, error) { return file, nil }
func (s *scriptRunner) Run(name string, args []string, extraEnv []string) (CommandResult, error) {
	return s.run(name, args, extraEnv)
}

func TestDefaultsExactRestoreAndFailures(t *testing.T) {
	paths, _ := newTestPaths(t)
	runner := newFakeRunner(t)
	runner.lookPaths["brew"] = ""
	target := filepath.Join(paths.HomeDir(), "Library", "Preferences", "com.example.prefs.plist")
	runner.defaults[target] = map[string]string{"a": "1", "b": "2"}
	manager := NewWithRunner(paths, runner, &fakeLaunchctl{})
	manager.SetClock(func() time.Time { return time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC) })

	if err := manager.RegisterDefaults(DefaultsRegistration{Domain: "com.example.prefs", Target: target}); err != nil {
		t.Fatalf("RegisterDefaults: %v", err)
	}
	pre, err := manager.ReadSnapshot("pre-install")
	if err != nil {
		t.Fatalf("ReadSnapshot: %v", err)
	}
	if len(pre.Manifest.Defaults) != 1 {
		t.Fatalf("pre defaults = %+v", pre.Manifest.Defaults)
	}
	entry := pre.Manifest.Defaults[0]
	if !entry.ExistedBefore || !strings.HasPrefix(entry.BackupRel, "com.example.prefs-") || !strings.HasSuffix(entry.BackupRel, ".plist") {
		t.Fatalf("pre defaults entry = %+v", entry)
	}
	backupPath := paths.StatePath("snapshots", "pre-install", "defaults", entry.BackupRel)
	if _, err := os.Stat(backupPath); err != nil {
		t.Fatalf("defaults backup missing: %v", err)
	}

	// Mutate domain by adding key c and changing a; defaults import merges, so
	// restore must delete c before import.
	runner.defaults[target]["a"] = "9"
	runner.defaults[target]["c"] = "3"
	before := len(runner.commands)
	if _, err := manager.Rollback("pre-install"); err != nil {
		t.Fatalf("Rollback pre-install: %v", err)
	}
	got := runner.defaults[target]
	if len(got) != 2 || got["a"] != "1" || got["b"] != "2" {
		t.Fatalf("restored defaults = %+v", got)
	}
	var restoreCmds []string
	for _, cmd := range runner.commands[before:] {
		restoreCmds = append(restoreCmds, cmd.name+" "+strings.Join(cmd.args, " "))
	}
	joined := strings.Join(restoreCmds, "\n")
	deleteIdx := strings.Index(joined, "delete "+target+" c")
	importIdx := strings.Index(joined, "import "+target+" "+backupPath)
	if deleteIdx < 0 || importIdx < 0 || deleteIdx > importIdx {
		t.Fatalf("restore command order:\n%s", joined)
	}

	t.Run("absent domain deleted idempotently", func(t *testing.T) {
		paths2, _ := newTestPaths(t)
		runner2 := newFakeRunner(t)
		runner2.lookPaths["brew"] = ""
		absentTarget := filepath.Join(paths2.HomeDir(), "Library", "Preferences", "com.example.absent.plist")
		mgr := NewWithRunner(paths2, runner2, &fakeLaunchctl{})
		if err := mgr.RegisterDefaults(DefaultsRegistration{Domain: "com.example.absent", Target: absentTarget}); err != nil {
			t.Fatalf("RegisterDefaults absent: %v", err)
		}
		// Simulate shikkui creating the domain and plist file.
		runner2.defaults[absentTarget] = map[string]string{"x": "1"}
		writeTestFile(t, absentTarget, "plist")
		if _, err := mgr.Rollback("pre-install"); err != nil {
			t.Fatalf("Rollback pre-install absent: %v", err)
		}
		if _, ok := runner2.defaults[absentTarget]; ok {
			t.Fatal("absent domain still exists after restore")
		}
		if _, err := os.Stat(absentTarget); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("explicit plist file still exists: %v", err)
		}
		// Second delete against already-absent domain must be a no-op success.
		if err := mgr.deleteDefaultsDomain(absentTarget); err != nil {
			t.Fatalf("deleteDefaultsDomain absent: %v", err)
		}
	})
}

func TestParseTopLevelDictKeys(t *testing.T) {
	xmlData := []byte(`<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0">
<dict>
	<key>top1</key>
	<dict>
		<key>nested1</key>
		<string>x</string>
		<key>nested2</key>
		<string>y</string>
	</dict>
	<key>top2</key>
	<array>
		<dict>
			<key>arrayNested</key>
			<string>z</string>
		</dict>
	</array>
</dict>
</plist>
`)
	keys, err := parseTopLevelDictKeys(xmlData)
	if err != nil {
		t.Fatalf("parseTopLevelDictKeys: %v", err)
	}
	if strings.Join(keys, ",") != "top1,top2" {
		t.Fatalf("keys = %v, want top1,top2", keys)
	}
}

func TestContainmentValidation(t *testing.T) {
	paths, _ := newTestPaths(t)
	runner := newFakeRunner(t)
	runner.lookPaths["brew"] = ""
	manager := NewWithRunner(paths, runner, &fakeLaunchctl{})

	invalidIDs := []string{"", ".", "..", "../x", "a/b", "a\\b"}
	for _, id := range invalidIDs {
		if _, err := manager.CaptureWithID(id, KindManual); err == nil {
			t.Fatalf("CaptureWithID(%q) succeeded, want error", id)
		}
		if _, err := manager.Rollback(id); err == nil {
			t.Fatalf("Rollback(%q) succeeded, want error", id)
		}
	}
	if _, err := manager.CaptureWithID("ok", KindPreInstall); err == nil {
		t.Fatal("CaptureWithID with kind pre-install succeeded")
	}
	if err := manager.RegisterDefaults(DefaultsRegistration{Domain: "../bad", Target: "../bad"}); err == nil {
		t.Fatal("RegisterDefaults invalid domain succeeded")
	}
	if err := manager.RegisterDefaults(DefaultsRegistration{Domain: "ok", Target: "relative/path.plist"}); err == nil {
		t.Fatal("RegisterDefaults relative target succeeded")
	}

	t.Run("symlinked snapshot directory rejected", func(t *testing.T) {
		paths2, _ := newTestPaths(t)
		runner2 := newFakeRunner(t)
		runner2.lookPaths["brew"] = ""
		mgr := NewWithRunner(paths2, runner2, &fakeLaunchctl{})
		if _, err := mgr.CapturePreInstall(); err != nil {
			t.Fatal(err)
		}
		outside := t.TempDir()
		writeTestFile(t, filepath.Join(outside, "snapshot.json"), `{"schema_version":1,"id":"evil","kind":"manual"}`)
		link := paths2.StatePath("snapshots", "evil")
		if err := os.Symlink(outside, link); err != nil {
			t.Fatalf("symlink: %v", err)
		}
		if _, err := mgr.ListSnapshots(); err == nil {
			t.Fatal("ListSnapshots followed symlinked snapshot directory")
		}
	})

	t.Run("home relative canonicalizes symlinked home", func(t *testing.T) {
		root := t.TempDir()
		realHome := filepath.Join(root, "real-home")
		if err := os.MkdirAll(realHome, 0o755); err != nil {
			t.Fatal(err)
		}
		linkHome := filepath.Join(root, "link-home")
		if err := os.Symlink(realHome, linkHome); err != nil {
			t.Fatal(err)
		}
		paths2, err := state.ResolveUser(func(key string) string {
			if key == state.HomeEnv {
				return linkHome
			}
			return ""
		})
		if err != nil {
			t.Fatal(err)
		}
		rel, err := HomeRelative(paths2.HomeDir(), filepath.Join(linkHome, ".config", "shikkui", "file"))
		if err != nil {
			t.Fatal(err)
		}
		if rel != filepath.Join("home", ".config", "shikkui", "file") {
			t.Fatalf("HomeRelative = %q, want home/.config/shikkui/file", rel)
		}
	})

	t.Run("duplicate snapshot id rejected", func(t *testing.T) {
		paths3, _ := newTestPaths(t)
		runner3 := newFakeRunner(t)
		runner3.lookPaths["brew"] = ""
		mgr := NewWithRunner(paths3, runner3, &fakeLaunchctl{})
		if _, err := mgr.CaptureWithID("dup", KindManual); err != nil {
			t.Fatal(err)
		}
		if _, err := mgr.CaptureWithID("dup", KindManual); err == nil {
			t.Fatal("duplicate snapshot id succeeded")
		}
	})
}

func TestUninstallRestoreAndWithoutRestore(t *testing.T) {
	t.Run("restore reverts baseline and removes state", func(t *testing.T) {
		paths, _ := newTestPaths(t)
		runner := newFakeRunner(t)
		runner.lookPaths["brew"] = ""
		mgr := NewWithRunner(paths, runner, &fakeLaunchctl{})
		mgr.SetClock(func() time.Time { return time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC) })

		configDir := paths.ConfigDir()
		dotfile := filepath.Join(configDir, "dotfile")
		writeTestFile(t, dotfile, "orig")
		if err := mgr.RegisterFile(FileRegistration{Path: dotfile, TemplateRel: "dotfile"}); err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, dotfile, "managed")
		created := filepath.Join(configDir, "created")
		if err := mgr.RegisterFile(FileRegistration{Path: created, TemplateRel: "created"}); err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, created, "created")

		zshrc := filepath.Join(configDir, "zshrc")
		writeTestFile(t, zshrc, "user\n")
		if err := mgr.RegisterManagedBlock(ManagedBlockRegistration{Path: zshrc, BlockID: "b"}); err != nil {
			t.Fatal(err)
		}
		start, end := defaultMarkers("b")
		if err := WriteManagedBlock(zshrc, "b", start, end, "block\n"); err != nil {
			t.Fatal(err)
		}

		plist := filepath.Join(paths.HomeDir(), "Library", "LaunchAgents", "com.example.created.plist")
		if err := mgr.RegisterLaunchAgent(LaunchAgentRegistration{Label: "com.example.created", PlistPath: plist, ProgramPaths: []string{filepath.Join(paths.HomeDir(), "bin", "p")}}); err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, plist, "plist-created")

		target := filepath.Join(paths.HomeDir(), "Library", "Preferences", "com.example.u.plist")
		runner.defaults[target] = map[string]string{"orig": "1"}
		if err := mgr.RegisterDefaults(DefaultsRegistration{Domain: "com.example.u", Target: target}); err != nil {
			t.Fatal(err)
		}
		runner.defaults[target]["added"] = "2"

		writeTestFile(t, paths.StatePath("drift.json"), `{"schema_version":1,"files":{}}`)
		writeTestFile(t, paths.StatePath("backups", "dotfile.bak.1"), "backup")
		untracked := filepath.Join(configDir, "untracked.txt")
		writeTestFile(t, untracked, "keep")
		emptyDir := filepath.Join(configDir, "emptydir")
		if err := os.MkdirAll(emptyDir, 0o755); err != nil {
			t.Fatal(err)
		}

		if err := mgr.Uninstall(true); err != nil {
			t.Fatalf("Uninstall(true): %v", err)
		}
		if got := readFile(t, dotfile); got != "orig" {
			t.Fatalf("dotfile = %q, want orig", got)
		}
		if _, err := os.Stat(created); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("created file exists: %v", err)
		}
		zshrcContent := readFile(t, zshrc)
		if strings.Contains(zshrcContent, "shikkui:b") || !strings.Contains(zshrcContent, "user") {
			t.Fatalf("zshrc content = %q", zshrcContent)
		}
		if _, err := os.Stat(plist); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("agent plist exists: %v", err)
		}
		if got := runner.defaults[target]; len(got) != 1 || got["orig"] != "1" {
			t.Fatalf("defaults after uninstall restore = %+v", got)
		}
		if _, err := os.Stat(paths.StateDir()); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("StateDir exists after uninstall: %v", err)
		}
		if _, err := os.Stat(emptyDir); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("empty shikkui dir remains: %v", err)
		}
		if _, err := os.Stat(untracked); err != nil {
			t.Fatalf("untracked file removed: %v", err)
		}
		for _, cmd := range runner.commands {
			if cmd.name == "brew" && len(cmd.args) > 0 && cmd.args[0] == "uninstall" {
				t.Fatalf("uninstall invoked brew: %v", cmd)
			}
		}
	})

	t.Run("without restore keeps user files and defaults", func(t *testing.T) {
		paths, _ := newTestPaths(t)
		runner := newFakeRunner(t)
		runner.lookPaths["brew"] = ""
		mgr := NewWithRunner(paths, runner, &fakeLaunchctl{})
		configDir := paths.ConfigDir()
		dotfile := filepath.Join(configDir, "dotfile")
		writeTestFile(t, dotfile, "orig")
		if err := mgr.RegisterFile(FileRegistration{Path: dotfile, TemplateRel: "dotfile"}); err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, dotfile, "managed")
		created := filepath.Join(configDir, "created")
		if err := mgr.RegisterFile(FileRegistration{Path: created, TemplateRel: "created"}); err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, created, "created")
		blockFile := filepath.Join(configDir, "created-block")
		if err := mgr.RegisterManagedBlock(ManagedBlockRegistration{Path: blockFile, BlockID: "x"}); err != nil {
			t.Fatal(err)
		}
		start, end := defaultMarkers("x")
		if err := WriteManagedBlock(blockFile, "x", start, end, "block\n"); err != nil {
			t.Fatal(err)
		}
		plist := filepath.Join(paths.HomeDir(), "Library", "LaunchAgents", "com.example.nr.plist")
		if err := mgr.RegisterLaunchAgent(LaunchAgentRegistration{Label: "com.example.nr", PlistPath: plist, ProgramPaths: []string{filepath.Join(paths.HomeDir(), "bin", "p")}}); err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, plist, "plist")
		target := filepath.Join(paths.HomeDir(), "Library", "Preferences", "com.example.nr.plist")
		runner.defaults[target] = map[string]string{"orig": "1"}
		if err := mgr.RegisterDefaults(DefaultsRegistration{Domain: "com.example.nr", Target: target}); err != nil {
			t.Fatal(err)
		}
		runner.defaults[target]["added"] = "2"
		before := len(runner.commands)
		if err := mgr.Uninstall(false); err != nil {
			t.Fatalf("Uninstall(false): %v", err)
		}
		if got := readFile(t, dotfile); got != "managed" {
			t.Fatalf("pre-existing dotfile restored or removed: %q", got)
		}
		if _, err := os.Stat(created); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("created file exists: %v", err)
		}
		if _, err := os.Stat(blockFile); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("created block file exists: %v", err)
		}
		if _, err := os.Stat(plist); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("agent plist exists: %v", err)
		}
		if got := runner.defaults[target]; got["added"] != "2" || got["orig"] != "1" {
			t.Fatalf("defaults mutated during uninstall without restore: %+v", got)
		}
		for _, cmd := range runner.commands[before:] {
			if cmd.name == defaultsBinary {
				t.Fatalf("uninstall without restore invoked defaults: %v", cmd)
			}
		}
		if _, err := os.Stat(paths.StateDir()); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("StateDir exists after uninstall: %v", err)
		}
	})
}

func stateDirEntries(t *testing.T, paths state.Paths) []string {
	t.Helper()
	entries, err := os.ReadDir(paths.StateDir())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		t.Fatalf("read state dir: %v", err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func TestStagedCaptureFailureCleanup(t *testing.T) {
	t.Run("pre-install brew failure leaves no orphan directory", func(t *testing.T) {
		paths, _ := newTestPaths(t)
		runner := newFakeRunner(t)
		runner.brewExit = 1
		runner.brewStderr = "network failure"
		manager := NewWithRunner(paths, runner, &fakeLaunchctl{})

		if _, err := manager.CapturePreInstall(); err == nil {
			t.Fatal("CapturePreInstall succeeded despite brew failure")
		}
		if _, err := os.Stat(paths.StatePath("snapshots", "pre-install")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("orphaned pre-install directory exists after failure: %v", err)
		}
		for _, name := range stateDirEntries(t, paths) {
			if strings.Contains(name, "stage") {
				t.Fatalf("leftover staging entry %q", name)
			}
		}
		if snapshots, err := manager.ListSnapshots(); err != nil || len(snapshots) != 0 {
			t.Fatalf("ListSnapshots after failed capture = %v, %v", snapshots, err)
		}

		runner.brewExit = 0
		snap, err := manager.CapturePreInstall()
		if err != nil {
			t.Fatalf("retry CapturePreInstall: %v", err)
		}
		if snap.ID != PreInstallID {
			t.Fatalf("retry snapshot = %+v", snap)
		}
		snapshots, err := manager.ListSnapshots()
		if err != nil || len(snapshots) != 1 || snapshots[0].ID != PreInstallID {
			t.Fatalf("ListSnapshots after retry = %v, %v", snapshots, err)
		}
	})

	t.Run("point-in-time mid-capture failure cleans stage", func(t *testing.T) {
		paths, _ := newTestPaths(t)
		runner := newFakeRunner(t)
		runner.lookPaths["brew"] = ""
		manager := NewWithRunner(paths, runner, &fakeLaunchctl{})
		if _, err := manager.CapturePreInstall(); err != nil {
			t.Fatal(err)
		}
		valid := paths.ConfigPath("valid.conf")
		writeTestFile(t, valid, "valid")
		dirTarget := paths.ConfigPath("directory.conf")
		if err := os.MkdirAll(dirTarget, 0o755); err != nil {
			t.Fatal(err)
		}
		manifest, err := manager.LoadManifest()
		if err != nil {
			t.Fatal(err)
		}
		manifest.Files = append(manifest.Files,
			FileEntry{Path: valid, TemplateRel: "valid.conf", ExistedBefore: true, OnDisk: true},
			FileEntry{Path: dirTarget, TemplateRel: "directory.conf", ExistedBefore: true, OnDisk: true},
		)
		if err := manager.saveManifest(manifest); err != nil {
			t.Fatal(err)
		}
		if _, err := manager.CaptureWithID("fail-point", KindManual); err == nil {
			t.Fatal("CaptureWithID succeeded with directory entry")
		}
		if _, err := os.Stat(paths.StatePath("snapshots", "fail-point")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("orphaned snapshot directory exists: %v", err)
		}
		for _, name := range stateDirEntries(t, paths) {
			if strings.Contains(name, "stage") {
				t.Fatalf("leftover staging entry %q", name)
			}
		}
		if snapshots, err := manager.ListSnapshots(); err != nil || len(snapshots) != 1 || snapshots[0].ID != PreInstallID {
			t.Fatalf("ListSnapshots after failed point capture = %v, %v", snapshots, err)
		}
		manifest.Files = []FileEntry{{Path: valid, TemplateRel: "valid.conf", ExistedBefore: true, OnDisk: true}}
		if err := manager.saveManifest(manifest); err != nil {
			t.Fatal(err)
		}
		snap, err := manager.CaptureWithID("ok-point", KindManual)
		if err != nil {
			t.Fatalf("retry CaptureWithID: %v", err)
		}
		if snap.ID != "ok-point" {
			t.Fatalf("snapshot = %+v", snap)
		}
		if snapshots, err := manager.ListSnapshots(); err != nil || len(snapshots) != 2 {
			t.Fatalf("ListSnapshots after retry = %v, %v", snapshots, err)
		}
	})

	t.Run("failed first registration leaves no pre-install directory", func(t *testing.T) {
		paths, _ := newTestPaths(t)
		runner := newFakeRunner(t)
		runner.lookPaths["brew"] = ""
		manager := NewWithRunner(paths, runner, &fakeLaunchctl{})
		dirTarget := paths.ConfigPath("directory.conf")
		if err := os.MkdirAll(dirTarget, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := manager.RegisterFile(FileRegistration{Path: dirTarget, TemplateRel: "x"}); err == nil {
			t.Fatal("RegisterFile directory succeeded")
		}
		if _, err := os.Stat(paths.StatePath("snapshots", "pre-install")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("orphaned pre-install directory exists: %v", err)
		}
		for _, name := range stateDirEntries(t, paths) {
			if strings.Contains(name, "stage") {
				t.Fatalf("leftover staging entry %q", name)
			}
		}
		valid := paths.ConfigPath("valid.conf")
		writeTestFile(t, valid, "x")
		if err := manager.RegisterFile(FileRegistration{Path: valid, TemplateRel: "valid.conf"}); err != nil {
			t.Fatalf("retry RegisterFile: %v", err)
		}
		if snapshots, err := manager.ListSnapshots(); err != nil || len(snapshots) != 1 {
			t.Fatalf("ListSnapshots after retry = %v, %v", snapshots, err)
		}
	})
}

func TestUninstallWithoutRestorePreservesPreexistingLaunchAgent(t *testing.T) {
	paths, home := newTestPaths(t)
	runner := newFakeRunner(t)
	runner.lookPaths["brew"] = ""
	launchctl := &fakeLaunchctl{}
	manager := NewWithRunner(paths, runner, launchctl)

	existingPlist := filepath.Join(home, "Library", "LaunchAgents", "com.example.existing.plist")
	writeTestFile(t, existingPlist, "orig")
	if err := manager.RegisterLaunchAgent(LaunchAgentRegistration{Label: "com.example.existing", PlistPath: existingPlist, ProgramPaths: []string{filepath.Join(home, "bin", "p")}}); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, existingPlist, "managed")

	createdPlist := filepath.Join(home, "Library", "LaunchAgents", "com.example.created.plist")
	if err := manager.RegisterLaunchAgent(LaunchAgentRegistration{Label: "com.example.created", PlistPath: createdPlist, ProgramPaths: []string{filepath.Join(home, "bin", "p")}}); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, createdPlist, "created")

	if err := manager.Uninstall(false); err != nil {
		t.Fatalf("Uninstall(false): %v", err)
	}
	if got := readFile(t, existingPlist); got != "managed" {
		t.Fatalf("pre-existing plist after uninstall = %q, want managed", got)
	}
	if _, err := os.Stat(createdPlist); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("created plist exists: %v", err)
	}
	for _, unloaded := range launchctl.unloaded {
		if unloaded == existingPlist {
			t.Fatalf("pre-existing launch agent %q was unloaded/removed", existingPlist)
		}
	}
	foundCreated := false
	for _, unloaded := range launchctl.unloaded {
		if unloaded == createdPlist {
			foundCreated = true
		}
	}
	if !foundCreated {
		t.Fatalf("created launch agent was not unloaded: %v", launchctl.unloaded)
	}
}

func TestRollbackAndUninstallPathValidation(t *testing.T) {
	setup := func(t *testing.T) (state.Paths, *Manager, *fakeRunner, string) {
		t.Helper()
		paths, home := newTestPaths(t)
		runner := newFakeRunner(t)
		runner.lookPaths["brew"] = ""
		manager := NewWithRunner(paths, runner, &fakeLaunchctl{})
		manager.SetClock(func() time.Time { return time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC) })
		if _, err := manager.CapturePreInstall(); err != nil {
			t.Fatal(err)
		}
		victim := filepath.Join(home, "Documents", "victim.txt")
		writeTestFile(t, victim, "keep")
		return paths, manager, runner, victim
	}

	t.Run("active-only file removal during pre-install rollback", func(t *testing.T) {
		_, manager, _, victim := setup(t)
		manifest, err := manager.LoadManifest()
		if err != nil {
			t.Fatal(err)
		}
		manifest.Files = append(manifest.Files, FileEntry{Path: victim, TemplateRel: "victim", ExistedBefore: false})
		if err := manager.saveManifest(manifest); err != nil {
			t.Fatal(err)
		}
		if _, err := manager.Rollback("pre-install"); !errors.Is(err, state.ErrProtectedPath) {
			t.Fatalf("Rollback pre-install error = %v, want ErrProtectedPath", err)
		}
		if got := readFile(t, victim); got != "keep" {
			t.Fatalf("protected victim modified: %q", got)
		}
	})

	t.Run("active-only file removal and backup restore during point rollback", func(t *testing.T) {
		paths, manager, _, victim := setup(t)
		if _, err := manager.CaptureWithID("snap", KindManual); err != nil {
			t.Fatal(err)
		}
		manifest, err := manager.LoadManifest()
		if err != nil {
			t.Fatal(err)
		}
		manifest.Files = append(manifest.Files, FileEntry{Path: victim, TemplateRel: "victim", ExistedBefore: false})
		if err := manager.saveManifest(manifest); err != nil {
			t.Fatal(err)
		}
		if _, err := manager.Rollback("snap"); !errors.Is(err, state.ErrProtectedPath) {
			t.Fatalf("Rollback snap error = %v, want ErrProtectedPath", err)
		}
		if got := readFile(t, victim); got != "keep" {
			t.Fatalf("protected victim modified: %q", got)
		}
		snap, err := manager.loadSnapshot("snap")
		if err != nil {
			t.Fatal(err)
		}
		snap.Manifest.Files = append(snap.Manifest.Files, FileEntry{Path: victim, TemplateRel: "victim", ExistedBefore: true, OnDisk: true, BackupRel: "home/victim"})
		dir, err := manager.snapshotDir("snap")
		if err != nil {
			t.Fatal(err)
		}
		if err := writeSnapshotJSON(dir, snap); err != nil {
			t.Fatal(err)
		}
		if _, err := manager.Rollback("snap"); !errors.Is(err, state.ErrProtectedPath) {
			t.Fatalf("Rollback snap backup error = %v, want ErrProtectedPath", err)
		}
		if got := readFile(t, victim); got != "keep" {
			t.Fatalf("protected victim modified by backup restore: %q", got)
		}
		_ = paths
	})

	t.Run("uninstall file removal rejects protected path", func(t *testing.T) {
		paths, manager, _, victim := setup(t)
		manifest, err := manager.LoadManifest()
		if err != nil {
			t.Fatal(err)
		}
		manifest.Files = append(manifest.Files, FileEntry{Path: victim, TemplateRel: "victim", ExistedBefore: false})
		if err := manager.saveManifest(manifest); err != nil {
			t.Fatal(err)
		}
		if err := manager.Uninstall(false); !errors.Is(err, state.ErrProtectedPath) {
			t.Fatalf("Uninstall error = %v, want ErrProtectedPath", err)
		}
		if got := readFile(t, victim); got != "keep" {
			t.Fatalf("protected victim removed: %q", got)
		}
		if _, err := os.Stat(paths.StateDir()); err != nil {
			t.Fatalf("state dir removed after failed uninstall: %v", err)
		}
	})

	t.Run("explicit defaults target rejects protected path", func(t *testing.T) {
		paths, manager, runner, _ := setup(t)
		protectedPlist := filepath.Join(paths.HomeDir(), "Documents", "com.example.prot.plist")
		writeTestFile(t, protectedPlist, "plist")
		pre, err := manager.loadSnapshot("pre-install")
		if err != nil {
			t.Fatal(err)
		}
		pre.Manifest.Defaults = append(pre.Manifest.Defaults, DefaultsEntry{
			Domain:        "com.example.prot",
			Target:        protectedPlist,
			ExistedBefore: false,
			BackupRel:     "",
		})
		preDir, err := manager.snapshotDir("pre-install")
		if err != nil {
			t.Fatal(err)
		}
		if err := writeSnapshotJSON(preDir, pre); err != nil {
			t.Fatal(err)
		}
		if _, err := manager.Rollback("pre-install"); !errors.Is(err, state.ErrProtectedPath) {
			t.Fatalf("Rollback pre-install defaults error = %v, want ErrProtectedPath", err)
		}
		if got := readFile(t, protectedPlist); got != "plist" {
			t.Fatalf("protected defaults plist modified: %q", got)
		}
		if err := manager.deleteDefaultsDomain(protectedPlist); !errors.Is(err, state.ErrProtectedPath) {
			t.Fatalf("deleteDefaultsDomain error = %v, want ErrProtectedPath", err)
		}
		if got := readFile(t, protectedPlist); got != "plist" {
			t.Fatalf("protected defaults plist deleted: %q", got)
		}
		if len(runner.commands) == 0 {
			t.Fatal("expected previous defaults captures")
		}
	})

	t.Run("active defaults with only domain normalizes before delete", func(t *testing.T) {
		paths, manager, runner, _ := setup(t)
		if _, err := manager.CaptureWithID("snap-domain", KindManual); err != nil {
			t.Fatal(err)
		}
		manifest, err := manager.LoadManifest()
		if err != nil {
			t.Fatal(err)
		}
		manifest.Defaults = append(manifest.Defaults, DefaultsEntry{Domain: "com.example.domainonly", ExistedBefore: false})
		if err := manager.saveManifest(manifest); err != nil {
			t.Fatal(err)
		}
		before := len(runner.commands)
		if _, err := manager.Rollback("snap-domain"); err != nil {
			t.Fatalf("Rollback snap-domain: %v", err)
		}
		for _, cmd := range runner.commands[before:] {
			if cmd.name == defaultsBinary && len(cmd.args) > 1 && cmd.args[1] == "" {
				t.Fatalf("defaults called with empty target: %v", cmd.args)
			}
		}
		_ = paths
	})
}

func TestCanonicalManagedPaths(t *testing.T) {
	paths, home := newTestPaths(t)
	aliasParent := t.TempDir()
	aliasHome := filepath.Join(aliasParent, "home-alias")
	if err := os.Symlink(home, aliasHome); err != nil {
		t.Fatal(err)
	}
	runner := newFakeRunner(t)
	runner.lookPaths["brew"] = ""
	manager := NewWithRunner(paths, runner, &fakeLaunchctl{})

	canonicalFile := paths.ConfigPath("dotfile")
	writeTestFile(t, canonicalFile, "orig")
	aliasFile := filepath.Join(aliasHome, ".config", "shikkui", "dotfile")
	if err := manager.RegisterFile(FileRegistration{Path: aliasFile, TemplateRel: "dotfile"}); err != nil {
		t.Fatalf("RegisterFile alias: %v", err)
	}
	pre, err := manager.loadSnapshot("pre-install")
	if err != nil {
		t.Fatal(err)
	}
	if len(pre.Manifest.Files) != 1 || pre.Manifest.Files[0].Path != canonicalFile {
		t.Fatalf("pre files = %+v, want canonical %q", pre.Manifest.Files, canonicalFile)
	}
	if pre.Manifest.Files[0].BackupRel != filepath.Join("home", ".config", "shikkui", "dotfile") {
		t.Fatalf("backup rel = %q", pre.Manifest.Files[0].BackupRel)
	}
	backupBefore := readFile(t, filepath.Join(paths.StatePath("snapshots", "pre-install"), "files", pre.Manifest.Files[0].BackupRel))
	writeTestFile(t, canonicalFile, "mutated")
	if err := manager.RegisterFile(FileRegistration{Path: aliasFile, TemplateRel: "dotfile"}); err != nil {
		t.Fatalf("second RegisterFile alias: %v", err)
	}
	pre2, err := manager.loadSnapshot("pre-install")
	if err != nil {
		t.Fatal(err)
	}
	if len(pre2.Manifest.Files) != 1 {
		t.Fatalf("duplicate pre files: %+v", pre2.Manifest.Files)
	}
	if got := readFile(t, filepath.Join(paths.StatePath("snapshots", "pre-install"), "files", pre2.Manifest.Files[0].BackupRel)); got != backupBefore || got != "orig" {
		t.Fatalf("write-once backup overwritten: %q, want orig", got)
	}
	active, err := manager.LoadManifest()
	if err != nil {
		t.Fatal(err)
	}
	if len(active.Files) != 1 || active.Files[0].Path != canonicalFile {
		t.Fatalf("active files = %+v", active.Files)
	}

	blockFile := paths.ConfigPath("zshrc")
	writeTestFile(t, blockFile, "user\n")
	aliasBlock := filepath.Join(aliasHome, ".config", "shikkui", "zshrc")
	if err := manager.RegisterManagedBlock(ManagedBlockRegistration{Path: aliasBlock, BlockID: "b"}); err != nil {
		t.Fatal(err)
	}
	pre3, err := manager.loadSnapshot("pre-install")
	if err != nil {
		t.Fatal(err)
	}
	if len(pre3.Manifest.ManagedBlocks) != 1 || pre3.Manifest.ManagedBlocks[0].Path != blockFile {
		t.Fatalf("managed block path = %+v, want %q", pre3.Manifest.ManagedBlocks, blockFile)
	}

	plist := filepath.Join(home, "Library", "LaunchAgents", "com.example.canon.plist")
	writeTestFile(t, plist, "plist")
	aliasPlist := filepath.Join(aliasHome, "Library", "LaunchAgents", "com.example.canon.plist")
	program := filepath.Join(home, "bin", "agent")
	aliasProgram := filepath.Join(aliasHome, "bin", "agent")
	if err := manager.RegisterLaunchAgent(LaunchAgentRegistration{Label: "com.example.canon", PlistPath: aliasPlist, ProgramPaths: []string{aliasProgram}}); err != nil {
		t.Fatal(err)
	}
	pre4, err := manager.loadSnapshot("pre-install")
	if err != nil {
		t.Fatal(err)
	}
	idx := findAgentIndex(pre4.Manifest.LaunchAgents, "com.example.canon", plist)
	if idx < 0 {
		t.Fatalf("launch agent not canonicalized: %+v", pre4.Manifest.LaunchAgents)
	}
	if pre4.Manifest.LaunchAgents[idx].ProgramPaths[0] != program {
		t.Fatalf("program path = %q, want %q", pre4.Manifest.LaunchAgents[idx].ProgramPaths[0], program)
	}

	defaultsTarget := filepath.Join(home, "prefs", "com.example.canon.plist")
	runner.defaults[defaultsTarget] = map[string]string{"a": "1"}
	aliasDefaults := filepath.Join(aliasHome, "prefs", "com.example.canon.plist")
	if err := manager.RegisterDefaults(DefaultsRegistration{Domain: "com.example.canon", Target: aliasDefaults}); err != nil {
		t.Fatalf("RegisterDefaults alias: %v", err)
	}
	pre5, err := manager.loadSnapshot("pre-install")
	if err != nil {
		t.Fatal(err)
	}
	if got := findDefaultsIndex(pre5.Manifest.Defaults, defaultsKey("com.example.canon", defaultsTarget)); got < 0 {
		t.Fatalf("defaults target not canonicalized: %+v", pre5.Manifest.Defaults)
	}
}

func TestDefaultsExistsErrorsAreFailClosed(t *testing.T) {
	paths, _ := newTestPaths(t)
	runner := newFakeRunner(t)
	runner.lookPaths["brew"] = ""
	manager := NewWithRunner(paths, runner, &fakeLaunchctl{})
	runner.defaultsReadFailure = &CommandResult{ExitCode: 1, Stderr: []byte("Operation not permitted")}

	if err := manager.RegisterDefaults(DefaultsRegistration{Domain: "com.apple.dock", Target: "com.apple.dock"}); err == nil || !strings.Contains(err.Error(), "defaults read") {
		t.Fatalf("RegisterDefaults error = %v, want defaults read failure", err)
	}
	if _, err := os.Stat(paths.StatePath("snapshots", "pre-install")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("orphaned pre-install directory exists: %v", err)
	}
	for _, name := range stateDirEntries(t, paths) {
		if strings.Contains(name, "stage") {
			t.Fatalf("leftover staging entry %q", name)
		}
	}
	if _, err := manager.CapturePreInstall(); err == nil || !strings.Contains(err.Error(), "defaults read") {
		t.Fatalf("CapturePreInstall error = %v, want defaults read failure", err)
	}

	t.Run("restore keeps existing domain on read failure", func(t *testing.T) {
		paths2, _ := newTestPaths(t)
		runner2 := newFakeRunner(t)
		runner2.lookPaths["brew"] = ""
		mgr := NewWithRunner(paths2, runner2, &fakeLaunchctl{})
		target := filepath.Join(paths2.HomeDir(), "prefs", "com.example.failclosed.plist")
		runner2.defaults[target] = map[string]string{"a": "1"}
		if err := mgr.RegisterDefaults(DefaultsRegistration{Domain: "com.example.failclosed", Target: target}); err != nil {
			t.Fatal(err)
		}
		runner2.defaultsReadFailure = &CommandResult{ExitCode: 1, Stderr: []byte("Operation not permitted")}
		if _, err := mgr.Rollback("pre-install"); err == nil || !strings.Contains(err.Error(), "defaults read") {
			t.Fatalf("Rollback error = %v, want defaults read failure", err)
		}
		if got := runner2.defaults[target]; len(got) != 1 || got["a"] != "1" {
			t.Fatalf("domain modified after failed read: %+v", got)
		}
		if err := mgr.deleteDefaultsDomain(target); err == nil || !strings.Contains(err.Error(), "defaults read") {
			t.Fatalf("deleteDefaultsDomain error = %v, want defaults read failure", err)
		}
		if got := runner2.defaults[target]; len(got) != 1 {
			t.Fatalf("domain deleted after failed read: %+v", got)
		}
	})
}

func TestManagedBlockSecondRegistrationOnCreatedFile(t *testing.T) {
	t.Run("created file stays existedBefore false and is deleted", func(t *testing.T) {
		paths, _ := newTestPaths(t)
		runner := newFakeRunner(t)
		runner.lookPaths["brew"] = ""
		manager := NewWithRunner(paths, runner, &fakeLaunchctl{})
		path := paths.ConfigPath("created-block-file")
		if err := manager.RegisterManagedBlock(ManagedBlockRegistration{Path: path, BlockID: "one"}); err != nil {
			t.Fatal(err)
		}
		start, end := defaultMarkers("one")
		if err := WriteManagedBlock(path, "one", start, end, "one\n"); err != nil {
			t.Fatal(err)
		}
		if err := manager.RegisterManagedBlock(ManagedBlockRegistration{Path: path, BlockID: "two"}); err != nil {
			t.Fatal(err)
		}
		start2, end2 := defaultMarkers("two")
		if err := WriteManagedBlock(path, "two", start2, end2, "two\n"); err != nil {
			t.Fatal(err)
		}
		pre, err := manager.loadSnapshot("pre-install")
		if err != nil {
			t.Fatal(err)
		}
		if len(pre.Manifest.ManagedBlocks) != 2 {
			t.Fatalf("blocks = %+v", pre.Manifest.ManagedBlocks)
		}
		for _, entry := range pre.Manifest.ManagedBlocks {
			if entry.ExistedBefore || entry.BackupRel != "" {
				t.Fatalf("second block corrupted pre-install metadata: %+v", entry)
			}
		}
		if _, err := manager.Rollback("pre-install"); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("created block file left behind: %v", err)
		}
	})

	t.Run("existing file inherits backup for second block", func(t *testing.T) {
		paths, _ := newTestPaths(t)
		runner := newFakeRunner(t)
		runner.lookPaths["brew"] = ""
		manager := NewWithRunner(paths, runner, &fakeLaunchctl{})
		path := paths.ConfigPath("existing-block-file")
		writeTestFile(t, path, "user\n")
		if err := manager.RegisterManagedBlock(ManagedBlockRegistration{Path: path, BlockID: "one"}); err != nil {
			t.Fatal(err)
		}
		start, end := defaultMarkers("one")
		if err := WriteManagedBlock(path, "one", start, end, "one\n"); err != nil {
			t.Fatal(err)
		}
		if err := manager.RegisterManagedBlock(ManagedBlockRegistration{Path: path, BlockID: "two"}); err != nil {
			t.Fatal(err)
		}
		start2, end2 := defaultMarkers("two")
		if err := WriteManagedBlock(path, "two", start2, end2, "two\n"); err != nil {
			t.Fatal(err)
		}
		pre, err := manager.loadSnapshot("pre-install")
		if err != nil {
			t.Fatal(err)
		}
		if len(pre.Manifest.ManagedBlocks) != 2 {
			t.Fatalf("blocks = %+v", pre.Manifest.ManagedBlocks)
		}
		for _, entry := range pre.Manifest.ManagedBlocks {
			if !entry.ExistedBefore || entry.BackupRel != filepath.Join("home", ".config", "shikkui", "existing-block-file") {
				t.Fatalf("second block did not inherit backup: %+v", entry)
			}
		}
		if _, err := manager.Rollback("pre-install"); err != nil {
			t.Fatal(err)
		}
		if got := readFile(t, path); got != "user\n" {
			t.Fatalf("existing file after rollback = %q, want user", got)
		}
	})
}

func TestCaptureKindPreInstallRejected(t *testing.T) {
	paths, _ := newTestPaths(t)
	runner := newFakeRunner(t)
	runner.lookPaths["brew"] = ""
	manager := NewWithRunner(paths, runner, &fakeLaunchctl{})
	if _, err := manager.Capture(KindPreInstall); err == nil {
		t.Fatal("Capture(pre-install) succeeded")
	}
	if _, err := manager.Capture("explicit", KindPreInstall); err == nil {
		t.Fatal("Capture(id, pre-install) succeeded")
	}
	if _, err := manager.CaptureWithID("explicit", KindPreInstall); err == nil {
		t.Fatal("CaptureWithID(id, pre-install) succeeded")
	}
	if snapshots, err := manager.ListSnapshots(); err != nil || len(snapshots) != 0 {
		t.Fatalf("snapshots after rejected captures = %v, %v", snapshots, err)
	}
	if entries, err := os.ReadDir(paths.StatePath("snapshots")); err == nil && len(entries) != 0 {
		t.Fatalf("snapshots directory got entries: %v", entries)
	}
}

func TestDistinctDefaultsTargetsSameDomain(t *testing.T) {
	paths, _ := newTestPaths(t)
	runner := newFakeRunner(t)
	runner.lookPaths["brew"] = ""
	manager := NewWithRunner(paths, runner, &fakeLaunchctl{})
	target1 := filepath.Join(paths.HomeDir(), "prefs", "com.example.shared.plist")
	target2 := filepath.Join(paths.HomeDir(), "prefs", "nested", "com.example.shared.plist")
	runner.defaults[target1] = map[string]string{"one": "1"}
	runner.defaults[target2] = map[string]string{"two": "2"}
	if err := manager.RegisterDefaults(DefaultsRegistration{Domain: "com.example.shared", Target: target1}); err != nil {
		t.Fatal(err)
	}
	if err := manager.RegisterDefaults(DefaultsRegistration{Domain: "com.example.shared", Target: target2}); err != nil {
		t.Fatal(err)
	}
	pre, err := manager.loadSnapshot("pre-install")
	if err != nil {
		t.Fatal(err)
	}
	if len(pre.Manifest.Defaults) != 2 {
		t.Fatalf("defaults entries = %+v", pre.Manifest.Defaults)
	}
	rels := map[string]bool{}
	for _, entry := range pre.Manifest.Defaults {
		if entry.BackupRel == "" {
			t.Fatalf("missing backup rel: %+v", entry)
		}
		if rels[entry.BackupRel] {
			t.Fatalf("colliding backup rel %q: %+v", entry.BackupRel, pre.Manifest.Defaults)
		}
		rels[entry.BackupRel] = true
		backup := filepath.Join(paths.StatePath("snapshots", "pre-install", "defaults"), entry.BackupRel)
		if _, err := os.Stat(backup); err != nil {
			t.Fatalf("backup %q missing: %v", backup, err)
		}
	}
	runner.defaults[target1]["extra"] = "x"
	runner.defaults[target2]["extra"] = "y"
	if _, err := manager.Rollback("pre-install"); err != nil {
		t.Fatal(err)
	}
	if got := runner.defaults[target1]; len(got) != 1 || got["one"] != "1" {
		t.Fatalf("target1 restored = %+v", got)
	}
	if got := runner.defaults[target2]; len(got) != 1 || got["two"] != "2" {
		t.Fatalf("target2 restored = %+v", got)
	}
}

func TestExecLaunchctlFallbackErrorReporting(t *testing.T) {
	t.Run("unload fallback failure uses fallback output", func(t *testing.T) {
		calls := 0
		r := &scriptRunner{run: func(name string, args []string, env []string) (CommandResult, error) {
			calls++
			if args[0] == "bootout" {
				return CommandResult{ExitCode: 1, Stderr: []byte("primary-bootout")}, nil
			}
			return CommandResult{ExitCode: 1, Stderr: []byte("fallback-unload")}, nil
		}}
		err := newExecLaunchctl(r).Unload(501, "/tmp/a.plist")
		if err == nil || !strings.Contains(err.Error(), "launchctl unload") || !strings.Contains(err.Error(), "fallback-unload") {
			t.Fatalf("Unload error = %v, want fallback unload output", err)
		}
		if calls != 2 {
			t.Fatalf("calls = %d", calls)
		}
	})

	t.Run("unload fallback exec error is wrapped", func(t *testing.T) {
		calls := 0
		r := &scriptRunner{run: func(name string, args []string, env []string) (CommandResult, error) {
			calls++
			if args[0] == "bootout" {
				return CommandResult{ExitCode: 1, Stderr: []byte("primary-bootout")}, nil
			}
			return CommandResult{}, errors.New("runner failed")
		}}
		err := newExecLaunchctl(r).Unload(501, "/tmp/a.plist")
		if err == nil || !strings.Contains(err.Error(), "launchctl unload") || !strings.Contains(err.Error(), "runner failed") {
			t.Fatalf("Unload error = %v, want wrapped runner error", err)
		}
	})

	t.Run("load fallback failure uses fallback output", func(t *testing.T) {
		r := &scriptRunner{run: func(name string, args []string, env []string) (CommandResult, error) {
			if args[0] == "bootstrap" {
				return CommandResult{ExitCode: 1, Stderr: []byte("primary-bootstrap")}, nil
			}
			return CommandResult{ExitCode: 1, Stderr: []byte("fallback-load")}, nil
		}}
		err := newExecLaunchctl(r).Load(501, "/tmp/a.plist")
		if err == nil || !strings.Contains(err.Error(), "launchctl load") || !strings.Contains(err.Error(), "fallback-load") {
			t.Fatalf("Load error = %v, want fallback load output", err)
		}
	})

	t.Run("load fallback exec error is wrapped", func(t *testing.T) {
		r := &scriptRunner{run: func(name string, args []string, env []string) (CommandResult, error) {
			if args[0] == "bootstrap" {
				return CommandResult{ExitCode: 1, Stderr: []byte("primary-bootstrap")}, nil
			}
			return CommandResult{}, errors.New("runner failed")
		}}
		err := newExecLaunchctl(r).Load(501, "/tmp/a.plist")
		if err == nil || !strings.Contains(err.Error(), "launchctl load") || !strings.Contains(err.Error(), "runner failed") {
			t.Fatalf("Load error = %v, want wrapped runner error", err)
		}
	})
}

func TestEnsureChildRejectsDanglingSymlinkEscape(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	link := filepath.Join(root, "dangling-link")
	if err := os.Symlink(filepath.Join(outside, "missing-target"), link); err != nil {
		t.Fatal(err)
	}
	if err := ensureChild(root, filepath.Join(link, "file")); err == nil {
		t.Fatal("ensureChild accepted dangling symlink escaping root")
	}
}

func TestUninstallRestoreFailsClosedOnPreInstallLoadErrors(t *testing.T) {
	t.Run("corrupt pre-install snapshot does not wipe state", func(t *testing.T) {
		paths, _ := newTestPaths(t)
		runner := newFakeRunner(t)
		runner.lookPaths["brew"] = ""
		manager := NewWithRunner(paths, runner, &fakeLaunchctl{})
		if _, err := manager.CapturePreInstall(); err != nil {
			t.Fatal(err)
		}
		preDir := paths.StatePath("snapshots", "pre-install")
		backupDir := filepath.Join(preDir, "files")
		if err := os.MkdirAll(backupDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(backupDir, "keep"), []byte("backup"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(preDir, "snapshot.json"), []byte("{corrupt"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := manager.Uninstall(true); err == nil {
			t.Fatal("Uninstall(true) succeeded with corrupt pre-install snapshot")
		}
		if _, err := os.Stat(paths.StateDir()); err != nil {
			t.Fatalf("StateDir removed after failed uninstall: %v", err)
		}
		if got := readFile(t, filepath.Join(backupDir, "keep")); got != "backup" {
			t.Fatalf("backup file lost: %q", got)
		}
		if _, err := os.Stat(filepath.Join(preDir, "snapshot.json")); err != nil {
			t.Fatalf("pre-install snapshot lost: %v", err)
		}
	})

	t.Run("missing pre-install and empty manifest cleans state", func(t *testing.T) {
		paths, _ := newTestPaths(t)
		manager := NewWithRunner(paths, newFakeRunner(t), &fakeLaunchctl{})
		if err := os.MkdirAll(paths.StateDir(), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := manager.saveManifest(emptyManifest()); err != nil {
			t.Fatal(err)
		}
		if err := manager.Uninstall(true); err != nil {
			t.Fatalf("Uninstall(true) with absent pre-install: %v", err)
		}
		if _, err := os.Stat(paths.StateDir()); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("StateDir remains: %v", err)
		}
	})

	t.Run("missing pre-install with active entries fails closed", func(t *testing.T) {
		paths, _ := newTestPaths(t)
		manager := NewWithRunner(paths, newFakeRunner(t), &fakeLaunchctl{})
		manifest := emptyManifest()
		manifest.Files = append(manifest.Files, FileEntry{Path: paths.ConfigPath("x"), TemplateRel: "x", ExistedBefore: false})
		if err := manager.saveManifest(manifest); err != nil {
			t.Fatal(err)
		}
		if err := manager.Uninstall(true); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("Uninstall(true) error = %v, want ErrNotExist", err)
		}
		if _, err := os.Stat(paths.StateDir()); err != nil {
			t.Fatalf("StateDir removed on missing pre-install with active entries: %v", err)
		}
	})
}

func TestRevertLaunchAgentFailClosed(t *testing.T) {
	paths, home := newTestPaths(t)
	runner := newFakeRunner(t)
	runner.lookPaths["brew"] = ""
	launchctl := &fakeLaunchctl{}
	manager := NewWithRunner(paths, runner, launchctl)
	manager.SetUID(func() int { return 501 })
	snapDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(snapDir, filesDir), 0o755); err != nil {
		t.Fatal(err)
	}
	plist := filepath.Join(home, "Library", "LaunchAgents", "com.example.preexisting.plist")
	writeTestFile(t, plist, "orig-plist")
	entry := LaunchAgentEntry{Label: "com.example.preexisting", PlistPath: plist, ExistedBefore: true}

	if err := manager.revertLaunchAgent(snapDir, entry); err == nil {
		t.Fatal("revertLaunchAgent succeeded with empty BackupRel for pre-existing plist")
	}
	if len(launchctl.unloaded) != 0 {
		t.Fatalf("pre-existing agent unloaded despite missing backup: %v", launchctl.unloaded)
	}
	if got := readFile(t, plist); got != "orig-plist" {
		t.Fatalf("pre-existing plist modified: %q", got)
	}

	entry.BackupRel = filepath.Join("home", "missing.plist")
	if err := manager.revertLaunchAgent(snapDir, entry); err == nil || !strings.Contains(err.Error(), "backup unreadable") {
		t.Fatalf("revertLaunchAgent unreadable backup error = %v", err)
	}
	if len(launchctl.unloaded) != 0 {
		t.Fatalf("pre-existing agent unloaded despite unreadable backup: %v", launchctl.unloaded)
	}
	if got := readFile(t, plist); got != "orig-plist" {
		t.Fatalf("pre-existing plist modified: %q", got)
	}

	backupRel := filepath.Join("home", "Library", "LaunchAgents", "com.example.preexisting.plist")
	writeTestFile(t, filepath.Join(snapDir, filesDir, backupRel), "backup-plist")
	entry.BackupRel = backupRel
	if err := manager.revertLaunchAgent(snapDir, entry); err != nil {
		t.Fatalf("revertLaunchAgent valid backup: %v", err)
	}
	if got := readFile(t, plist); got != "backup-plist" {
		t.Fatalf("plist not restored: %q", got)
	}
	if len(launchctl.unloaded) != 1 || len(launchctl.loaded) != 1 {
		t.Fatalf("launchctl unload/load calls = %v / %v", launchctl.unloaded, launchctl.loaded)
	}
	if launchctl.uids[0] != 501 {
		t.Fatalf("launchctl uid = %d", launchctl.uids[0])
	}
}

func TestActiveOnlyExistedBeforeMissingBackupFails(t *testing.T) {
	t.Run("files during pre-install rollback", func(t *testing.T) {
		paths, _ := newTestPaths(t)
		runner := newFakeRunner(t)
		runner.lookPaths["brew"] = ""
		manager := NewWithRunner(paths, runner, &fakeLaunchctl{})
		if _, err := manager.CapturePreInstall(); err != nil {
			t.Fatal(err)
		}
		file := paths.ConfigPath("existing.conf")
		writeTestFile(t, file, "orig")
		manifest, err := manager.LoadManifest()
		if err != nil {
			t.Fatal(err)
		}
		manifest.Files = append(manifest.Files, FileEntry{
			Path: file, TemplateRel: "existing.conf", ExistedBefore: true, BackupRel: "",
		})
		if err := manager.saveManifest(manifest); err != nil {
			t.Fatal(err)
		}
		if _, err := manager.Rollback("pre-install"); err == nil || !strings.Contains(err.Error(), "no pre-install backup") {
			t.Fatalf("Rollback pre-install error = %v, want missing backup", err)
		}
		if got := readFile(t, file); got != "orig" {
			t.Fatalf("file modified: %q", got)
		}
		active, err := manager.LoadManifest()
		if err != nil {
			t.Fatal(err)
		}
		if len(active.Files) != 1 || active.Files[0].Path != file {
			t.Fatalf("manifest cleared before failure: %+v", active.Files)
		}
	})

	t.Run("defaults during point-in-time rollback", func(t *testing.T) {
		paths, _ := newTestPaths(t)
		runner := newFakeRunner(t)
		runner.lookPaths["brew"] = ""
		manager := NewWithRunner(paths, runner, &fakeLaunchctl{})
		if _, err := manager.CapturePreInstall(); err != nil {
			t.Fatal(err)
		}
		if _, err := manager.CaptureWithID("snap", KindManual); err != nil {
			t.Fatal(err)
		}
		runner.defaults["com.example.missing"] = map[string]string{"live": "1"}
		manifest, err := manager.LoadManifest()
		if err != nil {
			t.Fatal(err)
		}
		manifest.Defaults = append(manifest.Defaults, DefaultsEntry{
			Domain: "com.example.missing", Target: "com.example.missing", ExistedBefore: true, BackupRel: "",
		})
		if err := manager.saveManifest(manifest); err != nil {
			t.Fatal(err)
		}
		if _, err := manager.Rollback("snap"); err == nil || !strings.Contains(err.Error(), "no pre-install backup") {
			t.Fatalf("Rollback snap error = %v, want missing backup", err)
		}
		if got := runner.defaults["com.example.missing"]; len(got) != 1 || got["live"] != "1" {
			t.Fatalf("defaults modified: %+v", got)
		}
		active, err := manager.LoadManifest()
		if err != nil {
			t.Fatal(err)
		}
		if len(active.Defaults) != 1 || active.Defaults[0].Domain != "com.example.missing" {
			t.Fatalf("manifest overwritten before failure: %+v", active.Defaults)
		}
	})
}

func TestDefaultsKeyDomainOnlyDeduplication(t *testing.T) {
	if got := defaultsKey("com.example.d", ""); got != "target:com.example.d" {
		t.Fatalf("defaultsKey(domain, \"\") = %q, want target:com.example.d", got)
	}
	if got := defaultsKey(" com.example.d ", " "); got != "target:com.example.d" {
		t.Fatalf("defaultsKey(trimmed) = %q", got)
	}
	if defaultsKey("com.example.d", "") != defaultsKey("com.example.d", "com.example.d") {
		t.Fatalf("domain-only key differs from normalized target key")
	}

	t.Run("pre-install rollback skips duplicate domain-only entry", func(t *testing.T) {
		paths, _ := newTestPaths(t)
		runner := newFakeRunner(t)
		runner.lookPaths["brew"] = ""
		manager := NewWithRunner(paths, runner, &fakeLaunchctl{})
		const domain = "com.example.dedup-pre"
		runner.defaults[domain] = map[string]string{"a": "1"}
		if err := manager.RegisterDefaults(DefaultsRegistration{Domain: domain}); err != nil {
			t.Fatal(err)
		}
		manifest, err := manager.LoadManifest()
		if err != nil {
			t.Fatal(err)
		}
		manifest.Defaults = append(manifest.Defaults, DefaultsEntry{
			Domain: domain, Target: "", ExistedBefore: false,
		})
		if err := manager.saveManifest(manifest); err != nil {
			t.Fatal(err)
		}
		runner.defaults[domain]["extra"] = "x"
		if _, err := manager.Rollback("pre-install"); err != nil {
			t.Fatalf("Rollback pre-install: %v", err)
		}
		if got := runner.defaults[domain]; len(got) != 1 || got["a"] != "1" {
			t.Fatalf("domain after rollback = %+v, want original a=1", got)
		}
	})

	t.Run("point rollback skips duplicate domain-only entry", func(t *testing.T) {
		paths, _ := newTestPaths(t)
		runner := newFakeRunner(t)
		runner.lookPaths["brew"] = ""
		manager := NewWithRunner(paths, runner, &fakeLaunchctl{})
		manager.SetClock(func() time.Time { return time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC) })
		const domain = "com.example.dedup-point"
		runner.defaults[domain] = map[string]string{"a": "1"}
		if err := manager.RegisterDefaults(DefaultsRegistration{Domain: domain}); err != nil {
			t.Fatal(err)
		}
		if _, err := manager.CaptureWithID("snap", KindManual); err != nil {
			t.Fatal(err)
		}
		runner.defaults[domain]["extra"] = "x"
		manifest, err := manager.LoadManifest()
		if err != nil {
			t.Fatal(err)
		}
		manifest.Defaults = append(manifest.Defaults, DefaultsEntry{
			Domain: domain, Target: "", ExistedBefore: false,
		})
		if err := manager.saveManifest(manifest); err != nil {
			t.Fatal(err)
		}
		if _, err := manager.Rollback("snap"); err != nil {
			t.Fatalf("Rollback snap: %v", err)
		}
		if got := runner.defaults[domain]; len(got) != 1 || got["a"] != "1" {
			t.Fatalf("domain after point rollback = %+v, want original a=1", got)
		}
	})
}

func TestPointInTimeLaunchAgentPrevalidatesBackupBeforeUnload(t *testing.T) {
	paths, home := newTestPaths(t)
	runner := newFakeRunner(t)
	runner.lookPaths["brew"] = ""
	launchctl := &fakeLaunchctl{}
	manager := NewWithRunner(paths, runner, launchctl)
	manager.SetUID(func() int { return 501 })
	manager.SetClock(func() time.Time { return time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC) })

	plist := filepath.Join(home, "Library", "LaunchAgents", "com.example.validate.plist")
	writeTestFile(t, plist, "orig")
	if err := manager.RegisterLaunchAgent(LaunchAgentRegistration{Label: "com.example.validate", PlistPath: plist, ProgramPaths: []string{filepath.Join(home, "bin", "p")}}); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, plist, "snapshot-plist")
	if _, err := manager.CaptureWithID("snap", KindManual); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, plist, "live")

	snap, err := manager.loadSnapshot("snap")
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Manifest.LaunchAgents) != 1 {
		t.Fatalf("snapshot launch agents = %+v", snap.Manifest.LaunchAgents)
	}
	originalBackup := snap.Manifest.LaunchAgents[0].BackupRel
	if originalBackup == "" {
		t.Fatal("snapshot backup rel empty")
	}
	snapDir, err := manager.snapshotDir("snap")
	if err != nil {
		t.Fatal(err)
	}

	for _, badRel := range []string{filepath.Join("home", "missing.plist"), filepath.Join("..", "escape")} {
		snap.Manifest.LaunchAgents[0].BackupRel = badRel
		if err := writeSnapshotJSON(snapDir, snap); err != nil {
			t.Fatal(err)
		}
		if _, err := manager.Rollback("snap"); err == nil {
			t.Fatalf("Rollback snap with backup %q succeeded", badRel)
		}
		if len(launchctl.unloaded) != 0 || len(launchctl.loaded) != 0 {
			t.Fatalf("launchctl called before backup validation: unloaded=%v loaded=%v", launchctl.unloaded, launchctl.loaded)
		}
		if got := readFile(t, plist); got != "live" {
			t.Fatalf("live plist modified: %q", got)
		}
	}

	snap.Manifest.LaunchAgents[0].BackupRel = originalBackup
	if err := writeSnapshotJSON(snapDir, snap); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.Rollback("snap"); err != nil {
		t.Fatalf("Rollback snap valid backup: %v", err)
	}
	if got := readFile(t, plist); got != "snapshot-plist" {
		t.Fatalf("plist after rollback = %q, want snapshot-plist", got)
	}
	if len(launchctl.unloaded) != 1 || len(launchctl.loaded) != 1 {
		t.Fatalf("launchctl calls = unloaded %v loaded %v", launchctl.unloaded, launchctl.loaded)
	}
}

func TestListSnapshotsIgnoresDSStore(t *testing.T) {
	paths, _ := newTestPaths(t)
	runner := newFakeRunner(t)
	runner.lookPaths["brew"] = ""
	manager := NewWithRunner(paths, runner, &fakeLaunchctl{})
	if _, err := manager.CapturePreInstall(); err != nil {
		t.Fatal(err)
	}
	dsStore := paths.StatePath("snapshots", ".DS_Store")
	writeTestFile(t, dsStore, "finder-junk")
	if snapshots, err := manager.ListSnapshots(); err != nil || len(snapshots) != 1 || snapshots[0].ID != PreInstallID {
		t.Fatalf("ListSnapshots with regular .DS_Store = %v, %v", snapshots, err)
	}
	if _, err := manager.CaptureWithID("snap", KindManual); err != nil {
		t.Fatalf("CaptureWithID with .DS_Store: %v", err)
	}
	snapshots, err := manager.ListSnapshots()
	if err != nil || len(snapshots) != 2 || snapshots[0].ID != PreInstallID || snapshots[1].ID != "snap" {
		t.Fatalf("ListSnapshots after capture = %v, %v", snapshots, err)
	}
	target, err := manager.Rollback("")
	if err != nil || target.ID != "snap" {
		t.Fatalf("Rollback default = %+v, %v", target, err)
	}

	if err := os.Remove(dsStore); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "outside")
	writeTestFile(t, outside, "x")
	if err := os.Symlink(outside, dsStore); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.ListSnapshots(); err == nil {
		t.Fatal("ListSnapshots accepted symlinked .DS_Store")
	}
}

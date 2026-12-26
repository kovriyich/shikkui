package snapshot

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

type wallpaperRunner struct {
	t          *testing.T
	pictures   []string
	applies    []string
	reads      int
	onApply    func()
	applyCount int
	failReads  bool
}

func (r *wallpaperRunner) LookPath(file string) (string, error) { return file, nil }

func (r *wallpaperRunner) Run(name string, args []string, _ []string) (CommandResult, error) {
	if name != osascriptBinary {
		return CommandResult{}, fmt.Errorf("unexpected command %q %v", name, args)
	}
	if len(args) < 2 || args[0] != "-e" {
		return CommandResult{}, fmt.Errorf("unexpected osascript args %v", args)
	}
	script := args[1]
	switch {
	case strings.Contains(script, "return output"):
		r.reads++
		if r.failReads {
			return CommandResult{ExitCode: 1, Stderr: []byte("not authorized")}, nil
		}
		lines := make([]string, 0, len(r.pictures))
		for _, p := range r.pictures {
			if p == "" {
				p = wallpaperMissingSentinel
			}
			lines = append(lines, p+"\n")
		}
		return CommandResult{Stdout: []byte(strings.Join(lines, ""))}, nil
	case strings.Contains(script, "set picture of desktop "):
		const desktopMarker = "set picture of desktop "
		rest := script[strings.Index(script, desktopMarker)+len(desktopMarker):]
		fields := strings.Fields(rest)
		if len(fields) == 0 {
			r.t.Fatalf("parse desktop script:\n%s", script)
		}
		index, err := strconv.Atoi(fields[0])
		if err != nil {
			r.t.Fatalf("parse desktop index: %v\n%s", err, script)
		}
		path := scriptPOSIXPath(r.t, script)
		r.applyCount++
		r.applies = append(r.applies, fmt.Sprintf("desktop:%d:%s", index, path))
		if r.onApply != nil {
			r.onApply()
		}
		if index < 1 || index > len(r.pictures) {
			return CommandResult{ExitCode: 1, Stderr: []byte("no such desktop")}, nil
		}
		r.pictures[index-1] = path
		return CommandResult{}, nil
	case strings.Contains(script, "repeat with d in (every desktop)"):
		path := scriptPOSIXPath(r.t, script)
		r.applyCount++
		r.applies = append(r.applies, "every:"+path)
		if r.onApply != nil {
			r.onApply()
		}
		for i := range r.pictures {
			r.pictures[i] = path
		}
		return CommandResult{}, nil
	default:
		r.t.Fatalf("unexpected osascript script:\n%s", script)
		return CommandResult{}, nil
	}
}

func scriptPOSIXPath(t *testing.T, script string) string {
	t.Helper()
	const marker = "POSIX file "
	idx := strings.Index(script, marker)
	if idx < 0 {
		t.Fatalf("script missing POSIX file: %s", script)
	}
	rest := script[idx+len(marker):]
	start := strings.Index(rest, "\"")
	if start < 0 {
		t.Fatalf("script missing quoted path: %s", script)
	}
	rest = rest[start+1:]
	end := strings.Index(rest, "\"")
	if end < 0 {
		t.Fatalf("script missing closing quote: %s", script)
	}
	return rest[:end]
}

func TestRegisterWallpaperWriteOnce(t *testing.T) {
	paths, home := newTestPaths(t)
	pictureA := filepath.Join(home, "Pictures", "a.jpg")
	pictureB := filepath.Join(home, "Pictures", "b.jpg")
	runner := &wallpaperRunner{t: t, pictures: []string{pictureA}}
	manager := NewWithRunner(paths, runner, &fakeLaunchctl{})

	if err := manager.RegisterWallpaper(); err != nil {
		t.Fatalf("RegisterWallpaper: %v", err)
	}
	runner.pictures = []string{pictureB}
	runner.failReads = true
	if err := manager.RegisterWallpaper(); err != nil {
		t.Fatalf("second RegisterWallpaper must be write-once no-op: %v", err)
	}
	if runner.reads != 1 {
		t.Fatalf("second RegisterWallpaper invoked osascript: reads=%d", runner.reads)
	}
	if runner.applyCount != 0 {
		t.Fatalf("RegisterWallpaper mutated wallpaper: %v", runner.applies)
	}
	pre, err := manager.ReadSnapshot(PreInstallID)
	if err != nil {
		t.Fatalf("ReadSnapshot: %v", err)
	}
	if pre.Manifest.Wallpaper == nil || len(pre.Manifest.Wallpaper.Pictures) != 1 || pre.Manifest.Wallpaper.Pictures[0] != pictureA {
		t.Fatalf("pre-install wallpaper = %+v, want %q", pre.Manifest.Wallpaper, pictureA)
	}
	manifest, err := manager.LoadManifest()
	if err != nil {
		t.Fatalf("LoadManifest: %v", err)
	}
	if manifest.Wallpaper == nil || len(manifest.Wallpaper.Pictures) != 1 || manifest.Wallpaper.Pictures[0] != pictureA {
		t.Fatalf("active wallpaper = %+v, want %q", manifest.Wallpaper, pictureA)
	}
}

func TestUninstallRestoreWallpaperBeforeStateDirRemoval(t *testing.T) {
	paths, home := newTestPaths(t)
	pictureA := filepath.Join(home, "Pictures", "a.jpg")
	pictureB := filepath.Join(home, "Pictures", "b.jpg")
	writeTestFile(t, pictureA, "a")
	writeTestFile(t, pictureB, "b")
	runner := &wallpaperRunner{t: t, pictures: []string{pictureA}}
	manager := NewWithRunner(paths, runner, &fakeLaunchctl{})

	if err := manager.RegisterWallpaper(); err != nil {
		t.Fatalf("RegisterWallpaper: %v", err)
	}
	runner.pictures = []string{pictureB}
	stateDirSeen := false
	runner.onApply = func() {
		if _, err := os.Stat(paths.StateDir()); err != nil {
			t.Errorf("StateDir missing during restore: %v", err)
		} else {
			stateDirSeen = true
		}
	}
	if err := manager.Uninstall(true); err != nil {
		t.Fatalf("Uninstall(true): %v", err)
	}
	if !stateDirSeen {
		t.Fatal("wallpaper restore did not run while StateDir existed")
	}
	if runner.applyCount == 0 || runner.pictures[0] != pictureA {
		t.Fatalf("wallpaper not restored: applies=%v pictures=%v", runner.applies, runner.pictures)
	}
	if _, err := os.Stat(paths.StateDir()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("StateDir still exists: %v", err)
	}
}

func TestRollbackPreInstallRestoresWallpaperWithReadback(t *testing.T) {
	paths, home := newTestPaths(t)
	pictureA := filepath.Join(home, "Pictures", "a.jpg")
	pictureC := filepath.Join(home, "Pictures", "c.jpg")
	pictureB := filepath.Join(home, "Pictures", "b.jpg")
	writeTestFile(t, pictureA, "a")
	writeTestFile(t, pictureB, "b")
	writeTestFile(t, pictureC, "c")
	runner := &wallpaperRunner{t: t, pictures: []string{pictureA, pictureC}}
	manager := NewWithRunner(paths, runner, &fakeLaunchctl{})

	if err := manager.RegisterWallpaper(); err != nil {
		t.Fatalf("RegisterWallpaper: %v", err)
	}
	runner.pictures = []string{pictureB, pictureB}
	if _, err := manager.Rollback(PreInstallID); err != nil {
		t.Fatalf("Rollback pre-install: %v", err)
	}
	if len(runner.pictures) != 2 || runner.pictures[0] != pictureA || runner.pictures[1] != pictureC {
		t.Fatalf("restored pictures = %v", runner.pictures)
	}
	if len(runner.applies) != 2 || runner.applies[0] != "desktop:1:"+pictureA || runner.applies[1] != "desktop:2:"+pictureC {
		t.Fatalf("applies = %v", runner.applies)
	}
	if runner.reads < 2 {
		t.Fatalf("reads = %d, want pre-apply and readback", runner.reads)
	}
}

func TestRollbackPreInstallWallpaperFallbackWhenDesktopCountDiffers(t *testing.T) {
	paths, home := newTestPaths(t)
	pictureA := filepath.Join(home, "Pictures", "a.jpg")
	pictureB := filepath.Join(home, "Pictures", "b.jpg")
	writeTestFile(t, pictureA, "a")
	writeTestFile(t, pictureB, "b")
	runner := &wallpaperRunner{t: t, pictures: []string{pictureA}}
	manager := NewWithRunner(paths, runner, &fakeLaunchctl{})

	if err := manager.RegisterWallpaper(); err != nil {
		t.Fatalf("RegisterWallpaper: %v", err)
	}
	runner.pictures = []string{pictureB, pictureB}
	if _, err := manager.Rollback(PreInstallID); err != nil {
		t.Fatalf("Rollback pre-install: %v", err)
	}
	if len(runner.pictures) != 2 || runner.pictures[0] != pictureA || runner.pictures[1] != pictureA {
		t.Fatalf("restored pictures = %v", runner.pictures)
	}
	if len(runner.applies) != 1 || runner.applies[0] != "every:"+pictureA {
		t.Fatalf("applies = %v, want fallback to every desktop", runner.applies)
	}
}

func TestRollbackPreInstallPartialMissingImageKeepsPerDesktopIndex(t *testing.T) {
	paths, home := newTestPaths(t)
	pictureA := filepath.Join(home, "Pictures", "a.jpg")
	pictureB := filepath.Join(home, "Pictures", "b.jpg")
	missingC := filepath.Join(home, "Pictures", "c.jpg")
	pictureD := filepath.Join(home, "Pictures", "d.jpg")
	writeTestFile(t, pictureA, "a")
	writeTestFile(t, pictureB, "b")
	writeTestFile(t, pictureD, "d")
	runner := &wallpaperRunner{t: t, pictures: []string{pictureA, pictureB, missingC}}
	manager := NewWithRunner(paths, runner, &fakeLaunchctl{})

	if err := manager.RegisterWallpaper(); err != nil {
		t.Fatalf("RegisterWallpaper: %v", err)
	}
	runner.pictures = []string{pictureD, pictureD, pictureD}
	if _, err := manager.Rollback(PreInstallID); err != nil {
		t.Fatalf("Rollback pre-install: %v", err)
	}
	if len(runner.pictures) != 3 || runner.pictures[0] != pictureA || runner.pictures[1] != pictureB || runner.pictures[2] != pictureD {
		t.Fatalf("partially missing restore = %v", runner.pictures)
	}
	if len(runner.applies) != 2 || runner.applies[0] != "desktop:1:"+pictureA || runner.applies[1] != "desktop:2:"+pictureB {
		t.Fatalf("applies = %v", runner.applies)
	}
}

func TestRollbackPointInTimeRestoresWallpaperRegisteredLater(t *testing.T) {
	paths, home := newTestPaths(t)
	pictureA := filepath.Join(home, "Pictures", "a.jpg")
	pictureB := filepath.Join(home, "Pictures", "b.jpg")
	writeTestFile(t, pictureA, "a")
	writeTestFile(t, pictureB, "b")
	runner := &wallpaperRunner{t: t, pictures: []string{pictureA}}
	manager := NewWithRunner(paths, runner, &fakeLaunchctl{})

	if _, err := manager.CaptureWithID("before-wallpaper", KindManual); err != nil {
		t.Fatalf("CaptureWithID: %v", err)
	}
	if err := manager.RegisterWallpaper(); err != nil {
		t.Fatalf("RegisterWallpaper: %v", err)
	}
	runner.pictures = []string{pictureB}
	if _, err := manager.Rollback("before-wallpaper"); err != nil {
		t.Fatalf("Rollback point-in-time: %v", err)
	}
	if len(runner.pictures) != 1 || runner.pictures[0] != pictureA {
		t.Fatalf("pictures after point-in-time rollback = %v, want %q", runner.pictures, pictureA)
	}
}

func TestRegisterWallpaperRejectsEmptyDesktopRead(t *testing.T) {
	paths, _ := newTestPaths(t)
	runner := &wallpaperRunner{t: t}
	manager := NewWithRunner(paths, runner, &fakeLaunchctl{})
	if err := manager.RegisterWallpaper(); err == nil {
		t.Fatal("RegisterWallpaper succeeded with empty desktop read")
	}
	if _, err := manager.ReadSnapshot(PreInstallID); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("pre-install snapshot created despite failed read: %v", err)
	}
}

func TestRegisterWallpaperRejectsAllMissingValueDesktops(t *testing.T) {
	paths, _ := newTestPaths(t)
	runner := &wallpaperRunner{t: t, pictures: []string{"", ""}}
	manager := NewWithRunner(paths, runner, &fakeLaunchctl{})
	if err := manager.RegisterWallpaper(); err == nil {
		t.Fatal("RegisterWallpaper succeeded when every desktop is missing value")
	}
	if _, err := manager.ReadSnapshot(PreInstallID); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("pre-install snapshot created despite all-missing read: %v", err)
	}
}

func TestRestoreWallpaperKeepsDesktopPositionsWithMissingValues(t *testing.T) {
	paths, home := newTestPaths(t)
	pictureA := filepath.Join(home, "Pictures", "a.jpg")
	pictureB := filepath.Join(home, "Pictures", "b.jpg")
	writeTestFile(t, pictureA, "a")
	writeTestFile(t, pictureB, "b")

	t.Run("indexed restore ignores missing-value slot", func(t *testing.T) {
		runner := &wallpaperRunner{t: t, pictures: []string{"", pictureA}}
		manager := NewWithRunner(paths, runner, &fakeLaunchctl{})
		if err := manager.RegisterWallpaper(); err != nil {
			t.Fatalf("RegisterWallpaper: %v", err)
		}
		runner.pictures = []string{"", pictureB}
		if _, err := manager.Rollback(PreInstallID); err != nil {
			t.Fatalf("Rollback pre-install: %v", err)
		}
		if len(runner.applies) != 1 || runner.applies[0] != "desktop:2:"+pictureA {
			t.Fatalf("applies = %v", runner.applies)
		}
		if len(runner.pictures) != 2 || runner.pictures[0] != "" || runner.pictures[1] != pictureA {
			t.Fatalf("pictures = %v", runner.pictures)
		}
	})

	t.Run("all current desktops missing value still restores", func(t *testing.T) {
		paths2, home2 := newTestPaths(t)
		pic := filepath.Join(home2, "Pictures", "a.jpg")
		writeTestFile(t, pic, "a")
		runner := &wallpaperRunner{t: t, pictures: []string{pic}}
		manager := NewWithRunner(paths2, runner, &fakeLaunchctl{})
		if err := manager.RegisterWallpaper(); err != nil {
			t.Fatalf("RegisterWallpaper: %v", err)
		}
		runner.pictures = []string{""}
		if _, err := manager.Rollback(PreInstallID); err != nil {
			t.Fatalf("Rollback pre-install: %v", err)
		}
		if len(runner.pictures) != 1 || runner.pictures[0] != pic {
			t.Fatalf("pictures = %v", runner.pictures)
		}
	})

	t.Run("missing value desktop count mismatch uses fallback", func(t *testing.T) {
		paths3, home3 := newTestPaths(t)
		pic := filepath.Join(home3, "Pictures", "a.jpg")
		pic2 := filepath.Join(home3, "Pictures", "b.jpg")
		writeTestFile(t, pic, "a")
		writeTestFile(t, pic2, "b")
		runner := &wallpaperRunner{t: t, pictures: []string{"", pic}}
		manager := NewWithRunner(paths3, runner, &fakeLaunchctl{})
		if err := manager.RegisterWallpaper(); err != nil {
			t.Fatalf("RegisterWallpaper: %v", err)
		}
		runner.pictures = []string{pic2, "", pic2}
		if _, err := manager.Rollback(PreInstallID); err != nil {
			t.Fatalf("Rollback pre-install: %v", err)
		}
		if len(runner.pictures) != 3 || runner.pictures[0] != pic || runner.pictures[1] != pic || runner.pictures[2] != pic {
			t.Fatalf("pictures = %v", runner.pictures)
		}
	})
}

func TestUninstallRestoreMissingWallpaperImageDegradesGracefully(t *testing.T) {
	paths, home := newTestPaths(t)
	missing := filepath.Join(home, "Pictures", "deleted.jpg")
	runner := &wallpaperRunner{t: t, pictures: []string{missing}}
	manager := NewWithRunner(paths, runner, &fakeLaunchctl{})

	if err := manager.RegisterWallpaper(); err != nil {
		t.Fatalf("RegisterWallpaper: %v", err)
	}
	if err := manager.Uninstall(true); err != nil {
		t.Fatalf("Uninstall(true) with missing image: %v", err)
	}
	if runner.applyCount != 0 {
		t.Fatalf("apply ran for missing image: %v", runner.applies)
	}
	if _, err := os.Stat(paths.StateDir()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("StateDir still exists: %v", err)
	}
}

func TestLegacySchemaV1ManifestWithoutWallpaperLoads(t *testing.T) {
	paths, _ := newTestPaths(t)
	legacy := `{"schema_version":1,"files":[],"managed_blocks":[],"launch_agents":[],"defaults":[]}`
	writeTestFile(t, paths.StatePath("manifest.json"), legacy)
	manifest, err := LoadManifest(paths)
	if err != nil {
		t.Fatalf("LoadManifest legacy: %v", err)
	}
	if manifest.Wallpaper != nil {
		t.Fatalf("legacy wallpaper = %+v, want nil", manifest.Wallpaper)
	}
	preLegacy := `{"schema_version":1,"id":"pre-install","kind":"pre-install","created_at":"2026-12-26T12:00:00Z","seq":1,"has_drift":false,"manifest":{"schema_version":1,"files":[],"managed_blocks":[],"launch_agents":[],"defaults":[]}}`
	writeTestFile(t, paths.StatePath("snapshots", "pre-install", "snapshot.json"), preLegacy)
	loaded, err := NewWithRunner(paths, &wallpaperRunner{t: t}, &fakeLaunchctl{}).ReadSnapshot(PreInstallID)
	if err != nil {
		t.Fatalf("ReadSnapshot legacy: %v", err)
	}
	if loaded.Manifest.Wallpaper != nil {
		t.Fatalf("legacy snapshot wallpaper = %+v, want nil", loaded.Manifest.Wallpaper)
	}
}

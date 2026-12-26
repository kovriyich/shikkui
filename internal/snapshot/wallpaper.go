package snapshot

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

const osascriptBinary = "/usr/bin/osascript"

const wallpaperMissingSentinel = "__SHIKKUI_MISSING__"

const wallpaperReadScript = `tell application "System Events"
	set pics to picture of every desktop
end tell
set outLines to {}
repeat with p in pics
	set v to contents of p
	if v is missing value then
		set end of outLines to "__SHIKKUI_MISSING__"
	else
		set end of outLines to (POSIX path of v)
	end if
end repeat
set AppleScript's text item delimiters to linefeed
set output to outLines as text
set AppleScript's text item delimiters to ""
return output
`

func cloneWallpaperEntry(entry WallpaperEntry) WallpaperEntry {
	return WallpaperEntry{Pictures: append([]string{}, entry.Pictures...)}
}

func (m *Manager) runAppleScript(script string) (string, error) {
	res, err := m.runner.Run(osascriptBinary, []string{"-e", script}, nil)
	if err != nil {
		return "", fmt.Errorf("osascript: %w", err)
	}
	if res.ExitCode != 0 {
		return "", fmt.Errorf("osascript failed: %s", resultOutput(res))
	}
	return string(res.Stdout), nil
}

func (m *Manager) readWallpaperPictures() ([]string, error) {
	out, err := m.runAppleScript(wallpaperReadScript)
	if err != nil {
		return nil, fmt.Errorf("read desktop wallpaper: %w", err)
	}
	out = strings.ReplaceAll(out, "\r\n", "\n")
	out = strings.ReplaceAll(out, "\r", "\n")
	out = strings.TrimSuffix(out, "\n")
	if out == "" {
		return nil, errors.New("no desktops reported")
	}
	lines := strings.Split(out, "\n")
	pictures := make([]string, len(lines))
	for i, line := range lines {
		line = strings.TrimSpace(line)
		if line == wallpaperMissingSentinel {
			pictures[i] = ""
			continue
		}
		pictures[i] = line
	}
	return pictures, nil
}

func appleScriptString(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `"`, `\"`)
	return `"` + value + `"`
}

func wallpaperApplyDesktopScript(index int, path string) string {
	return fmt.Sprintf("tell application \"System Events\"\n\tset picture of desktop %d to POSIX file %s\nend tell\n", index, appleScriptString(path))
}

func wallpaperApplyEveryScript(path string) string {
	return fmt.Sprintf("tell application \"System Events\"\n\trepeat with d in (every desktop)\n\t\tset picture of d to POSIX file %s\n\tend repeat\nend tell\n", appleScriptString(path))
}

func (m *Manager) applyWallpaperDesktop(index int, path string) error {
	if _, err := m.runAppleScript(wallpaperApplyDesktopScript(index, path)); err != nil {
		return fmt.Errorf("apply desktop %d wallpaper %q: %w", index, path, err)
	}
	return nil
}

func (m *Manager) applyWallpaperEvery(path string) error {
	if _, err := m.runAppleScript(wallpaperApplyEveryScript(path)); err != nil {
		return fmt.Errorf("apply wallpaper %q to every desktop: %w", path, err)
	}
	return nil
}

// RegisterWallpaper captures the user's pre-install desktop picture path(s)
// write-once. It never mutates the wallpaper itself.
func (m *Manager) RegisterWallpaper() error {
	var entry WallpaperEntry
	err := m.updatePreInstall(func(pre *Snapshot, _ string) (bool, error) {
		if pre.Manifest.Wallpaper != nil {
			entry = cloneWallpaperEntry(*pre.Manifest.Wallpaper)
			return false, nil
		}
		pictures, err := m.readWallpaperPictures()
		if err != nil {
			return false, err
		}
		hasPicture := false
		for _, picture := range pictures {
			if picture != "" {
				hasPicture = true
				break
			}
		}
		if !hasPicture {
			return false, errors.New("no non-empty desktop wallpaper pictures reported")
		}
		entry = WallpaperEntry{Pictures: append([]string{}, pictures...)}
		pre.Manifest.Wallpaper = &WallpaperEntry{Pictures: append([]string{}, pictures...)}
		return true, nil
	})
	if err != nil {
		return err
	}
	manifest, err := m.LoadManifest()
	if err != nil {
		return err
	}
	if manifest.Wallpaper != nil {
		return nil
	}
	w := cloneWallpaperEntry(entry)
	manifest.Wallpaper = &w
	if err := m.saveManifest(manifest); err != nil {
		return err
	}
	return m.ensureActiveManifest()
}

// restoreWallpaper restores the recorded pre-install desktop picture(s) via
// AppleScript and verifies with readback. Missing source images are skipped so
// uninstall never fails because the user deleted their own picture.
func (m *Manager) restoreWallpaper(entry *WallpaperEntry) error {
	if entry == nil || len(entry.Pictures) == 0 {
		return nil
	}
	exists := make([]bool, len(entry.Pictures))
	existingCount := 0
	firstExisting := ""
	for i, picture := range entry.Pictures {
		picture = strings.TrimSpace(picture)
		if picture == "" {
			continue
		}
		info, err := os.Stat(picture)
		if err != nil || info.IsDir() {
			continue
		}
		exists[i] = true
		existingCount++
		if firstExisting == "" {
			firstExisting = picture
		}
	}
	if existingCount == 0 {
		return nil
	}
	current, err := m.readWallpaperPictures()
	if err != nil {
		return err
	}
	if len(current) == 0 {
		return errors.New("no desktops available to restore wallpaper")
	}
	var expected []string
	if len(current) == len(entry.Pictures) {
		expected = append([]string{}, current...)
		for i, picture := range entry.Pictures {
			if !exists[i] {
				continue
			}
			if err := m.applyWallpaperDesktop(i+1, picture); err != nil {
				return err
			}
			expected[i] = picture
		}
	} else {
		if err := m.applyWallpaperEvery(firstExisting); err != nil {
			return err
		}
		expected = make([]string, len(current))
		for i := range expected {
			expected[i] = firstExisting
		}
	}
	after, err := m.readWallpaperPictures()
	if err != nil {
		return err
	}
	if !equalPictures(after, expected) {
		return fmt.Errorf("wallpaper readback mismatch: got %v, want %v", after, expected)
	}
	return nil
}

func equalPictures(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

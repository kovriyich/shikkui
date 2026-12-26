package snapshot

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

func (m *Manager) newestSnapshot() (Snapshot, error) {
	snapshots, err := m.listSnapshots()
	if err != nil {
		return Snapshot{}, err
	}
	if len(snapshots) == 0 {
		return Snapshot{}, errors.New("no snapshots available")
	}
	return cloneSnapshot(snapshots[len(snapshots)-1]), nil
}

// Rollback restores the named snapshot, or the newest snapshot when id is
// empty.
func (m *Manager) Rollback(id string) (Snapshot, error) {
	if id == "" {
		target, err := m.newestSnapshot()
		if err != nil {
			return Snapshot{}, err
		}
		id = target.ID
	}
	if err := validateSnapshotID(id); err != nil {
		return Snapshot{}, err
	}
	target, err := m.loadSnapshot(id)
	if err != nil {
		return Snapshot{}, err
	}
	if isPreInstallSnapshot(target) {
		if err := m.rollbackToPreInstall(); err != nil {
			return Snapshot{}, err
		}
		return cloneSnapshot(target), nil
	}
	if err := m.rollbackPointInTime(target); err != nil {
		return Snapshot{}, err
	}
	return cloneSnapshot(target), nil
}

func (m *Manager) preInstallSnapshot() (Snapshot, string, error) {
	dir, err := m.snapshotDir(PreInstallID)
	if err != nil {
		return Snapshot{}, "", err
	}
	snap, err := loadSnapshotFile(dir, PreInstallID)
	if err != nil {
		return Snapshot{}, "", fmt.Errorf("pre-install snapshot: %w", err)
	}
	return snap, dir, nil
}

func (m *Manager) rollbackToPreInstall() error {
	active, err := m.LoadManifest()
	if err != nil {
		return err
	}
	pre, preDir, err := m.preInstallSnapshot()
	if err != nil {
		return err
	}
	if err := m.revertToBaseline(pre, preDir, active); err != nil {
		return err
	}
	if err := m.restoreWallpaper(pre.Manifest.Wallpaper); err != nil {
		return err
	}
	if err := m.saveManifest(emptyManifest()); err != nil {
		return err
	}
	if err := os.Remove(m.paths.StatePath(stateDrift)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func (m *Manager) revertToBaseline(pre Snapshot, preDir string, active Manifest) error {
	// Files: pre-install entries win; active-only entries are removed if
	// shikkui created them and restored when a pre-install backup is available.
	for _, entry := range pre.Manifest.Files {
		if err := m.restoreFileFromSnapshot(preDir, entry); err != nil {
			return err
		}
	}
	for _, entry := range active.Files {
		if findFileIndex(pre.Manifest.Files, entry.Path) >= 0 {
			continue
		}
		if err := validateManagedAbsPath(m.paths, entry.Path); err != nil {
			return err
		}
		if !entry.ExistedBefore {
			if err := removeFileIgnoreMissing(entry.Path); err != nil {
				return err
			}
			continue
		}
		if entry.BackupRel == "" {
			return fmt.Errorf("managed file %q has no pre-install backup", entry.Path)
		}
		if err := m.restoreFileFromSnapshot(preDir, entry); err != nil {
			return err
		}
	}

	// Managed blocks: always strip only the delimited section, preserving user
	// edits outside the markers.
	seenBlocks := map[blockKey]struct{}{}
	for _, entry := range pre.Manifest.ManagedBlocks {
		if err := m.stripEntryBlock(entry); err != nil {
			return err
		}
		seenBlocks[blockKey{entry.Path, entry.BlockID}] = struct{}{}
	}
	for _, entry := range active.ManagedBlocks {
		if _, ok := seenBlocks[blockKey{entry.Path, entry.BlockID}]; ok {
			continue
		}
		if err := m.stripEntryBlock(entry); err != nil {
			return err
		}
	}

	// Launch agents.
	seenAgents := map[agentKey]struct{}{}
	for _, entry := range pre.Manifest.LaunchAgents {
		if err := m.revertLaunchAgent(preDir, entry); err != nil {
			return err
		}
		seenAgents[agentKey{entry.Label, entry.PlistPath}] = struct{}{}
	}
	for _, entry := range active.LaunchAgents {
		if _, ok := seenAgents[agentKey{entry.Label, entry.PlistPath}]; ok {
			continue
		}
		if findAgentIndex(pre.Manifest.LaunchAgents, entry.Label, entry.PlistPath) >= 0 {
			continue
		}
		if err := m.revertLaunchAgent(preDir, entry); err != nil {
			return err
		}
	}

	// Defaults.
	seenDefaults := map[string]struct{}{}
	for _, entry := range pre.Manifest.Defaults {
		if err := m.restoreDefaultsFromSnapshot(preDir, entry); err != nil {
			return err
		}
		seenDefaults[defaultsKey(entry.Domain, entry.Target)] = struct{}{}
	}
	for _, entry := range active.Defaults {
		key := defaultsKey(entry.Domain, entry.Target)
		if _, ok := seenDefaults[key]; ok {
			continue
		}
		if findDefaultsIndex(pre.Manifest.Defaults, key) >= 0 {
			continue
		}
		if err := m.restoreDefaultsFromSnapshot(preDir, entry); err != nil {
			return err
		}
	}
	return nil
}

type blockKey struct {
	path string
	id   string
}

type agentKey struct {
	label string
	path  string
}

func removeFileIgnoreMissing(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func (m *Manager) restoreFileFromSnapshot(snapshotDir string, entry FileEntry) error {
	if err := validateManagedAbsPath(m.paths, entry.Path); err != nil {
		return err
	}
	if !entry.ExistedBefore {
		return removeFileIgnoreMissing(entry.Path)
	}
	return m.restoreFileBackup(snapshotDir, entry.Path, entry.BackupRel, entry.Mode)
}

func (m *Manager) restoreFileBackup(snapshotDir, path, rel string, mode uint32) error {
	if err := validateManagedAbsPath(m.paths, path); err != nil {
		return err
	}
	if rel == "" {
		return fmt.Errorf("managed file %q has no snapshot backup", path)
	}
	if err := validateRel(rel); err != nil {
		return err
	}
	root := filepath.Join(snapshotDir, filesDir)
	src := filepath.Join(root, rel)
	if err := ensureChild(root, src); err != nil {
		return err
	}
	if err := atomicCopyFile(src, path, os.FileMode(mode).Perm()); err != nil {
		return fmt.Errorf("restore file %q: %w", path, err)
	}
	return nil
}

func (m *Manager) stripEntryBlock(entry ManagedBlockEntry) error {
	if err := validateManagedAbsPath(m.paths, entry.Path); err != nil {
		return err
	}
	if err := normalizeBlockEntry(&entry); err != nil {
		return err
	}
	return m.stripManagedBlock(entry.Path, entry.StartMarker, entry.EndMarker, entry.ExistedBefore)
}

func (m *Manager) revertLaunchAgent(snapshotDir string, entry LaunchAgentEntry) error {
	if err := validateLaunchAgentPaths(m.paths, &entry); err != nil {
		return err
	}
	uid := m.uid()
	if !entry.ExistedBefore {
		if err := m.launchctl.Unload(uid, entry.PlistPath); err != nil {
			return err
		}
		return removeFileIgnoreMissing(entry.PlistPath)
	}
	if entry.BackupRel == "" {
		return fmt.Errorf("launch agent %q has no pre-install backup", entry.Label)
	}
	if err := validateRel(entry.BackupRel); err != nil {
		return err
	}
	root := filepath.Join(snapshotDir, filesDir)
	src := filepath.Join(root, entry.BackupRel)
	if err := ensureChild(root, src); err != nil {
		return err
	}
	if _, err := os.ReadFile(src); err != nil {
		return fmt.Errorf("launch agent %q backup unreadable: %w", entry.Label, err)
	}
	if err := m.launchctl.Unload(uid, entry.PlistPath); err != nil {
		return err
	}
	if err := m.restorePlistFromBackup(snapshotDir, entry.PlistPath, entry.BackupRel); err != nil {
		return err
	}
	return m.launchctl.Load(uid, entry.PlistPath)
}

func (m *Manager) restorePlistFromBackup(snapshotDir, plistPath, backupRel string) error {
	if err := validatePlistBackupReadable(snapshotDir, backupRel); err != nil {
		return err
	}
	root := filepath.Join(snapshotDir, filesDir)
	src := filepath.Join(root, backupRel)
	return atomicCopyFile(src, plistPath, 0o644)
}

func validatePlistBackupReadable(snapshotDir, backupRel string) error {
	if err := validateRel(backupRel); err != nil {
		return err
	}
	root := filepath.Join(snapshotDir, filesDir)
	src := filepath.Join(root, backupRel)
	if err := ensureChild(root, src); err != nil {
		return err
	}
	if _, err := os.ReadFile(src); err != nil {
		return fmt.Errorf("launch agent backup unreadable: %w", err)
	}
	return nil
}

func (m *Manager) rollbackPointInTime(target Snapshot) error {
	active, err := m.LoadManifest()
	if err != nil {
		return err
	}
	dir, err := m.snapshotDir(target.ID)
	if err != nil {
		return err
	}
	if err := m.restorePointInTimeSurface(target, dir, active); err != nil {
		return err
	}
	if err := m.saveManifest(target.Manifest); err != nil {
		return err
	}
	driftDest := m.paths.StatePath(stateDrift)
	if target.HasDrift {
		src := filepath.Join(dir, stateDrift)
		data, err := os.ReadFile(src)
		if err != nil {
			return fmt.Errorf("read snapshot drift.json: %w", err)
		}
		if err := atomicWriteFile(driftDest, data, 0o644); err != nil {
			return err
		}
	} else if err := os.Remove(driftDest); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func (m *Manager) restorePointInTimeSurface(target Snapshot, targetDir string, active Manifest) error {
	pre, preDir, preErr := m.preInstallSnapshot()
	if preErr != nil {
		pre = Snapshot{Manifest: emptyManifest()}
	}

	// Files.
	for _, entry := range target.Manifest.Files {
		if err := validateManagedAbsPath(m.paths, entry.Path); err != nil {
			return err
		}
		if entry.OnDisk {
			if err := m.restoreFileBackup(targetDir, entry.Path, entry.BackupRel, entry.Mode); err != nil {
				return err
			}
			continue
		}
		if err := removeFileIgnoreMissing(entry.Path); err != nil {
			return err
		}
	}
	for _, entry := range active.Files {
		if findFileIndex(target.Manifest.Files, entry.Path) >= 0 {
			continue
		}
		if err := validateManagedAbsPath(m.paths, entry.Path); err != nil {
			return err
		}
		if !entry.ExistedBefore {
			if err := removeFileIgnoreMissing(entry.Path); err != nil {
				return err
			}
			continue
		}
		if preErr != nil {
			return fmt.Errorf("restore pre-install file %q: %w", entry.Path, preErr)
		}
		if preIdx := findFileIndex(pre.Manifest.Files, entry.Path); preIdx >= 0 {
			if err := m.restoreFileFromSnapshot(preDir, pre.Manifest.Files[preIdx]); err != nil {
				return err
			}
			continue
		}
		if entry.BackupRel != "" {
			if err := m.restoreFileBackup(preDir, entry.Path, entry.BackupRel, entry.Mode); err != nil {
				return err
			}
		} else {
			return fmt.Errorf("managed file %q has no pre-install backup", entry.Path)
		}
	}

	// Managed blocks.
	for _, entry := range target.Manifest.ManagedBlocks {
		if err := validateManagedAbsPath(m.paths, entry.Path); err != nil {
			return err
		}
		if err := normalizeBlockEntry(&entry); err != nil {
			return err
		}
		if err := m.restoreBlockContent(entry.Path, entry.StartMarker, entry.EndMarker, entry.BlockContent, entry.ExistedBefore); err != nil {
			return err
		}
	}
	for _, entry := range active.ManagedBlocks {
		if findBlockIndex(target.Manifest.ManagedBlocks, entry.Path, entry.BlockID) >= 0 {
			continue
		}
		if err := m.stripEntryBlock(entry); err != nil {
			return err
		}
	}

	// Launch agents.
	for _, entry := range target.Manifest.LaunchAgents {
		if err := validateLaunchAgentPaths(m.paths, &entry); err != nil {
			return err
		}
		uid := m.uid()
		if entry.BackupRel != "" {
			if err := validatePlistBackupReadable(targetDir, entry.BackupRel); err != nil {
				return fmt.Errorf("launch agent %q: %w", entry.Label, err)
			}
			if err := m.launchctl.Unload(uid, entry.PlistPath); err != nil {
				return err
			}
			if err := m.restorePlistFromBackup(targetDir, entry.PlistPath, entry.BackupRel); err != nil {
				return err
			}
			if err := m.launchctl.Load(uid, entry.PlistPath); err != nil {
				return err
			}
		} else {
			if err := m.launchctl.Unload(uid, entry.PlistPath); err != nil {
				return err
			}
			if err := removeFileIgnoreMissing(entry.PlistPath); err != nil {
				return err
			}
		}
	}
	for _, entry := range active.LaunchAgents {
		if findAgentIndex(target.Manifest.LaunchAgents, entry.Label, entry.PlistPath) >= 0 {
			continue
		}
		if preErr != nil {
			return fmt.Errorf("restore pre-install launch agent %q: %w", entry.Label, preErr)
		}
		if preIdx := findAgentIndex(pre.Manifest.LaunchAgents, entry.Label, entry.PlistPath); preIdx >= 0 {
			if err := m.revertLaunchAgent(preDir, pre.Manifest.LaunchAgents[preIdx]); err != nil {
				return err
			}
			continue
		}
		if err := m.revertLaunchAgent(preDir, entry); err != nil {
			return err
		}
	}

	// Defaults.
	for _, entry := range target.Manifest.Defaults {
		if err := m.restoreDefaultsFromSnapshot(targetDir, entry); err != nil {
			return err
		}
	}
	for _, entry := range active.Defaults {
		key := defaultsKey(entry.Domain, entry.Target)
		if findDefaultsIndex(target.Manifest.Defaults, key) >= 0 {
			continue
		}
		if preErr != nil {
			return fmt.Errorf("restore pre-install defaults %q: %w", key, preErr)
		}
		if preIdx := findDefaultsIndex(pre.Manifest.Defaults, key); preIdx >= 0 {
			if err := m.restoreDefaultsFromSnapshot(preDir, pre.Manifest.Defaults[preIdx]); err != nil {
				return err
			}
			continue
		}
		if entry.ExistedBefore {
			return fmt.Errorf("defaults %q has no pre-install backup", key)
		}
		_, target, err := normalizeDefaults(entry.Domain, entry.Target)
		if err != nil {
			return err
		}
		if err := m.deleteDefaultsDomain(target); err != nil {
			return err
		}
	}

	// Wallpaper: revert if the active state tracked a wallpaper this point in
	// time did not yet have.
	if active.Wallpaper != nil && target.Manifest.Wallpaper == nil {
		if preErr != nil {
			return fmt.Errorf("restore pre-install wallpaper: %w", preErr)
		}
		if err := m.restoreWallpaper(pre.Manifest.Wallpaper); err != nil {
			return err
		}
	}
	return nil
}

// Uninstall reverts managed state and removes Tier 3 state and empty Tier 2
// directories. With restore it performs the full pre-install revert first.
func (m *Manager) Uninstall(restore bool) error {
	if restore {
		_, _, preErr := m.preInstallSnapshot()
		switch {
		case preErr == nil:
			if err := m.rollbackToPreInstall(); err != nil {
				return err
			}
		case !errors.Is(preErr, os.ErrNotExist):
			return preErr
		default:
			active, err := m.LoadManifest()
			if err != nil {
				return err
			}
			if len(active.Files) > 0 || len(active.ManagedBlocks) > 0 || len(active.LaunchAgents) > 0 || len(active.Defaults) > 0 || active.Wallpaper != nil {
				return preErr
			}
		}
	} else if err := m.uninstallManaged(); err != nil {
		return err
	}
	if err := os.RemoveAll(m.paths.StateDir()); err != nil {
		return err
	}
	return removeEmptyDirs(m.paths.ConfigDir())
}

func (m *Manager) uninstallManaged() error {
	manifest, err := m.LoadManifest()
	if err != nil {
		return err
	}
	for _, entry := range manifest.LaunchAgents {
		if entry.ExistedBefore {
			continue
		}
		if err := validateLaunchAgentPaths(m.paths, &entry); err != nil {
			return err
		}
		uid := m.uid()
		if err := m.launchctl.Unload(uid, entry.PlistPath); err != nil {
			return err
		}
		if err := removeFileIgnoreMissing(entry.PlistPath); err != nil {
			return err
		}
	}
	for _, entry := range manifest.ManagedBlocks {
		if err := m.stripEntryBlock(entry); err != nil {
			return err
		}
	}
	for _, entry := range manifest.Files {
		if entry.ExistedBefore {
			continue
		}
		if err := validateManagedAbsPath(m.paths, entry.Path); err != nil {
			return err
		}
		if err := removeFileIgnoreMissing(entry.Path); err != nil {
			return err
		}
	}
	return nil
}

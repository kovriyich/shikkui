// Package snapshot implements write-once pre-install capture, point-in-time
// snapshots, three-way safe restore, and rollback for shikkui.
package snapshot

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/kovriyich/shikkui/internal/state"
)

const (
	// SchemaVersion is the on-disk snapshot and manifest schema version.
	SchemaVersion = 1
	// PreInstallID is the reserved write-once pre-install snapshot identifier.
	PreInstallID = "pre-install"

	// KindPreInstall marks the pre-install baseline snapshot.
	KindPreInstall = "pre-install"
	// KindPreUpdate marks a pre-update point-in-time snapshot.
	KindPreUpdate = "pre-update"
	// KindManual marks a manually created snapshot.
	KindManual = "manual"

	// BrewStatusCaptured records a successful brew bundle dump.
	BrewStatusCaptured = "captured"
	// BrewStatusSkippedNoBrew records that brew was absent from PATH.
	BrewStatusSkippedNoBrew = "skipped_no_brew"
)

var coreDefaultsDomains = []string{
	"NSGlobalDomain",
	"com.apple.dock",
	"com.apple.spaces",
	"com.apple.WindowManager",
}

// FileEntry describes one whole file managed by shikkui.
type FileEntry struct {
	Path          string `json:"path"`
	TemplateRel   string `json:"template_rel"`
	ExistedBefore bool   `json:"existed_before"`
	OnDisk        bool   `json:"on_disk"`
	BackupRel     string `json:"backup_rel"`
	Mode          uint32 `json:"mode,omitempty"`
}

// ManagedBlockEntry describes a marker-delimited section in a user-owned file.
type ManagedBlockEntry struct {
	Path          string `json:"path"`
	BlockID       string `json:"block_id"`
	StartMarker   string `json:"start_marker"`
	EndMarker     string `json:"end_marker"`
	ExistedBefore bool   `json:"existed_before"`
	BackupRel     string `json:"backup_rel"`
	BlockContent  string `json:"block_content"`
}

// LaunchAgentEntry describes a registered launchd agent.
type LaunchAgentEntry struct {
	Label         string   `json:"label"`
	PlistPath     string   `json:"plist_path"`
	ProgramPaths  []string `json:"program_paths"`
	ExistedBefore bool     `json:"existed_before"`
	BackupRel     string   `json:"backup_rel"`
}

// DefaultsEntry describes a captured defaults domain or explicit plist target.
type DefaultsEntry struct {
	Domain        string `json:"domain"`
	Target        string `json:"target"`
	ExistedBefore bool   `json:"existed_before"`
	BackupRel     string `json:"backup_rel"`
}

// BrewBaseline records the runtime baseline.Brewfile metadata.
type BrewBaseline struct {
	Path   string `json:"path"`
	Status string `json:"status"`
}

// WallpaperEntry records the user's pre-install macOS desktop picture path(s).
type WallpaperEntry struct {
	Pictures []string `json:"pictures"` // one POSIX path per desktop in System Events order
}

// Manifest is the schema_version 1 managed-state registry.
type Manifest struct {
	SchemaVersion int                 `json:"schema_version"`
	Files         []FileEntry         `json:"files"`
	ManagedBlocks []ManagedBlockEntry `json:"managed_blocks"`
	LaunchAgents  []LaunchAgentEntry  `json:"launch_agents"`
	Defaults      []DefaultsEntry     `json:"defaults"`
	BrewBaseline  *BrewBaseline       `json:"brew_baseline,omitempty"`
	Wallpaper     *WallpaperEntry     `json:"wallpaper,omitempty"`
}

// Snapshot is one point-in-time shikkui snapshot.
type Snapshot struct {
	SchemaVersion int       `json:"schema_version"`
	ID            string    `json:"id"`
	Kind          string    `json:"kind"`
	CreatedAt     time.Time `json:"created_at"`
	Seq           uint64    `json:"seq"`
	HasDrift      bool      `json:"has_drift"`
	Manifest      Manifest  `json:"manifest"`
}

func emptyManifest() Manifest {
	return Manifest{
		SchemaVersion: SchemaVersion,
		Files:         []FileEntry{},
		ManagedBlocks: []ManagedBlockEntry{},
		LaunchAgents:  []LaunchAgentEntry{},
		Defaults:      []DefaultsEntry{},
	}
}

func normalizeManifest(m Manifest) Manifest {
	if m.SchemaVersion == 0 {
		m.SchemaVersion = SchemaVersion
	}
	if m.Files == nil {
		m.Files = []FileEntry{}
	}
	if m.ManagedBlocks == nil {
		m.ManagedBlocks = []ManagedBlockEntry{}
	}
	if m.LaunchAgents == nil {
		m.LaunchAgents = []LaunchAgentEntry{}
	}
	if m.Defaults == nil {
		m.Defaults = []DefaultsEntry{}
	}
	return m
}

func cloneSnapshot(s Snapshot) Snapshot {
	out := s
	out.Manifest = normalizeManifest(s.Manifest)
	out.Manifest.Files = append([]FileEntry{}, out.Manifest.Files...)
	out.Manifest.ManagedBlocks = append([]ManagedBlockEntry{}, out.Manifest.ManagedBlocks...)
	out.Manifest.LaunchAgents = append([]LaunchAgentEntry{}, out.Manifest.LaunchAgents...)
	for i := range out.Manifest.LaunchAgents {
		out.Manifest.LaunchAgents[i].ProgramPaths = append([]string{}, out.Manifest.LaunchAgents[i].ProgramPaths...)
	}
	out.Manifest.Defaults = append([]DefaultsEntry{}, out.Manifest.Defaults...)
	if s.Manifest.BrewBaseline != nil {
		b := *s.Manifest.BrewBaseline
		out.Manifest.BrewBaseline = &b
	}
	if s.Manifest.Wallpaper != nil {
		w := cloneWallpaperEntry(*s.Manifest.Wallpaper)
		out.Manifest.Wallpaper = &w
	}
	return out
}

func cloneManifest(m Manifest) Manifest {
	return cloneSnapshot(Snapshot{Manifest: m}).Manifest
}

// Manager owns snapshot, manifest, and recovery operations for one Paths.
type Manager struct {
	paths     state.Paths
	runner    Runner
	launchctl LaunchctlRunner
	now       func() time.Time
	uid       func() int
}

// New creates a Manager with the host command runner and launchctl.
func New(paths state.Paths) *Manager {
	return NewWithRunner(paths, ExecRunner{}, nil)
}

// NewWithRunner creates a Manager with injectable command and launchctl runners.
func NewWithRunner(paths state.Paths, runner Runner, launchctl LaunchctlRunner) *Manager {
	if runner == nil {
		runner = ExecRunner{}
	}
	m := &Manager{
		paths:  paths,
		runner: runner,
		now:    time.Now,
		uid:    os.Getuid,
	}
	if launchctl == nil {
		launchctl = newExecLaunchctl(runner)
	}
	m.launchctl = launchctl
	return m
}

// Paths returns the state paths used by this Manager.
func (m *Manager) Paths() state.Paths { return m.paths }

// SetClock overrides the clock used for snapshot timestamps.
func (m *Manager) SetClock(now func() time.Time) {
	if now != nil {
		m.now = now
	}
}

// SetRunner replaces the command runner and the default launchctl implementation.
func (m *Manager) SetRunner(r Runner) {
	if r == nil {
		return
	}
	m.runner = r
	if _, ok := m.launchctl.(*execLaunchctl); ok {
		m.launchctl = newExecLaunchctl(r)
	}
}

// SetLaunchctlRunner overrides launchd load/unload behavior.
func (m *Manager) SetLaunchctlRunner(r LaunchctlRunner) {
	if r != nil {
		m.launchctl = r
	}
}

// SetUID overrides the uid used for launchctl gui/<uid> targets.
func (m *Manager) SetUID(uid func() int) {
	if uid != nil {
		m.uid = uid
	}
}

// LoadManifest loads the active manifest from Tier 3 state.
func LoadManifest(paths state.Paths) (Manifest, error) {
	return loadManifestAt(paths.StatePath(stateManifest))
}

func loadManifestAt(path string) (Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return emptyManifest(), nil
		}
		return Manifest{}, err
	}
	var manifest Manifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return Manifest{}, fmt.Errorf("parse manifest: %w", err)
	}
	if manifest.SchemaVersion != SchemaVersion {
		return Manifest{}, fmt.Errorf("unsupported manifest schema_version %d", manifest.SchemaVersion)
	}
	return normalizeManifest(manifest), nil
}

// LoadManifest loads the active manifest for this Manager.
func (m *Manager) LoadManifest() (Manifest, error) {
	return LoadManifest(m.paths)
}

func (m *Manager) saveManifest(manifest Manifest) error {
	manifest = normalizeManifest(manifest)
	manifest.SchemaVersion = SchemaVersion
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return atomicWriteFile(m.paths.StatePath(stateManifest), data, 0o644)
}

func (m *Manager) snapshotsRoot() string {
	return m.paths.StatePath(stateSnapshots)
}

func (m *Manager) snapshotDir(id string) (string, error) {
	if err := validateSnapshotID(id); err != nil {
		return "", err
	}
	root := m.snapshotsRoot()
	dir := filepath.Join(root, id)
	if err := ensureChild(root, dir); err != nil {
		return "", err
	}
	return dir, nil
}

func writeSnapshotJSON(dir string, snap Snapshot) error {
	snap.SchemaVersion = SchemaVersion
	data, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return atomicWriteFile(filepath.Join(dir, snapshotFile), data, 0o644)
}

func loadSnapshotFile(dir, expectedID string) (Snapshot, error) {
	data, err := os.ReadFile(filepath.Join(dir, snapshotFile))
	if err != nil {
		return Snapshot{}, err
	}
	var snap Snapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return Snapshot{}, fmt.Errorf("parse snapshot %s: %w", expectedID, err)
	}
	if snap.SchemaVersion != SchemaVersion {
		return Snapshot{}, fmt.Errorf("unsupported snapshot schema_version %d", snap.SchemaVersion)
	}
	if snap.ID != expectedID {
		return Snapshot{}, fmt.Errorf("snapshot id mismatch: directory %q contains %q", expectedID, snap.ID)
	}
	snap.Manifest = normalizeManifest(snap.Manifest)
	snap.CreatedAt = snap.CreatedAt.UTC()
	return snap, nil
}

func (m *Manager) loadSnapshot(id string) (Snapshot, error) {
	dir, err := m.snapshotDir(id)
	if err != nil {
		return Snapshot{}, err
	}
	return loadSnapshotFile(dir, id)
}

func (m *Manager) listSnapshots() ([]Snapshot, error) {
	root := m.snapshotsRoot()
	entries, err := os.ReadDir(root)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []Snapshot{}, nil
		}
		return nil, err
	}
	var snapshots []Snapshot
	for _, entry := range entries {
		id := entry.Name()
		if err := validateSnapshotID(id); err != nil {
			return nil, fmt.Errorf("invalid snapshot directory %q: %w", id, err)
		}
		dir, err := m.snapshotDir(id)
		if err != nil {
			return nil, err
		}
		info, err := os.Lstat(dir)
		if err != nil {
			return nil, err
		}
		if id == ".DS_Store" && info.Mode().IsRegular() {
			continue
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return nil, fmt.Errorf("invalid snapshot entry %q", id)
		}
		snap, err := loadSnapshotFile(dir, id)
		if err != nil {
			return nil, err
		}
		snapshots = append(snapshots, snap)
	}
	sortSnapshots(snapshots)
	return snapshots, nil
}

// ListSnapshots returns all snapshots ordered oldest-first with pre-install
// always first.
func (m *Manager) ListSnapshots() ([]Snapshot, error) {
	return m.listSnapshots()
}

func isPreInstallSnapshot(s Snapshot) bool {
	return s.Kind == KindPreInstall || s.ID == PreInstallID
}

// SortSnapshots orders snapshots oldest-first: pre-install always oldest, then
// created_at, seq, and id.
func SortSnapshots(snapshots []Snapshot) {
	sortSnapshots(snapshots)
}

func sortSnapshots(snapshots []Snapshot) {
	sort.SliceStable(snapshots, func(i, j int) bool {
		a, b := snapshots[i], snapshots[j]
		aPre := isPreInstallSnapshot(a)
		bPre := isPreInstallSnapshot(b)
		if aPre != bPre {
			return aPre
		}
		if !a.CreatedAt.Equal(b.CreatedAt) {
			return a.CreatedAt.Before(b.CreatedAt)
		}
		if a.Seq != b.Seq {
			return a.Seq < b.Seq
		}
		return a.ID < b.ID
	})
}

func (m *Manager) nextSeq() (uint64, error) {
	snapshots, err := m.listSnapshots()
	if err != nil {
		return 0, err
	}
	var maxSeq uint64
	for _, snap := range snapshots {
		if snap.Seq > maxSeq {
			maxSeq = snap.Seq
		}
	}
	return maxSeq + 1, nil
}

func (m *Manager) ensureActiveManifest() error {
	path := m.paths.StatePath(stateManifest)
	exists, err := fileExists(path)
	if err != nil {
		return err
	}
	if exists {
		return nil
	}
	return m.saveManifest(emptyManifest())
}

// CapturePreInstall captures the write-once pre-install baseline: core macOS
// defaults domains, the runtime baseline.Brewfile, and any earlier registered
// keys. Existing pre-install keys are never overwritten.
func (m *Manager) CapturePreInstall() (Snapshot, error) {
	var result Snapshot
	err := m.updatePreInstall(func(pre *Snapshot, dir string) (bool, error) {
		changed := false
		for _, domain := range coreDefaultsDomains {
			key := defaultsKey(domain, domain)
			if findDefaultsIndex(pre.Manifest.Defaults, key) >= 0 {
				continue
			}
			entry, err := m.captureDefaults(dir, domain, domain)
			if err != nil {
				return false, err
			}
			pre.Manifest.Defaults = append(pre.Manifest.Defaults, entry)
			changed = true
		}
		if pre.Manifest.BrewBaseline == nil {
			baseline, err := m.captureBrewBaseline(dir)
			if err != nil {
				return false, err
			}
			pre.Manifest.BrewBaseline = baseline
			changed = true
		}
		result = cloneSnapshot(*pre)
		return changed, nil
	})
	if err != nil {
		return Snapshot{}, err
	}
	if err := m.ensureActiveManifest(); err != nil {
		return Snapshot{}, err
	}
	return result, nil
}

func (m *Manager) captureBrewBaseline(dir string) (*BrewBaseline, error) {
	if _, err := m.runner.LookPath("brew"); err != nil {
		return &BrewBaseline{Path: brewBaselineFile, Status: BrewStatusSkippedNoBrew}, nil
	}
	target := filepath.Join(dir, brewBaselineFile)
	env := []string{"HOMEBREW_NO_AUTO_UPDATE=1", "HOMEBREW_NO_ENV_HINTS=1"}
	res, err := m.runner.Run("brew", []string{"bundle", "dump", "--file=" + target, "--force"}, env)
	if err != nil {
		return nil, fmt.Errorf("brew bundle dump: %w", err)
	}
	if res.ExitCode != 0 {
		return nil, fmt.Errorf("brew bundle dump failed: %s", strings.TrimSpace(string(append(res.Stderr, res.Stdout...))))
	}
	return &BrewBaseline{Path: brewBaselineFile, Status: BrewStatusCaptured}, nil
}

// Capture creates a point-in-time snapshot. Called with one argument it
// generates a timestamped id from the kind; called with two arguments it uses
// the explicit id followed by the kind.
func (m *Manager) Capture(args ...string) (Snapshot, error) {
	if len(args) == 0 || len(args) > 2 {
		return Snapshot{}, errors.New("Capture expects a kind, or an id and a kind")
	}
	if len(args) == 2 {
		return m.CaptureWithID(args[0], args[1])
	}
	kind := args[0]
	if strings.TrimSpace(kind) == "" {
		return Snapshot{}, errors.New("snapshot kind must not be empty")
	}
	if err := validateToken(kind); err != nil {
		return Snapshot{}, err
	}
	seq, err := m.nextSeq()
	if err != nil {
		return Snapshot{}, err
	}
	id := m.now().UTC().Format("20060102T150405Z") + "-" + kind
	if exists, err := fileExists(m.paths.StatePath(stateSnapshots, id)); err != nil {
		return Snapshot{}, err
	} else if exists {
		id = fmt.Sprintf("%s-%d", id, seq)
	}
	return m.captureWithID(id, kind, seq)
}

// CaptureWithID creates a point-in-time snapshot with an explicit id.
func (m *Manager) CaptureWithID(id, kind string) (Snapshot, error) {
	if strings.TrimSpace(kind) == "" {
		return Snapshot{}, errors.New("snapshot kind must not be empty")
	}
	if err := validateToken(kind); err != nil {
		return Snapshot{}, err
	}
	if err := validateSnapshotID(id); err != nil {
		return Snapshot{}, err
	}
	if id == PreInstallID || kind == KindPreInstall {
		return Snapshot{}, errors.New("use CapturePreInstall for the pre-install baseline")
	}
	seq, err := m.nextSeq()
	if err != nil {
		return Snapshot{}, err
	}
	return m.captureWithID(id, kind, seq)
}

func (m *Manager) captureWithID(id, kind string, seq uint64) (Snapshot, error) {
	if id == PreInstallID || kind == KindPreInstall {
		return Snapshot{}, errors.New("use CapturePreInstall for the pre-install baseline")
	}
	dir, err := m.snapshotDir(id)
	if err != nil {
		return Snapshot{}, err
	}
	if exists, err := fileExists(dir); err != nil {
		return Snapshot{}, err
	} else if exists {
		return Snapshot{}, fmt.Errorf("snapshot %q already exists", id)
	}
	manifest, err := m.LoadManifest()
	if err != nil {
		return Snapshot{}, err
	}
	snap := Snapshot{
		SchemaVersion: SchemaVersion,
		ID:            id,
		Kind:          kind,
		CreatedAt:     m.now().UTC(),
		Seq:           seq,
		Manifest:      cloneManifest(manifest),
	}
	if err := m.commitStagedSnapshot(id, func(stage string) error {
		if err := m.captureManifestEntries(stage, &snap.Manifest); err != nil {
			return err
		}
		if err := m.captureDrift(stage, &snap); err != nil {
			return err
		}
		return writeSnapshotJSON(stage, snap)
	}); err != nil {
		return Snapshot{}, err
	}
	return cloneSnapshot(snap), nil
}

func (m *Manager) commitStagedSnapshot(id string, fn func(dir string) error) error {
	dir, err := m.snapshotDir(id)
	if err != nil {
		return err
	}
	if exists, err := fileExists(dir); err != nil {
		return err
	} else if exists {
		return fmt.Errorf("snapshot %q already exists", id)
	}
	if err := os.MkdirAll(m.paths.StateDir(), 0o755); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(m.paths.StateDir(), ".snapshot-stage-")
	if err != nil {
		return err
	}
	committed := false
	defer func() {
		if !committed {
			_ = os.RemoveAll(stage)
		}
	}()
	if err := os.Chmod(stage, 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(stage, filesDir), 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(stage, defaultsDir), 0o755); err != nil {
		return err
	}
	if err := fn(stage); err != nil {
		return err
	}
	root := m.snapshotsRoot()
	if err := os.MkdirAll(root, 0o755); err != nil {
		return err
	}
	if err := os.Rename(stage, dir); err != nil {
		return err
	}
	committed = true
	return nil
}

func (m *Manager) captureManifestEntries(dir string, manifest *Manifest) error {
	filesDirPath := filepath.Join(dir, filesDir)
	defaultsDirPath := filepath.Join(dir, defaultsDir)
	for i := range manifest.Files {
		entry := &manifest.Files[i]
		if err := validateManagedAbsPath(m.paths, entry.Path); err != nil {
			return err
		}
		rel, err := HomeRelative(m.paths.HomeDir(), entry.Path)
		if err != nil {
			return err
		}
		if err := validateRel(rel); err != nil {
			return err
		}
		target := filepath.Join(filesDirPath, rel)
		if err := ensureChild(filesDirPath, target); err != nil {
			return err
		}
		onDisk, err := regularFileExists(entry.Path)
		if err != nil {
			return err
		}
		if !onDisk {
			entry.OnDisk = false
			entry.BackupRel = ""
			continue
		}
		mode := os.FileMode(entry.Mode).Perm()
		if mode == 0 {
			if info, err := os.Stat(entry.Path); err == nil {
				mode = info.Mode().Perm()
			}
		}
		if err := atomicCopyFile(entry.Path, target, mode); err != nil {
			return err
		}
		entry.OnDisk = true
		entry.BackupRel = rel
	}
	for i := range manifest.ManagedBlocks {
		entry := &manifest.ManagedBlocks[i]
		if err := validateManagedAbsPath(m.paths, entry.Path); err != nil {
			return err
		}
		if err := normalizeBlockEntry(entry); err != nil {
			return err
		}
		data, err := os.ReadFile(entry.Path)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				entry.BlockContent = ""
				continue
			}
			return err
		}
		if content, ok := extractBlock(data, entry.StartMarker, entry.EndMarker); ok {
			entry.BlockContent = content
		} else {
			entry.BlockContent = ""
		}
	}
	for i := range manifest.LaunchAgents {
		entry := &manifest.LaunchAgents[i]
		if err := validateLaunchAgentPaths(m.paths, entry); err != nil {
			return err
		}
		rel, err := HomeRelative(m.paths.HomeDir(), entry.PlistPath)
		if err != nil {
			return err
		}
		if err := validateRel(rel); err != nil {
			return err
		}
		target := filepath.Join(filesDirPath, rel)
		if err := ensureChild(filesDirPath, target); err != nil {
			return err
		}
		exists, err := regularFileExists(entry.PlistPath)
		if err != nil {
			return err
		}
		if !exists {
			entry.BackupRel = ""
			continue
		}
		if err := atomicCopyFile(entry.PlistPath, target, 0o644); err != nil {
			return err
		}
		entry.BackupRel = rel
	}
	for i := range manifest.Defaults {
		entry := &manifest.Defaults[i]
		domain, target, err := normalizeDefaults(entry.Domain, entry.Target)
		if err != nil {
			return err
		}
		if isPathTarget(target) {
			target, err = canonicalManagedAbsPath(m.paths, target)
			if err != nil {
				return err
			}
		}
		entry.Domain, entry.Target = domain, target
		name, err := defaultsBackupName(domain, target)
		if err != nil {
			return err
		}
		exists, err := m.defaultsExists(target)
		if err != nil {
			return err
		}
		entry.ExistedBefore = exists
		if !exists {
			entry.BackupRel = ""
			continue
		}
		data, err := m.defaultsExport(target)
		if err != nil {
			return err
		}
		dest := filepath.Join(defaultsDirPath, name)
		if err := ensureChild(defaultsDirPath, dest); err != nil {
			return err
		}
		if err := atomicWriteFile(dest, data, 0o644); err != nil {
			return err
		}
		entry.BackupRel = name
	}
	return nil
}

func (m *Manager) captureDrift(dir string, snap *Snapshot) error {
	driftPath := m.paths.StatePath(stateDrift)
	data, err := os.ReadFile(driftPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			snap.HasDrift = false
			return nil
		}
		return err
	}
	if err := atomicWriteFile(filepath.Join(dir, stateDrift), data, 0o644); err != nil {
		return err
	}
	snap.HasDrift = true
	return nil
}

func validateManagedAbsPath(paths state.Paths, path string) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("managed path must not be empty")
	}
	if strings.ContainsRune(path, 0) {
		return errors.New("managed path contains NUL")
	}
	if !filepath.IsAbs(path) {
		return fmt.Errorf("managed path must be absolute: %q", path)
	}
	if err := paths.ValidateManagedPath(path); err != nil {
		return err
	}
	return nil
}

func canonicalManagedAbsPath(paths state.Paths, path string) (string, error) {
	if err := validateManagedAbsPath(paths, path); err != nil {
		return "", err
	}
	resolved, err := state.ResolvePath(path)
	if err != nil {
		return "", fmt.Errorf("resolve managed path %q: %w", path, err)
	}
	if err := paths.ValidateManagedPath(resolved); err != nil {
		return "", err
	}
	return resolved, nil
}

func validateLaunchAgentPaths(paths state.Paths, entry *LaunchAgentEntry) error {
	if strings.TrimSpace(entry.Label) == "" {
		return errors.New("launch agent label must not be empty")
	}
	plistPath, err := canonicalManagedAbsPath(paths, entry.PlistPath)
	if err != nil {
		return fmt.Errorf("launch agent %q plist: %w", entry.Label, err)
	}
	entry.PlistPath = plistPath
	for i, program := range entry.ProgramPaths {
		resolved, err := canonicalManagedAbsPath(paths, program)
		if err != nil {
			return fmt.Errorf("launch agent %q program: %w", entry.Label, err)
		}
		entry.ProgramPaths[i] = resolved
	}
	return nil
}

func normalizeBlockEntry(entry *ManagedBlockEntry) error {
	if strings.TrimSpace(entry.BlockID) == "" {
		return errors.New("managed block id must not be empty")
	}
	if err := validateToken(entry.BlockID); err != nil {
		return fmt.Errorf("managed block id: %w", err)
	}
	if entry.StartMarker == "" || entry.EndMarker == "" {
		entry.StartMarker, entry.EndMarker = defaultMarkers(entry.BlockID)
	}
	if entry.StartMarker == entry.EndMarker {
		return errors.New("managed block markers must differ")
	}
	return nil
}

func regularFileExists(path string) (bool, error) {
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	if info.IsDir() {
		return false, fmt.Errorf("expected a file but found a directory: %q", path)
	}
	return true, nil
}

// FileRegistration registers a managed whole file before mutation.
type FileRegistration struct {
	Path        string
	TemplateRel string
	Mode        os.FileMode
}

// ManagedBlockRegistration registers a managed marker block before mutation.
type ManagedBlockRegistration struct {
	Path        string
	BlockID     string
	StartMarker string
	EndMarker   string
}

// LaunchAgentRegistration registers a launchd agent before mutation.
type LaunchAgentRegistration struct {
	Label        string
	PlistPath    string
	ProgramPaths []string
}

// DefaultsRegistration registers a defaults domain or .plist target.
type DefaultsRegistration struct {
	Domain string
	Target string
}

func findFileIndex(entries []FileEntry, path string) int {
	for i := range entries {
		if entries[i].Path == path {
			return i
		}
	}
	return -1
}

func findBlockIndex(entries []ManagedBlockEntry, path, blockID string) int {
	for i := range entries {
		if entries[i].Path == path && entries[i].BlockID == blockID {
			return i
		}
	}
	return -1
}

func findAgentIndex(entries []LaunchAgentEntry, label, plistPath string) int {
	for i := range entries {
		if entries[i].Label == label || entries[i].PlistPath == plistPath {
			return i
		}
	}
	return -1
}

func findDefaultsIndex(entries []DefaultsEntry, key string) int {
	for i := range entries {
		if defaultsKey(entries[i].Domain, entries[i].Target) == key {
			return i
		}
	}
	return -1
}

func (m *Manager) updatePreInstall(fn func(pre *Snapshot, dir string) (bool, error)) error {
	dir, err := m.snapshotDir(PreInstallID)
	if err != nil {
		return err
	}
	exists, err := fileExists(filepath.Join(dir, snapshotFile))
	if err != nil {
		return err
	}
	if exists {
		snap, err := loadSnapshotFile(dir, PreInstallID)
		if err != nil {
			return err
		}
		changed, err := fn(&snap, dir)
		if err != nil {
			return err
		}
		if changed {
			return writeSnapshotJSON(dir, snap)
		}
		return nil
	}
	if err := os.MkdirAll(m.paths.StateDir(), 0o755); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(m.paths.StateDir(), ".pre-install-stage-")
	if err != nil {
		return err
	}
	committed := false
	defer func() {
		if !committed {
			_ = os.RemoveAll(stage)
		}
	}()
	if err := os.Chmod(stage, 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(stage, filesDir), 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(stage, defaultsDir), 0o755); err != nil {
		return err
	}
	seq, err := m.nextSeq()
	if err != nil {
		return err
	}
	snap := Snapshot{
		SchemaVersion: SchemaVersion,
		ID:            PreInstallID,
		Kind:          KindPreInstall,
		CreatedAt:     m.now().UTC(),
		Seq:           seq,
		Manifest:      emptyManifest(),
	}
	changed, err := fn(&snap, stage)
	if err != nil {
		return err
	}
	if !changed {
		return nil
	}
	if err := writeSnapshotJSON(stage, snap); err != nil {
		return err
	}
	root := m.snapshotsRoot()
	if err := os.MkdirAll(root, 0o755); err != nil {
		return err
	}
	if err := os.Rename(stage, dir); err != nil {
		return err
	}
	committed = true
	return nil
}

// RegisterFile records a managed file's pre-mutation state into pre-install
// (write-once per canonical path) and adds/updates it in the active manifest.
func (m *Manager) RegisterFile(reg FileRegistration) error {
	path, err := canonicalManagedAbsPath(m.paths, reg.Path)
	if err != nil {
		return err
	}
	if reg.TemplateRel != "" {
		if err := validateRel(reg.TemplateRel); err != nil {
			return fmt.Errorf("template_rel: %w", err)
		}
	}
	var preEntry FileEntry
	err = m.updatePreInstall(func(pre *Snapshot, preDir string) (bool, error) {
		if idx := findFileIndex(pre.Manifest.Files, path); idx >= 0 {
			preEntry = pre.Manifest.Files[idx]
			return false, nil
		}
		exists, err := regularFileExists(path)
		if err != nil {
			return false, err
		}
		preEntry = FileEntry{
			Path:          path,
			TemplateRel:   reg.TemplateRel,
			ExistedBefore: exists,
			OnDisk:        exists,
			Mode:          uint32(reg.Mode.Perm()),
		}
		if exists {
			rel, err := HomeRelative(m.paths.HomeDir(), path)
			if err != nil {
				return false, err
			}
			if err := validateRel(rel); err != nil {
				return false, err
			}
			target := filepath.Join(preDir, filesDir, rel)
			if err := ensureChild(filepath.Join(preDir, filesDir), target); err != nil {
				return false, err
			}
			mode := reg.Mode.Perm()
			if mode == 0 {
				if info, err := os.Stat(path); err == nil {
					mode = info.Mode().Perm()
				}
			}
			if err := atomicCopyFile(path, target, mode); err != nil {
				return false, err
			}
			preEntry.BackupRel = rel
		}
		pre.Manifest.Files = append(pre.Manifest.Files, preEntry)
		return true, nil
	})
	if err != nil {
		return err
	}
	manifest, err := m.LoadManifest()
	if err != nil {
		return err
	}
	if idx := findFileIndex(manifest.Files, path); idx >= 0 {
		entry := &manifest.Files[idx]
		if entry.TemplateRel == "" && reg.TemplateRel != "" {
			entry.TemplateRel = reg.TemplateRel
		}
		if entry.Mode == 0 && preEntry.Mode != 0 {
			entry.Mode = preEntry.Mode
		}
		if reg.Mode != 0 {
			entry.Mode = uint32(reg.Mode.Perm())
		}
		return m.saveManifest(manifest)
	}
	mode := preEntry.Mode
	if reg.Mode != 0 {
		mode = uint32(reg.Mode.Perm())
	}
	manifest.Files = append(manifest.Files, FileEntry{
		Path:          path,
		TemplateRel:   reg.TemplateRel,
		ExistedBefore: preEntry.ExistedBefore,
		OnDisk:        preEntry.OnDisk,
		BackupRel:     preEntry.BackupRel,
		Mode:          mode,
	})
	return m.saveManifest(manifest)
}

// RegisterDefaults records a defaults domain or explicit .plist target before
// mutation, write-once in pre-install.
func (m *Manager) RegisterDefaults(reg DefaultsRegistration) error {
	domain, target, err := normalizeDefaults(reg.Domain, reg.Target)
	if err != nil {
		return err
	}
	if isPathTarget(target) {
		target, err = canonicalManagedAbsPath(m.paths, target)
		if err != nil {
			return err
		}
	}
	key := defaultsKey(domain, target)
	var preEntry DefaultsEntry
	err = m.updatePreInstall(func(pre *Snapshot, preDir string) (bool, error) {
		if idx := findDefaultsIndex(pre.Manifest.Defaults, key); idx >= 0 {
			preEntry = pre.Manifest.Defaults[idx]
			return false, nil
		}
		entry, err := m.captureDefaults(preDir, domain, target)
		if err != nil {
			return false, err
		}
		preEntry = entry
		pre.Manifest.Defaults = append(pre.Manifest.Defaults, entry)
		return true, nil
	})
	if err != nil {
		return err
	}
	manifest, err := m.LoadManifest()
	if err != nil {
		return err
	}
	if findDefaultsIndex(manifest.Defaults, key) >= 0 {
		return nil
	}
	manifest.Defaults = append(manifest.Defaults, DefaultsEntry{
		Domain:        domain,
		Target:        target,
		ExistedBefore: preEntry.ExistedBefore,
		BackupRel:     preEntry.BackupRel,
	})
	if err := m.saveManifest(manifest); err != nil {
		return err
	}
	return m.ensureActiveManifest()
}

// RegisterManagedBlock records a marker-delimited block and backs up the
// original file once per canonical path in pre-install.
func (m *Manager) RegisterManagedBlock(reg ManagedBlockRegistration) error {
	path, err := canonicalManagedAbsPath(m.paths, reg.Path)
	if err != nil {
		return err
	}
	if strings.TrimSpace(reg.BlockID) == "" {
		return errors.New("managed block id must not be empty")
	}
	if err := validateToken(reg.BlockID); err != nil {
		return fmt.Errorf("managed block id: %w", err)
	}
	startMarker, endMarker := reg.StartMarker, reg.EndMarker
	if startMarker == "" || endMarker == "" {
		startMarker, endMarker = defaultMarkers(reg.BlockID)
	}
	if startMarker == endMarker {
		return errors.New("managed block markers must differ")
	}
	var preEntry ManagedBlockEntry
	err = m.updatePreInstall(func(pre *Snapshot, preDir string) (bool, error) {
		if idx := findBlockIndex(pre.Manifest.ManagedBlocks, path, reg.BlockID); idx >= 0 {
			preEntry = pre.Manifest.ManagedBlocks[idx]
			return false, nil
		}
		preEntry = ManagedBlockEntry{
			Path:        path,
			BlockID:     reg.BlockID,
			StartMarker: startMarker,
			EndMarker:   endMarker,
		}
		priorIndex := -1
		for i := range pre.Manifest.ManagedBlocks {
			if pre.Manifest.ManagedBlocks[i].Path == path {
				priorIndex = i
				break
			}
		}
		if priorIndex >= 0 {
			prior := pre.Manifest.ManagedBlocks[priorIndex]
			preEntry.ExistedBefore = prior.ExistedBefore
			preEntry.BackupRel = prior.BackupRel
		} else {
			exists, err := regularFileExists(path)
			if err != nil {
				return false, err
			}
			preEntry.ExistedBefore = exists
			if exists {
				rel, err := HomeRelative(m.paths.HomeDir(), path)
				if err != nil {
					return false, err
				}
				if err := validateRel(rel); err != nil {
					return false, err
				}
				target := filepath.Join(preDir, filesDir, rel)
				if err := ensureChild(filepath.Join(preDir, filesDir), target); err != nil {
					return false, err
				}
				if err := atomicCopyFile(path, target, 0); err != nil {
					return false, err
				}
				preEntry.BackupRel = rel
			}
		}
		pre.Manifest.ManagedBlocks = append(pre.Manifest.ManagedBlocks, preEntry)
		return true, nil
	})
	if err != nil {
		return err
	}
	manifest, err := m.LoadManifest()
	if err != nil {
		return err
	}
	if findBlockIndex(manifest.ManagedBlocks, path, reg.BlockID) >= 0 {
		return nil
	}
	manifest.ManagedBlocks = append(manifest.ManagedBlocks, ManagedBlockEntry{
		Path:          path,
		BlockID:       preEntry.BlockID,
		StartMarker:   preEntry.StartMarker,
		EndMarker:     preEntry.EndMarker,
		ExistedBefore: preEntry.ExistedBefore,
		BackupRel:     preEntry.BackupRel,
	})
	if err := m.saveManifest(manifest); err != nil {
		return err
	}
	return m.ensureActiveManifest()
}

// RegisterLaunchAgent records a launchd agent before mutation.
func (m *Manager) RegisterLaunchAgent(reg LaunchAgentRegistration) error {
	entry := LaunchAgentEntry{
		Label:        reg.Label,
		PlistPath:    reg.PlistPath,
		ProgramPaths: append([]string{}, reg.ProgramPaths...),
	}
	if err := validateLaunchAgentPaths(m.paths, &entry); err != nil {
		return err
	}
	var preEntry LaunchAgentEntry
	err := m.updatePreInstall(func(pre *Snapshot, preDir string) (bool, error) {
		if idx := findAgentIndex(pre.Manifest.LaunchAgents, entry.Label, entry.PlistPath); idx >= 0 {
			preEntry = pre.Manifest.LaunchAgents[idx]
			return false, nil
		}
		exists, err := regularFileExists(entry.PlistPath)
		if err != nil {
			return false, err
		}
		preEntry = LaunchAgentEntry{
			Label:         entry.Label,
			PlistPath:     entry.PlistPath,
			ProgramPaths:  entry.ProgramPaths,
			ExistedBefore: exists,
		}
		if exists {
			rel, err := HomeRelative(m.paths.HomeDir(), entry.PlistPath)
			if err != nil {
				return false, err
			}
			if err := validateRel(rel); err != nil {
				return false, err
			}
			target := filepath.Join(preDir, filesDir, rel)
			if err := ensureChild(filepath.Join(preDir, filesDir), target); err != nil {
				return false, err
			}
			if err := atomicCopyFile(entry.PlistPath, target, 0o644); err != nil {
				return false, err
			}
			preEntry.BackupRel = rel
		}
		pre.Manifest.LaunchAgents = append(pre.Manifest.LaunchAgents, preEntry)
		return true, nil
	})
	if err != nil {
		return err
	}
	manifest, err := m.LoadManifest()
	if err != nil {
		return err
	}
	if findAgentIndex(manifest.LaunchAgents, entry.Label, entry.PlistPath) >= 0 {
		return nil
	}
	manifest.LaunchAgents = append(manifest.LaunchAgents, LaunchAgentEntry{
		Label:         preEntry.Label,
		PlistPath:     preEntry.PlistPath,
		ProgramPaths:  append([]string{}, preEntry.ProgramPaths...),
		ExistedBefore: preEntry.ExistedBefore,
		BackupRel:     preEntry.BackupRel,
	})
	if err := m.saveManifest(manifest); err != nil {
		return err
	}
	return m.ensureActiveManifest()
}

// ReadSnapshot loads a snapshot by id.
func (m *Manager) ReadSnapshot(id string) (Snapshot, error) {
	return m.loadSnapshot(id)
}

// SnapshotManifest returns the manifest embedded in snapshot id.
func (m *Manager) SnapshotManifest(id string) (Manifest, error) {
	snap, err := m.loadSnapshot(id)
	if err != nil {
		return Manifest{}, err
	}
	return snap.Manifest, nil
}

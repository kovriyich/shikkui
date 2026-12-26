// Package drift implements three-way SHA-256 configuration drift detection
// and safe refresh-config updates.
package drift

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/kovriyich/shikkui/internal/state"
)

// SchemaVersion is the on-disk drift database schema version.
const SchemaVersion = 1

// Status classifies a managed file's drift state.
type Status string

const (
	// Clean means shipped == applied == disk.
	Clean Status = "clean"
	// SafeUpdate means applied == disk and shipped != applied.
	SafeUpdate Status = "safe_update"
	// UserModified means shipped == applied and disk != applied.
	UserModified Status = "user_modified"
	// Conflict means shipped, applied, and disk disagree.
	Conflict Status = "conflict"
	// AlreadyMatchesShipped means shipped == disk and shipped != applied.
	AlreadyMatchesShipped Status = "already_matches_shipped"
	// DeletedOnDisk means the managed file is absent on disk.
	DeletedOnDisk Status = "deleted_on_disk"
)

// FileRecord stores the last applied hash and source template for one path.
type FileRecord struct {
	TemplateRel string `json:"template_rel"`
	Applied     string `json:"applied"`
}

// Database is the schema_version 1 drift tracking database.
type Database struct {
	SchemaVersion int                   `json:"schema_version"`
	Files         map[string]FileRecord `json:"files"`
}

// Store reads and updates the Tier 3 drift database for one Paths.
type Store struct {
	paths state.Paths
	now   func() time.Time
}

// New creates a drift Store.
func New(paths state.Paths) *Store {
	return &Store{paths: paths, now: time.Now}
}

// SetClock overrides the clock used for backup epoch names.
func (s *Store) SetClock(now func() time.Time) {
	if now != nil {
		s.now = now
	}
}

// HashBytes returns the lowercase hex SHA-256 digest of data.
func HashBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// ClassifyHashes classifies three SHA-256 hex digests. An empty disk hash
// means the file is absent on disk.
func ClassifyHashes(shipped, applied, disk string) Status {
	if disk == "" {
		return DeletedOnDisk
	}
	switch {
	case shipped == applied && applied == disk:
		return Clean
	case applied == disk && shipped != applied:
		return SafeUpdate
	case shipped == applied && disk != applied:
		return UserModified
	case shipped == disk && shipped != applied:
		return AlreadyMatchesShipped
	default:
		return Conflict
	}
}

func (s *Store) dbPath() string {
	return s.paths.StatePath("drift.json")
}

// Load reads the drift database, returning an empty one when absent.
func (s *Store) Load() (Database, error) {
	data, err := os.ReadFile(s.dbPath())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Database{SchemaVersion: SchemaVersion, Files: map[string]FileRecord{}}, nil
		}
		return Database{}, err
	}
	var db Database
	if err := json.Unmarshal(data, &db); err != nil {
		return Database{}, fmt.Errorf("parse drift.json: %w", err)
	}
	if db.SchemaVersion != SchemaVersion {
		return Database{}, fmt.Errorf("unsupported drift schema_version %d", db.SchemaVersion)
	}
	if db.Files == nil {
		db.Files = map[string]FileRecord{}
	}
	return db, nil
}

// Save writes the drift database atomically.
func (s *Store) Save(db Database) error {
	if db.SchemaVersion == 0 {
		db.SchemaVersion = SchemaVersion
	}
	if db.Files == nil {
		db.Files = map[string]FileRecord{}
	}
	data, err := json.MarshalIndent(db, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return atomicWriteFile(s.dbPath(), data, 0o644)
}

// SetApplied records the applied hash for path.
func (s *Store) SetApplied(path, templateRel, hash string) error {
	canonical, err := state.ResolvePath(path)
	if err != nil {
		return err
	}
	path = canonical
	db, err := s.Load()
	if err != nil {
		return err
	}
	if db.Files == nil {
		db.Files = map[string]FileRecord{}
	}
	record := db.Files[path]
	if templateRel != "" {
		record.TemplateRel = templateRel
	}
	record.Applied = hash
	db.Files[path] = record
	return s.Save(db)
}

// RecordApplied hashes data and records it as the applied content for path.
func (s *Store) RecordApplied(path, templateRel string, data []byte) error {
	return s.SetApplied(path, templateRel, HashBytes(data))
}

// RefreshResult reports the outcome of a refresh-config operation.
type RefreshResult struct {
	Path        string
	Status      Status
	Diff        string
	BackupPath  string
	Wrote       bool
	ShippedHash string
	AppliedHash string
	DiskHash    string
}

func writeConfigFile(path string, data []byte) error {
	mode := os.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	return atomicWriteFile(path, data, mode)
}

func (s *Store) uniqueBackupPath(rel string) (string, error) {
	root := s.paths.StatePath("backups")
	epoch := s.now().Unix()
	for {
		candidateRel := fmt.Sprintf("%s.bak.%d", rel, epoch)
		if err := validateRel(candidateRel); err != nil {
			return "", err
		}
		candidate := filepath.Join(root, candidateRel)
		if err := ensureChild(root, candidate); err != nil {
			return "", err
		}
		if _, err := os.Lstat(candidate); errors.Is(err, os.ErrNotExist) {
			return candidate, nil
		} else if err != nil {
			return "", err
		}
		epoch++
	}
}

// RefreshConfig reconciles one managed config file using three-way SHA-256
// drift detection. templateRel may be empty when the database already knows it.
func (s *Store) RefreshConfig(path, templateRel string, dryRun bool) (RefreshResult, error) {
	if !filepath.IsAbs(path) {
		return RefreshResult{}, fmt.Errorf("config path must be absolute: %q", path)
	}
	canonical, err := state.ResolvePath(path)
	if err != nil {
		return RefreshResult{}, err
	}
	path = canonical
	if err := s.paths.ValidateManagedPath(path); err != nil {
		return RefreshResult{}, err
	}
	db, err := s.Load()
	if err != nil {
		return RefreshResult{}, err
	}
	record := db.Files[path]
	if templateRel == "" {
		templateRel = record.TemplateRel
	}
	if templateRel == "" {
		return RefreshResult{}, fmt.Errorf("path %q is not a registered managed config entry", path)
	}
	if err := validateRel(templateRel); err != nil {
		return RefreshResult{}, fmt.Errorf("template_rel: %w", err)
	}
	shareDir := s.paths.ShareDir()
	if shareDir == "" {
		return RefreshResult{}, errors.New("share directory is unavailable")
	}
	shippedPath := filepath.Join(shareDir, templateRel)
	if err := ensureChild(shareDir, shippedPath); err != nil {
		return RefreshResult{}, err
	}
	shippedData, err := os.ReadFile(shippedPath)
	if err != nil {
		return RefreshResult{}, fmt.Errorf("read shipped template %q: %w", shippedPath, err)
	}
	var diskData []byte
	diskExists := true
	diskData, err = os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			diskExists = false
			diskData = nil
		} else {
			return RefreshResult{}, err
		}
	}
	shippedHash := HashBytes(shippedData)
	diskHash := ""
	if diskExists {
		diskHash = HashBytes(diskData)
	}
	status := ClassifyHashes(shippedHash, record.Applied, diskHash)
	result := RefreshResult{
		Path:        path,
		Status:      status,
		ShippedHash: shippedHash,
		AppliedHash: record.Applied,
		DiskHash:    diskHash,
	}
	if status != Clean {
		oldData := diskData
		if !diskExists {
			oldData = nil
		}
		base := filepath.Base(path)
		result.Diff = UnifiedDiff(oldData, shippedData, "disk/"+base, "shipped/"+base)
	}
	if dryRun {
		return result, nil
	}
	changed := false
	updateApplied := func() {
		if db.Files == nil {
			db.Files = map[string]FileRecord{}
		}
		rec := db.Files[path]
		rec.TemplateRel = templateRel
		rec.Applied = shippedHash
		db.Files[path] = rec
		result.AppliedHash = shippedHash
		changed = true
	}
	switch status {
	case Clean:
		return result, nil
	case AlreadyMatchesShipped:
		updateApplied()
	case SafeUpdate:
		if err := writeConfigFile(path, shippedData); err != nil {
			return RefreshResult{}, err
		}
		result.Wrote = true
		updateApplied()
	case UserModified, Conflict:
		rel, err := BackupRel(s.paths, templateRel, path)
		if err != nil {
			return RefreshResult{}, err
		}
		backupPath, err := s.uniqueBackupPath(rel)
		if err != nil {
			return RefreshResult{}, err
		}
		mode := os.FileMode(0o644)
		if info, err := os.Stat(path); err == nil {
			mode = info.Mode().Perm()
		}
		if err := atomicWriteFile(backupPath, diskData, mode); err != nil {
			return RefreshResult{}, fmt.Errorf("write backup %q: %w", backupPath, err)
		}
		result.BackupPath = backupPath
		if err := writeConfigFile(path, shippedData); err != nil {
			return RefreshResult{}, err
		}
		result.Wrote = true
		updateApplied()
	case DeletedOnDisk:
		if err := atomicWriteFile(path, shippedData, 0o644); err != nil {
			return RefreshResult{}, err
		}
		result.Wrote = true
		updateApplied()
	default:
		return RefreshResult{}, fmt.Errorf("unknown drift status %q", status)
	}
	if changed {
		if err := s.Save(db); err != nil {
			return RefreshResult{}, err
		}
	}
	return result, nil
}

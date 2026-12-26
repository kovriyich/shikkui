package snapshot

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	defaultsBinary = "/usr/bin/defaults"
	plutilBinary   = "/usr/bin/plutil"
)

func isPathTarget(target string) bool {
	return filepath.IsAbs(target) || strings.ContainsAny(target, `/\`)
}

func normalizeDefaults(domain, target string) (string, string, error) {
	domain = strings.TrimSpace(domain)
	target = strings.TrimSpace(target)
	if target == "" && domain == "" {
		return "", "", errors.New("defaults registration requires a domain or target")
	}
	if target == "" {
		target = domain
	}
	if isPathTarget(target) {
		if !filepath.IsAbs(target) {
			return "", "", fmt.Errorf("defaults target path must be absolute: %q", target)
		}
		target = filepath.Clean(target)
		if domain == "" {
			base := filepath.Base(target)
			domain = strings.TrimSuffix(base, filepath.Ext(base))
		}
		if err := validateSafeDomain(domain); err != nil {
			return "", "", fmt.Errorf("defaults domain: %w", err)
		}
		return domain, target, nil
	}
	if domain == "" {
		domain = target
	}
	if err := validateSafeDomain(domain); err != nil {
		return "", "", fmt.Errorf("defaults domain: %w", err)
	}
	if err := validateSafeDomain(target); err != nil {
		return "", "", fmt.Errorf("defaults target: %w", err)
	}
	return domain, target, nil
}

func safeDomainFor(domain, target string) (string, error) {
	if strings.TrimSpace(domain) != "" {
		if err := validateSafeDomain(domain); err != nil {
			return "", err
		}
		return domain, nil
	}
	base := filepath.Base(target)
	base = strings.TrimSuffix(base, filepath.Ext(base))
	if err := validateSafeDomain(base); err != nil {
		return "", err
	}
	return base, nil
}

func defaultsBackupName(domain, target string) (string, error) {
	safe, err := safeDomainFor(domain, target)
	if err != nil {
		return "", err
	}
	if isPathTarget(target) {
		sum := sha256.Sum256([]byte(defaultsKey(domain, target)))
		return safe + "-" + hex.EncodeToString(sum[:6]) + ".plist", nil
	}
	return safe + ".plist", nil
}

func defaultsKey(domain, target string) string {
	domain = strings.TrimSpace(domain)
	target = strings.TrimSpace(target)
	if target == "" {
		target = domain
	}
	if target == "" {
		return ""
	}
	if isPathTarget(target) {
		return "path:" + filepath.Clean(target)
	}
	return "target:" + target
}

func (m *Manager) runDefaults(args ...string) (CommandResult, error) {
	return m.runner.Run(defaultsBinary, args, nil)
}

func (m *Manager) defaultsExists(target string) (bool, error) {
	res, err := m.runDefaults("read", target)
	if err != nil {
		return false, err
	}
	if res.ExitCode == 0 {
		return true, nil
	}
	if isMissingDefaultsError(res) {
		return false, nil
	}
	return false, fmt.Errorf("defaults read %q failed: %s", target, strings.TrimSpace(string(res.Stderr)+"\n"+string(res.Stdout)))
}

func (m *Manager) defaultsExport(target string) ([]byte, error) {
	res, err := m.runDefaults("export", target, "-")
	if err != nil {
		return nil, err
	}
	if res.ExitCode != 0 {
		return nil, fmt.Errorf("defaults export %q failed: %s", target, strings.TrimSpace(string(append(res.Stderr, res.Stdout...))))
	}
	return res.Stdout, nil
}

func (m *Manager) captureDefaults(dir, domain, target string) (DefaultsEntry, error) {
	domain, target, err := normalizeDefaults(domain, target)
	if err != nil {
		return DefaultsEntry{}, err
	}
	if isPathTarget(target) {
		target, err = canonicalManagedAbsPath(m.paths, target)
		if err != nil {
			return DefaultsEntry{}, err
		}
	}
	entry := DefaultsEntry{Domain: domain, Target: target}
	name, err := defaultsBackupName(domain, target)
	if err != nil {
		return DefaultsEntry{}, err
	}
	exists, err := m.defaultsExists(target)
	if err != nil {
		return DefaultsEntry{}, err
	}
	entry.ExistedBefore = exists
	if !exists {
		return entry, nil
	}
	data, err := m.defaultsExport(target)
	if err != nil {
		return DefaultsEntry{}, err
	}
	destDir := filepath.Join(dir, defaultsDir)
	if err := ensureChild(destDir, filepath.Join(destDir, name)); err != nil {
		return DefaultsEntry{}, err
	}
	if err := atomicWriteFile(filepath.Join(destDir, name), data, 0o644); err != nil {
		return DefaultsEntry{}, err
	}
	entry.BackupRel = name
	return entry, nil
}

func parseTopLevelDictKeys(data []byte) ([]string, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dictDepth := 0
	inPlist := false
	var keys []string
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("parse plist: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "plist":
				inPlist = true
			case "dict":
				dictDepth++
			case "key":
				if inPlist && dictDepth == 1 {
					var key string
					if err := dec.DecodeElement(&key, &t); err != nil {
						return nil, fmt.Errorf("parse plist key: %w", err)
					}
					keys = append(keys, key)
				}
			}
		case xml.EndElement:
			if t.Name.Local == "dict" {
				dictDepth--
			}
		}
	}
	if !inPlist {
		return nil, errors.New("invalid plist: missing plist root")
	}
	return keys, nil
}

func isXMLPlist(data []byte) bool {
	trimmed := bytes.TrimSpace(data)
	return bytes.HasPrefix(trimmed, []byte("<?xml")) || bytes.HasPrefix(trimmed, []byte("<plist"))
}

func (m *Manager) convertPlistToXML(path string) ([]byte, error) {
	res, err := m.runner.Run(plutilBinary, []string{"-convert", "xml1", "-o", "-", path}, nil)
	if err != nil {
		return nil, err
	}
	if res.ExitCode != 0 {
		return nil, fmt.Errorf("plutil convert %q failed: %s", path, strings.TrimSpace(string(append(res.Stderr, res.Stdout...))))
	}
	return res.Stdout, nil
}

func (m *Manager) readPlistKeys(path string, data []byte) ([]string, error) {
	xmlData := data
	if !isXMLPlist(data) {
		converted, err := m.convertPlistToXML(path)
		if err != nil {
			return nil, err
		}
		xmlData = converted
	}
	return parseTopLevelDictKeys(xmlData)
}

func isMissingDefaultsError(res CommandResult) bool {
	text := strings.ToLower(string(res.Stderr) + "\n" + string(res.Stdout))
	for _, marker := range []string{"does not exist", "not found", "could not be found", "no such domain"} {
		if strings.Contains(text, marker) {
			return true
		}
	}
	return false
}

func (m *Manager) deleteDefaultsDomain(target string) error {
	if isPathTarget(target) {
		resolved, err := canonicalManagedAbsPath(m.paths, target)
		if err != nil {
			return err
		}
		target = resolved
	}
	exists, err := m.defaultsExists(target)
	if err != nil {
		return err
	}
	if exists {
		res, err := m.runDefaults("delete", target)
		if err != nil {
			return err
		}
		if res.ExitCode != 0 && !isMissingDefaultsError(res) {
			return fmt.Errorf("defaults delete %q failed: %s", target, strings.TrimSpace(string(append(res.Stderr, res.Stdout...))))
		}
	}
	if isPathTarget(target) {
		if err := os.Remove(target); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func (m *Manager) restoreDefaultsFromSnapshot(snapshotDir string, entry DefaultsEntry) error {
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
	backupName := entry.BackupRel
	if backupName == "" {
		backupName, err = defaultsBackupName(domain, target)
		if err != nil {
			return err
		}
	}
	if err := validateToken(backupName); err != nil {
		return fmt.Errorf("defaults backup path: %w", err)
	}
	backupRoot := filepath.Join(snapshotDir, defaultsDir)
	backupPath := filepath.Join(backupRoot, backupName)
	if err := ensureChild(backupRoot, backupPath); err != nil {
		return err
	}

	if !entry.ExistedBefore {
		return m.deleteDefaultsDomain(target)
	}

	backupData, err := os.ReadFile(backupPath)
	if err != nil {
		return fmt.Errorf("read defaults backup %q: %w", backupPath, err)
	}
	backupKeys, err := m.readPlistKeys(backupPath, backupData)
	if err != nil {
		return err
	}
	backupSet := make(map[string]struct{}, len(backupKeys))
	for _, key := range backupKeys {
		backupSet[key] = struct{}{}
	}

	liveExists, err := m.defaultsExists(target)
	if err != nil {
		return err
	}
	if liveExists {
		liveData, err := m.defaultsExport(target)
		if err != nil {
			return err
		}
		liveKeys, err := m.readPlistKeys(target, liveData)
		if err != nil {
			return err
		}
		for _, key := range liveKeys {
			if _, ok := backupSet[key]; ok {
				continue
			}
			res, err := m.runDefaults("delete", target, key)
			if err != nil {
				return err
			}
			if res.ExitCode != 0 && !isMissingDefaultsError(res) {
				return fmt.Errorf("defaults delete %q %q failed: %s", target, key, strings.TrimSpace(string(append(res.Stderr, res.Stdout...))))
			}
		}
	}

	importPath := backupPath
	var tempPath string
	if !isXMLPlist(backupData) {
		converted, err := m.convertPlistToXML(backupPath)
		if err != nil {
			return err
		}
		tmp, err := os.CreateTemp("", "shikkui-import-*.plist")
		if err != nil {
			return err
		}
		tempPath = tmp.Name()
		defer func() { _ = os.Remove(tempPath) }()
		if _, err := tmp.Write(converted); err != nil {
			_ = tmp.Close()
			return err
		}
		if err := tmp.Close(); err != nil {
			return err
		}
		importPath = tempPath
	}

	res, err := m.runDefaults("import", target, importPath)
	if err != nil {
		return err
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("defaults import %q failed: %s", target, strings.TrimSpace(string(append(res.Stderr, res.Stdout...))))
	}
	return nil
}

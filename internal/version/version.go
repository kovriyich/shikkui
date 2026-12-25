// Package version holds build-time version metadata and formatting helpers.
package version

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var (
	// Version is the semantic version injected at build time via -ldflags.
	Version = "dev"
	// Commit is the short git commit SHA injected at build time via -ldflags.
	Commit = "none"
	// Date is the UTC build date injected at build time via -ldflags.
	Date = "unknown"
)

type lockManifest struct {
	OmarchyCompat struct {
		TargetRelease string `json:"target_release"`
	} `json:"omarchy_compat"`
	BaselineTag string `json:"baseline_tag"`
}

// Format returns the human-readable shikkui version string using package-level build metadata.
func Format(omarchyCompat string) string {
	return FormatFor("shikkui", Version, Commit, Date, omarchyCompat)
}

// FormatFor formats a binary version line with optional upstream Omarchy compatibility metadata.
func FormatFor(binary, ver, commit, date, omarchyCompat string) string {
	v := normalizeVersion(ver)
	c := strings.TrimSpace(commit)
	if c == "" {
		c = "none"
	}
	d := strings.TrimSpace(date)
	if d == "" {
		d = "unknown"
	}
	compat := strings.TrimSpace(omarchyCompat)
	if compat != "" {
		return fmt.Sprintf("%s %s (commit %s, built %s, omarchy %s)", binary, v, c, d, compat)
	}
	return fmt.Sprintf("%s %s (commit %s, built %s)", binary, v, c, d)
}

func normalizeVersion(ver string) string {
	v := strings.TrimSpace(ver)
	if v == "" {
		return "dev"
	}
	if v == "dev" || strings.HasPrefix(v, "v") {
		return v
	}
	if v[0] >= '0' && v[0] <= '9' {
		return "v" + v
	}
	return v
}

// ReadOmarchyCompat reads the target upstream Omarchy release from an upstream/lock.json file.
// It returns an empty string if the file is missing, unreadable, or lacks a release field.
func ReadOmarchyCompat(lockPath string) string {
	if strings.TrimSpace(lockPath) == "" {
		return ""
	}
	data, err := os.ReadFile(lockPath)
	if err != nil {
		return ""
	}
	var m lockManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return ""
	}
	if v := strings.TrimSpace(m.OmarchyCompat.TargetRelease); v != "" {
		return v
	}
	return strings.TrimSpace(m.BaselineTag)
}

// FindOmarchyCompat searches candidate locations for upstream/lock.json and returns
// the pinned Omarchy target release, or an empty string if none is found.
func FindOmarchyCompat(shareDir, cwd, exePath string) string {
	var candidates []string
	if d := strings.TrimSpace(shareDir); d != "" {
		candidates = append(candidates, filepath.Join(d, "upstream", "lock.json"))
	}
	if d := strings.TrimSpace(cwd); d != "" {
		candidates = append(candidates, filepath.Join(d, "upstream", "lock.json"))
	}
	if p := strings.TrimSpace(exePath); p != "" {
		exeDir := filepath.Dir(p)
		candidates = append(candidates, filepath.Join(exeDir, "..", "share", "shikkui", "upstream", "lock.json"))
	}
	for _, path := range candidates {
		if compat := ReadOmarchyCompat(path); compat != "" {
			return compat
		}
	}
	return ""
}

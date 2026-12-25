package version

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFormatFor(t *testing.T) {
	tests := []struct {
		name          string
		binary        string
		ver           string
		commit        string
		date          string
		omarchyCompat string
		want          string
	}{
		{
			name:          "semver without v prefix and omarchy compat",
			binary:        "shikkui",
			ver:           "0.1.0",
			commit:        "abc1234",
			date:          "2026-12-25",
			omarchyCompat: "v4.6.3",
			want:          "shikkui v0.1.0 (commit abc1234, built 2026-12-25, omarchy v4.6.3)",
		},
		{
			name:          "semver with v prefix",
			binary:        "shikkui",
			ver:           "v0.5.0-rc.1",
			commit:        "deadbee",
			date:          "2026-12-25",
			omarchyCompat: "v4.6.3",
			want:          "shikkui v0.5.0-rc.1 (commit deadbee, built 2026-12-25, omarchy v4.6.3)",
		},
		{
			name:          "dev build without omarchy compat",
			binary:        "shikkui",
			ver:           "dev",
			commit:        "none",
			date:          "unknown",
			omarchyCompat: "",
			want:          "shikkui dev (commit none, built unknown)",
		},
		{
			name:          "empty metadata defaults safely",
			binary:        "shikkui-sync",
			ver:           "",
			commit:        "",
			date:          "",
			omarchyCompat: "",
			want:          "shikkui-sync dev (commit none, built unknown)",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := FormatFor(tc.binary, tc.ver, tc.commit, tc.date, tc.omarchyCompat)
			if got != tc.want {
				t.Fatalf("FormatFor() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestFormatUsesPackageVars(t *testing.T) {
	origV, origC, origD := Version, Commit, Date
	t.Cleanup(func() {
		Version, Commit, Date = origV, origC, origD
	})

	Version = "0.1.0"
	Commit = "abc1234"
	Date = "2026-12-25"

	want := "shikkui v0.1.0 (commit abc1234, built 2026-12-25, omarchy v4.6.3)"
	if got := Format("v4.6.3"); got != want {
		t.Fatalf("Format() = %q, want %q", got, want)
	}
}

func TestReadAndFindOmarchyCompat(t *testing.T) {
	shareDir := t.TempDir()
	lockDir := filepath.Join(shareDir, "upstream")
	if err := os.MkdirAll(lockDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	lockPath := filepath.Join(lockDir, "lock.json")
	content := `{"omarchy_compat":{"target_release":"v4.6.3"}}`
	if err := os.WriteFile(lockPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write lock.json: %v", err)
	}

	if got := ReadOmarchyCompat(lockPath); got != "v4.6.3" {
		t.Fatalf("ReadOmarchyCompat() = %q, want %q", got, "v4.6.3")
	}

	if got := FindOmarchyCompat(shareDir, "", ""); got != "v4.6.3" {
		t.Fatalf("FindOmarchyCompat(shareDir) = %q, want %q", got, "v4.6.3")
	}

	// Fallback to baseline_tag if omarchy_compat.target_release is absent.
	baselineOnly := `{"baseline_tag":"v4.6.3"}`
	if err := os.WriteFile(lockPath, []byte(baselineOnly), 0o644); err != nil {
		t.Fatalf("write baseline lock.json: %v", err)
	}
	if got := ReadOmarchyCompat(lockPath); got != "v4.6.3" {
		t.Fatalf("ReadOmarchyCompat(baseline_tag) = %q, want %q", got, "v4.6.3")
	}

	// Missing file returns empty string.
	if got := FindOmarchyCompat(t.TempDir(), t.TempDir(), ""); got != "" {
		t.Fatalf("FindOmarchyCompat(empty) = %q, want empty", got)
	}
}

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunHelp(t *testing.T) {
	for _, args := range [][]string{nil, {"help"}, {"--help"}, {"-h"}} {
		var stdout, stderr bytes.Buffer
		code := run(args, &stdout, &stderr, func(string) string { return "" }, "", "")
		if code != 0 {
			t.Fatalf("run(%v) code = %d, want 0", args, code)
		}
		if stderr.Len() != 0 {
			t.Fatalf("run(%v) unexpected stderr: %q", args, stderr.String())
		}
		for _, want := range []string{"install", "update", "rollback", "uninstall", "doctor", "theme", "setup", "version"} {
			if !strings.Contains(stdout.String(), want) {
				t.Fatalf("help output missing %q:\n%s", want, stdout.String())
			}
		}
	}
}

func TestRunVersion(t *testing.T) {
	shareDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(shareDir, "upstream"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	lockJSON := `{"omarchy_compat":{"target_release":"v4.6.3"}}`
	if err := os.WriteFile(filepath.Join(shareDir, "upstream", "lock.json"), []byte(lockJSON), 0o644); err != nil {
		t.Fatalf("write lock.json: %v", err)
	}

	getenv := func(k string) string {
		if k == "SHIKKUI_SHARE_DIR" {
			return shareDir
		}
		return ""
	}

	for _, arg := range []string{"version", "--version", "-v"} {
		var stdout, stderr bytes.Buffer
		code := run([]string{arg}, &stdout, &stderr, getenv, "", "")
		if code != 0 {
			t.Fatalf("run(%q) code = %d, want 0", arg, code)
		}
		out := strings.TrimSpace(stdout.String())
		if !strings.HasPrefix(out, "shikkui ") || !strings.Contains(out, "omarchy v4.6.3") {
			t.Fatalf("run(%q) stdout = %q, want shikkui version with omarchy v4.6.3", arg, out)
		}
	}

	// Falls back to cwd when SHIKKUI_SHARE_DIR is unset.
	var stdout, stderr bytes.Buffer
	code := run([]string{"version"}, &stdout, &stderr, func(string) string { return "" }, shareDir, "")
	if code != 0 {
		t.Fatalf("run(cwd fallback) code = %d, want 0", code)
	}
	if !strings.Contains(stdout.String(), "omarchy v4.6.3") {
		t.Fatalf("run(cwd fallback) stdout = %q, want omarchy v4.6.3", stdout.String())
	}
}

func TestRunPlannedCommands(t *testing.T) {
	for _, cmd := range []string{"install", "update", "rollback", "uninstall", "doctor", "theme", "setup"} {
		t.Run(cmd, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run([]string{cmd}, &stdout, &stderr, func(string) string { return "" }, "", "")
			if code != 2 {
				t.Fatalf("run(%q) code = %d, want 2", cmd, code)
			}
			if !strings.Contains(stderr.String(), milestonesURL) {
				t.Fatalf("run(%q) stderr = %q, want milestones URL", cmd, stderr.String())
			}
		})
	}
}

func TestRunUnknownCommand(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"bogus"}, &stdout, &stderr, func(string) string { return "" }, "", "")
	if code != 1 {
		t.Fatalf("run(bogus) code = %d, want 1", code)
	}
	if stdout.Len() != 0 {
		t.Fatalf("run(bogus) unexpected stdout: %q", stdout.String())
	}
	if !strings.Contains(stderr.String(), `unknown command "bogus"`) || !strings.Contains(stderr.String(), "Usage:") {
		t.Fatalf("run(bogus) stderr = %q, want error and usage", stderr.String())
	}
}

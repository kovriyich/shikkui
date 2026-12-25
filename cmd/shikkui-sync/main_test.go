package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestSyncRunHelp(t *testing.T) {
	for _, args := range [][]string{nil, {"help"}, {"--help"}, {"-h"}} {
		var stdout, stderr bytes.Buffer
		code := run(args, &stdout, &stderr, func(string) string { return "" }, "", "")
		if code != 0 {
			t.Fatalf("run(%v) code = %d, want 0", args, code)
		}
		for _, want := range []string{"pull", "triage", "verify-security", "comment-pr", "scaffold-port", "parity", "version"} {
			if !strings.Contains(stdout.String(), want) {
				t.Fatalf("help output missing %q:\n%s", want, stdout.String())
			}
		}
	}
}

func TestSyncRunVersion(t *testing.T) {
	for _, arg := range []string{"version", "--version", "-v"} {
		var stdout, stderr bytes.Buffer
		code := run([]string{arg}, &stdout, &stderr, func(string) string { return "" }, "", "")
		if code != 0 {
			t.Fatalf("run(%q) code = %d, want 0", arg, code)
		}
		if !strings.HasPrefix(stdout.String(), "shikkui-sync ") {
			t.Fatalf("run(%q) stdout = %q, want shikkui-sync prefix", arg, stdout.String())
		}
	}
}

func TestSyncRunPlannedSubcommands(t *testing.T) {
	for _, cmd := range []string{"pull", "triage", "verify-security", "comment-pr", "scaffold-port", "parity"} {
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

func TestSyncRunUnknownCommand(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"unknown"}, &stdout, &stderr, func(string) string { return "" }, "", "")
	if code != 1 {
		t.Fatalf("run(unknown) code = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), `unknown command "unknown"`) || !strings.Contains(stderr.String(), "Usage:") {
		t.Fatalf("run(unknown) stderr = %q, want error and usage", stderr.String())
	}
}

// Command shikkui-sync drives CI upstream synchronization and parity tracking against omacom/omarchy.
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/kovriyich/shikkui/internal/state"
	"github.com/kovriyich/shikkui/internal/version"
)

const milestonesURL = "https://github.com/kovriyich/shikkui/milestones"

var plannedSubcommands = map[string]bool{
	"pull":            true,
	"triage":          true,
	"verify-security": true,
	"comment-pr":      true,
	"scaffold-port":   true,
	"parity":          true,
}

func main() {
	cwd, _ := os.Getwd()
	exePath, _ := os.Executable()
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, os.Getenv, cwd, exePath))
}

func run(args []string, stdout, stderr io.Writer, getenv func(string) string, cwd, exePath string) int {
	if len(args) == 0 {
		printUsage(stdout)
		return 0
	}

	cmd := args[0]
	switch cmd {
	case "help", "--help", "-h":
		printUsage(stdout)
		return 0
	case "version", "--version", "-v":
		compat := findOmarchyCompat(getenv, cwd, exePath)
		_, _ = fmt.Fprintln(stdout, version.FormatFor("shikkui-sync", version.Version, version.Commit, version.Date, compat))
		return 0
	}

	if plannedSubcommands[cmd] {
		_, _ = fmt.Fprintf(stderr, "shikkui-sync %s: not implemented yet — track progress at %s\n", cmd, milestonesURL)
		return 2
	}

	_, _ = fmt.Fprintf(stderr, "shikkui-sync: unknown command %q\n\n", cmd)
	printUsage(stderr)
	return 1
}

func printUsage(w io.Writer) {
	_, _ = fmt.Fprint(w, `shikkui-sync — upstream omacom/omarchy sync and parity CI tool

Usage:
  shikkui-sync <command> [arguments]

Commands:
  pull             Fetch upstream Omarchy assets and compile Tier-1 golden themes
  triage           Classify upstream changes into Tier-2 parity and Tier-3 RFC issues
  verify-security  Enforce INSTALLED_THEME_DENIED supply-chain rules on synced themes
  comment-pr       Post machine-readable sync summaries onto pull requests
  scaffold-port    Generate a Draft PR scaffold from a Tier-2 port brief
  parity           Render and verify docs/parity-matrix.md against upstream/parity-matrix.yaml
  version          Print shikkui-sync version information
  help             Show this help message
`)
}

func findOmarchyCompat(getenv func(string) string, cwd, exePath string) string {
	shareDir, err := state.FindShareDir(getenv, cwd, exePath)
	if err != nil {
		return ""
	}
	return version.ReadOmarchyCompat(filepath.Join(shareDir, "upstream", "lock.json"))
}

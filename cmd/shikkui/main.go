// Command shikkui is the CLI entry point for the shikkui macOS desktop environment.
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/kovriyich/shikkui/internal/version"
)

const milestonesURL = "https://github.com/kovriyich/shikkui/milestones"

var plannedCommands = map[string]bool{
	"install":   true,
	"update":    true,
	"rollback":  true,
	"uninstall": true,
	"doctor":    true,
	"theme":     true,
	"setup":     true,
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
		compat := version.FindOmarchyCompat(getenv("SHIKKUI_SHARE_DIR"), cwd, exePath)
		_, _ = fmt.Fprintln(stdout, version.Format(compat))
		return 0
	}

	if plannedCommands[cmd] {
		_, _ = fmt.Fprintf(stderr, "shikkui %s: not implemented yet — track progress at %s\n", cmd, milestonesURL)
		return 2
	}

	_, _ = fmt.Fprintf(stderr, "shikkui: unknown command %q\n\n", cmd)
	printUsage(stderr)
	return 1
}

func printUsage(w io.Writer) {
	_, _ = fmt.Fprint(w, `shikkui — native macOS desktop orchestrator inspired by Omarchy

Usage:
  shikkui <command> [arguments]

Commands:
  install      Install and configure the orchestrated macOS desktop stack
  update       Update shikkui, pinned defaults, and migrations safely
  rollback     Restore a pre-update or pre-install snapshot
  uninstall    Remove shikkui-managed config and restore original macOS defaults
  doctor       Diagnose TCC permissions, Secure Input, fonts, and tool health
  theme        List, preview, install, and atomically switch themes
  setup        Configure WM, status bar, launcher, and keymap profiles
  version      Print shikkui and upstream Omarchy compatibility versions
  help         Show this help message

Roadmap:
  https://github.com/kovriyich/shikkui/milestones
`)
}

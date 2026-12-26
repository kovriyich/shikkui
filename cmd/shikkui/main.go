// Command shikkui is the CLI entry point for the shikkui macOS desktop environment.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/kovriyich/shikkui/internal/router"
	"github.com/kovriyich/shikkui/internal/state"
	"github.com/kovriyich/shikkui/internal/version"
)

var milestonesURL = router.MilestonesURL

func main() {
	cwd, _ := os.Getwd()
	exePath, _ := os.Executable()
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, os.Getenv, cwd, exePath))
}

func run(args []string, stdout, stderr io.Writer, getenv func(string) string, cwd, exePath string) int {
	tree := commandTree()
	res, err := router.Resolve(tree, args)
	if err != nil {
		var unknown *router.UnknownCommandError
		if errors.As(err, &unknown) {
			prefix := "shikkui"
			if len(unknown.Path) > 0 {
				prefix += " " + strings.Join(unknown.Path, " ")
			}
			_, _ = fmt.Fprintf(stderr, "%s: %s\n\n", prefix, unknown)
			router.WriteHelp(stderr, router.Result{Node: unknown.Node, Path: unknown.Path})
			return 1
		}
		_, _ = fmt.Fprintf(stderr, "shikkui: %v\n", err)
		return 1
	}

	if len(args) == 0 || res.Help || (res.Node == tree && len(res.Path) == 0) {
		if res.JSON {
			if err := router.WriteJSON(stdout, res); err != nil {
				_, _ = fmt.Fprintf(stderr, "shikkui: %v\n", err)
				return 1
			}
		} else {
			router.WriteHelp(stdout, res)
		}
		return 0
	}

	if res.Node.Status == router.StatusPlanned {
		label := "shikkui"
		if len(res.Path) > 0 {
			label += " " + strings.Join(res.Path, " ")
		}
		_, _ = fmt.Fprintf(stderr, "%s: not implemented yet — track progress at %s\n", label, milestonesURL)
		return 2
	}

	if res.JSON {
		_, _ = fmt.Fprintln(stderr, "shikkui: --json is only supported with --help")
		return 1
	}

	switch res.Path[0] {
	case "version":
		compat := findOmarchyCompat(getenv, cwd, exePath)
		_, _ = fmt.Fprintln(stdout, version.Format(compat))
		return 0
	case "refresh-config":
		return runRefreshConfig(res.Args, stdout, stderr, getenv, cwd, exePath)
	case "rollback":
		return runRollback(res.Args, stdout, stderr, getenv)
	case "uninstall":
		return runUninstall(res.Args, stdout, stderr, getenv)
	default:
		router.WriteHelp(stdout, res)
		return 0
	}
}

func findOmarchyCompat(getenv func(string) string, cwd, exePath string) string {
	shareDir, err := state.FindShareDir(getenv, cwd, exePath)
	if err != nil {
		return ""
	}
	return version.ReadOmarchyCompat(filepath.Join(shareDir, "upstream", "lock.json"))
}

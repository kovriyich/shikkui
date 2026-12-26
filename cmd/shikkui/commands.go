package main

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/kovriyich/shikkui/internal/drift"
	"github.com/kovriyich/shikkui/internal/snapshot"
	"github.com/kovriyich/shikkui/internal/state"
)

func commandError(stderr io.Writer, command string, err error) int {
	_, _ = fmt.Fprintf(stderr, "shikkui %s: %v\n", command, err)
	return 1
}

func runRefreshConfig(args []string, stdout, stderr io.Writer, getenv func(string) string, cwd, exePath string) int {
	dryRun := false
	var positional []string
	for _, arg := range args {
		switch arg {
		case "--dry-run":
			dryRun = true
		default:
			if strings.HasPrefix(arg, "-") {
				return commandError(stderr, "refresh-config", fmt.Errorf("unknown flag %q", arg))
			}
			positional = append(positional, arg)
		}
	}
	if len(positional) != 1 {
		return commandError(stderr, "refresh-config", fmt.Errorf("expected exactly one <path>, got %d", len(positional)))
	}
	paths, err := state.Resolve(getenv, cwd, exePath)
	if err != nil {
		return commandError(stderr, "refresh-config", err)
	}
	resolved, err := drift.ResolveConfigPath(paths, positional[0])
	if err != nil {
		return commandError(stderr, "refresh-config", err)
	}
	store := drift.New(paths)
	manifest, err := snapshot.LoadManifest(paths)
	if err != nil {
		return commandError(stderr, "refresh-config", err)
	}
	matched := false
	templateRel := ""
	for _, entry := range manifest.Files {
		canonical, err := state.ResolvePath(entry.Path)
		if err != nil {
			continue
		}
		if canonical != resolved {
			continue
		}
		matched = true
		templateRel = entry.TemplateRel
		break
	}
	if !matched {
		return commandError(stderr, "refresh-config", fmt.Errorf("path %q is not a registered managed config entry", resolved))
	}
	if templateRel == "" {
		db, err := store.Load()
		if err != nil {
			return commandError(stderr, "refresh-config", err)
		}
		if record, ok := db.Files[resolved]; ok && record.TemplateRel != "" {
			templateRel = record.TemplateRel
		}
	}
	if templateRel == "" {
		return commandError(stderr, "refresh-config", fmt.Errorf("path %q has no registered template_rel", resolved))
	}
	result, err := store.RefreshConfig(resolved, templateRel, dryRun)
	if err != nil {
		return commandError(stderr, "refresh-config", err)
	}
	_, _ = fmt.Fprintf(stdout, "%s: %s\n", result.Path, result.Status)
	if result.Diff != "" {
		_, _ = fmt.Fprint(stdout, result.Diff)
	}
	if result.BackupPath != "" {
		_, _ = fmt.Fprintf(stdout, "backup: %s\n", result.BackupPath)
	}
	return 0
}

func runRollback(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	list := false
	var positional []string
	for _, arg := range args {
		switch arg {
		case "--list":
			list = true
		default:
			if strings.HasPrefix(arg, "-") {
				return commandError(stderr, "rollback", fmt.Errorf("unknown flag %q", arg))
			}
			positional = append(positional, arg)
		}
	}
	if len(positional) > 1 {
		return commandError(stderr, "rollback", fmt.Errorf("expected at most one <id>, got %d", len(positional)))
	}
	paths, err := state.ResolveUser(getenv)
	if err != nil {
		return commandError(stderr, "rollback", err)
	}
	manager := snapshot.New(paths)
	if list {
		if len(positional) > 0 {
			return commandError(stderr, "rollback", fmt.Errorf("--list does not accept an id"))
		}
		snapshots, err := manager.ListSnapshots()
		if err != nil {
			return commandError(stderr, "rollback", err)
		}
		for i := len(snapshots) - 1; i >= 0; i-- {
			snap := snapshots[i]
			_, _ = fmt.Fprintf(stdout, "%s\t%s\t%s\n", snap.ID, snap.Kind, snap.CreatedAt.UTC().Format(time.RFC3339))
		}
		return 0
	}
	id := ""
	if len(positional) == 1 {
		id = positional[0]
	}
	target, err := manager.Rollback(id)
	if err != nil {
		return commandError(stderr, "rollback", err)
	}
	_, _ = fmt.Fprintf(stdout, "rolled back to %s\n", target.ID)
	return 0
}

func runUninstall(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	restore := false
	for _, arg := range args {
		switch arg {
		case "--restore":
			restore = true
		default:
			if strings.HasPrefix(arg, "-") {
				return commandError(stderr, "uninstall", fmt.Errorf("unknown flag %q", arg))
			}
			return commandError(stderr, "uninstall", fmt.Errorf("unexpected argument %q", arg))
		}
	}
	paths, err := state.ResolveUser(getenv)
	if err != nil {
		return commandError(stderr, "uninstall", err)
	}
	manager := snapshot.New(paths)
	if err := manager.Uninstall(restore); err != nil {
		return commandError(stderr, "uninstall", err)
	}
	if restore {
		_, _ = fmt.Fprintln(stdout, "restored pre-install state and removed shikkui state")
	} else {
		_, _ = fmt.Fprintln(stdout, "removed shikkui managed state")
	}
	return 0
}

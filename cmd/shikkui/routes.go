package main

import "github.com/kovriyich/shikkui/internal/router"

func commandTree() *router.Node {
	return &router.Node{
		Name:    "shikkui",
		Summary: "native macOS desktop orchestrator inspired by Omarchy",
		Usage:   "shikkui <command> [arguments]",
		Status:  router.StatusImplemented,
		Children: []*router.Node{
			{
				Name:    "help",
				Summary: "Show help for shikkui or a command",
				Usage:   "shikkui help [command...]",
				Status:  router.StatusImplemented,
			},
			{
				Name:    "version",
				Summary: "Print shikkui and upstream Omarchy compatibility versions",
				Usage:   "shikkui version",
				Status:  router.StatusImplemented,
				Aliases: []string{"--version", "-v"},
			},
			planned("install",
				"Install and configure the orchestrated macOS desktop stack",
				"shikkui install"),
			planned("update",
				"Update shikkui, pinned defaults, and migrations safely",
				"shikkui update"),
			implemented("rollback",
				"Restore a pre-update or pre-install snapshot",
				"shikkui rollback [id] [--list]"),
			implemented("uninstall",
				"Remove shikkui-managed config and restore original macOS defaults",
				"shikkui uninstall [--restore]"),
			planned("doctor",
				"Diagnose TCC permissions, Secure Input, fonts, and tool health",
				"shikkui doctor"),
			implemented("refresh-config",
				"Re-render managed configs from current settings and defaults",
				"shikkui refresh-config <path> [--dry-run]"),
			planned("menu",
				"Open the hierarchical Omarchy-style menu",
				"shikkui menu"),
			planned("setup",
				"Configure WM, status bar, launcher, and keymap profiles",
				"shikkui setup <command> [arguments]",
				planned("wm",
					"Configure or switch the active window manager adapter",
					"shikkui setup wm <name>"),
				planned("bar",
					"Configure or switch the active status bar adapter",
					"shikkui setup bar <name>"),
				planned("launcher",
					"Configure or switch the active launcher adapter",
					"shikkui setup launcher <name>"),
				planned("keymap",
					"Configure or switch the active keymap adapter",
					"shikkui setup keymap <name>"),
				plannedFor("v1.0.0", "permissions",
					"Grant and verify required macOS TCC permissions",
					"shikkui setup permissions"),
			),
			planned("theme",
				"List, preview, install, and atomically switch themes",
				"shikkui theme <command> [arguments]",
				planned("list",
					"List available and installed themes",
					"shikkui theme list"),
				planned("set",
					"Atomically switch to a theme by name",
					"shikkui theme set <name>"),
				planned("current",
					"Print the active theme",
					"shikkui theme current"),
				planned("install",
					"Validate and install a theme from a path",
					"shikkui theme install <path>"),
				planned("remove",
					"Remove an installed theme",
					"shikkui theme remove <name>"),
			),
			plannedFor("v0.5.0", "webapp",
				"Create, list, and remove native web app bundles",
				"shikkui webapp <command> [arguments]",
				plannedFor("v0.5.0", "create",
					"Create a native web app bundle",
					"shikkui webapp create <name> <url>"),
				plannedFor("v0.5.0", "list",
					"List installed web apps",
					"shikkui webapp list"),
				plannedFor("v0.5.0", "remove",
					"Remove a web app bundle",
					"shikkui webapp remove <name>"),
			),
		},
	}
}

func implemented(name, summary, usage string, children ...*router.Node) *router.Node {
	return &router.Node{
		Name:     name,
		Summary:  summary,
		Usage:    usage,
		Status:   router.StatusImplemented,
		Children: children,
	}
}

func planned(name, summary, usage string, children ...*router.Node) *router.Node {
	return plannedFor("v0.1.0", name, summary, usage, children...)
}

func plannedFor(milestone, name, summary, usage string, children ...*router.Node) *router.Node {
	return &router.Node{
		Name:      name,
		Summary:   summary,
		Usage:     usage,
		Status:    router.StatusPlanned,
		Milestone: milestone,
		Children:  children,
	}
}

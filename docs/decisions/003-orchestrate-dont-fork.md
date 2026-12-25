# ADR 003: Orchestrate, Don't Fork

- **Status:** Accepted
- **Date:** 2026-12-25

## Context

Native macOS desktop projects repeatedly stall when a small maintainer team forks a window manager, builds a custom status bar from scratch, or bundles private Apple framework hacks in-repo. `wicksipedia/omacchiato` collapsed under monolithic fork weight and a breaking WM migration, after which its author extracted his bar widgets into `stablebox/stablebar-packages`. On macOS 27.3+, Apple's tightening of private SkyLight/CGS APIs (such as `SLSBridged*Operation`) proves any single WM or private-API tool can break overnight.

In addition, several best-in-class macOS tools are copyleft: `OmniWM` (`GPL-2.0`), `Vicinae` / `SketchyBar` / `JankyBorders` / `macshot` (`GPL-3.0`), and `Kanata` (`LGPL-3.0`), whereas `shikkui` is MIT-licensed.

## Decision

1. **Orchestrate external upstream tools across strict Go adapter interfaces** (`WM`, `Bar`, `Launcher`, `ThemeTarget`, `Keymap`, `Voice` in `internal/adapters/interfaces.go`). Never fork or vendor WMs, bars, launchers, or terminals.
2. **Contribute reusable UI upstream:** publish bar widgets to `stablebar-packages` and keep the TypeScript menu extension in an isolated sub-package (`extensions/vicinae-shikkui-menu/`).
3. **Preserve clean MIT/GPL process boundaries:** communicate with GPL/LGPL tools exclusively via Homebrew installation, CLI/IPC calls, and declarative config files. Never copy copyleft source code into Go or Swift files; enforce via `go-licenses` in CI.

## Consequences

Swapping a broken WM or bar on a new macOS release is a single command (`shikkui setup wm aerospace`), maintenance effort stays bounded across macOS 15/26/27, and `shikkui` remains cleanly MIT-licensed.

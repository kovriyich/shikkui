# shikkui

An opinionated, keyboard-first macOS desktop environment compatible with [Omarchy](https://github.com/omacom/omarchy) v4.6+ themes, menus, and workflows — running natively on macOS with System Integrity Protection enabled and no Linux VM.

Built for developers who stay on macOS for corporate MDM, Xcode, battery life, or native apps. If you want actual Arch Linux on a Mac, use [omacom/try-omarchy](https://github.com/omacom/try-omarchy) or read Omarchy's [Mac support manual](https://github.com/omacom/omarchy/blob/quattro/manual/05-mac-support.md) instead.

Independent open-source project; not affiliated with or endorsed by Omarchy or the Omacom Foundation.

## Requirements

- macOS 15 (Sequoia) or macOS 26+ (Tahoe) on Apple Silicon (Intel supported via AeroSpace + SketchyBar fallback)
- Homebrew
- System Integrity Protection (SIP) enabled

## Install

```sh
brew install kovriyich/tap/shikkui
shikkui install
```

`shikkui install` snapshots your touched `defaults` domains, Homebrew baseline, and existing dotfiles before changing anything. In v0.1, `shikkui` ships as a plain Homebrew Formula with zero custom TCC binaries — every macOS Privacy grant belongs to upstream notarized apps, so upgrades never wipe your permissions.

Update, roll back, or revert completely anytime:

```sh
shikkui update
shikkui rollback
shikkui uninstall --restore
```

## What it orchestrates

`shikkui` does not fork window managers, status bars, or terminals. It is a Go CLI and adapter layer that configures, themes, and updates existing open-source macOS tools against `omacom/omarchy` `v4.6.3` contracts:

- **Window management:** OmniWM (macOS 26+ Apple Silicon, dwindle + scrolling + native borders), Rift (macOS 14–27, dwindle + floating + scrolling + per-display workspaces 1–10), or AeroSpace (public Accessibility APIs only). Switch backends anytime with `shikkui setup wm <name>`.
- **Status bar & HUD:** StableBar (native Swift, atomic JSON theming) + Hidden Bar, with a SketchyBar + SbarLua fallback.
- **Menu, launcher & clipboard:** Vicinae rendering upstream `omarchy-menu.jsonc` + `vicinae dmenu`, with a Ghostty + `fzf` fallback.
- **Terminal & Quake AI console:** Ghostty (`Super+\`` drop-down console, native `SIGUSR2` reload) + Neovim, tmux, Starship, `btop`, `lazygit`, `yazi`.
- **Super key without breaking `Cmd+C/V`:** Non-root `Right-Cmd` via `skhd.zig` by default (safe on corporate MDM and European `Option` layouts), or optional `CapsLock` -> `Ctrl+Alt+Cmd` (`Shift` stays free for `Super+Shift+*`) via Kanata or Karabiner-Elements.
- **Themes:** All 24 official Omarchy `colors.toml` themes + community Git themes (filtered through upstream's `INSTALLED_THEME_DENIED` rules), live-applied across terminal, editor, bar, borders, launcher, Chrome/Brave, wallpaper, and macOS Light/Dark mode.
- **Local AI & voice:** `mise`, Ollama / MLX (`mlx-lm`, `mlx-audio`), Handy dictation, and an optional Omavoice pipeline.

## Honest macOS boundaries

With SIP enabled, macOS does not allow replacing `LoginWindow`, drawing custom hardware cursors, stripping or replacing arbitrary app titlebars, applying backdrop blur or opacity to arbitrary windows, or mutating native Spaces on macOS 27.3+. `shikkui` runs virtual workspaces on a single Space per display and leaves SIP-only hacks out of scope. Every subsystem boundary is tracked in [docs/parity-matrix.md](docs/parity-matrix.md).

## Roadmap

The live roadmap lives in [GitHub Milestones](https://github.com/kovriyich/shikkui/milestones):

- `v0.1.0` — Core CLI, snapshot/drift/rollback, 24-theme engine, AeroSpace + StableBar + Vicinae + Ghostty Quake + `skhd.zig`, `doctor`, `update`, and Tier-1 upstream sync.
- `v0.5.0` — OmniWM & Rift adapters, `CapsLock` Super profile, WebApps `.app` bundles, local AI/voice, capture stack, SketchyBar/fzf fallbacks, and Tier-2 triage.
- `v1.0.0` — Migrations engine, optional signed `ShikkuiHelpers.app` Cask, interactive TCC wizard, multi-monitor/non-US keyboard QA, and GA release.
- `v1.1.0` — First post-GA upstream Omarchy baseline bump and deferred sync queue.

## Documentation

- [Parity matrix vs. omacom/omarchy v4.6.3](docs/parity-matrix.md)
- [Versioning & release channels](docs/versioning.md)
- [Architecture Decision Records](docs/decisions/001-formula-over-cask.md) ([001 Formula over Cask](docs/decisions/001-formula-over-cask.md), [002 Zero TCC binaries in v0.1](docs/decisions/002-zero-tcc-v01.md), [003 Orchestrate, don't fork](docs/decisions/003-orchestrate-dont-fork.md), [004 Baseline v4.6.3 & Milestones](docs/decisions/004-baseline-v463-and-milestones.md))
- [Contributing & AI policy](CONTRIBUTING.md)
- [Agent & session guide](AGENTS.md)
- [Third-party licenses & notices](THIRD_PARTY_NOTICES.md)

## License

`shikkui` is released under the [MIT License](LICENSE). External tools installed via Homebrew keep their own licenses; see [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

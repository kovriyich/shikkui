# Updates, Safety & Staying in Sync with Omarchy

Most macOS ports of Omarchy start with enthusiasm and stall a few months later. Hardcoding four themes and a pile of dotfiles works for a weekend, until `omacom/omarchy` lands a thousand pull requests and keeping up by hand turns into a second job.

`shikkui` is built around keeping pace with Omarchy automatically while keeping your Mac safe.

## Speaking Omarchy's own formats

Instead of inventing incompatible config formats, `shikkui` reads Omarchy's portable files directly: `colors.toml`, `shell.toml`, portable `.tpl` templates, `omarchy-menu.jsonc`, and the `papercraft`/`arcade` SVG icon sets.

When you install a community theme from Git, `shikkui` applies upstream Omarchy's exact `INSTALLED_THEME_DENIED` rule: colors, palettes, and previews come through; symlinks and files that can execute code (`*.lua`, terminal configs, `vscode.json`) are stripped and regenerated from trusted templates on your machine. A theme changes how your desktop looks, never what it runs.

## Filtering out the Linux noise

Across real `omacom/omarchy` releases, 70–80% of file changes and up to 95% of patch-release migrations are Linux-only hardware quirks — laptop Wi-Fi power save, kernel sleep hooks, Snapdragon device trees, `pacman`, and `systemd`. macOS already handles all of that natively.

Our automated sync pipeline tracks a pinned Omarchy baseline (`upstream/lock.json`), drops the Linux-only churn automatically, opens clean PRs for new themes and templates, and groups real cross-platform UX changes into a handful of focused porting issues instead of spamming the tracker.

## Safe updates that respect your dotfiles

`shikkui` separates defaults from your personal configuration:

- Package defaults live inside Homebrew's prefix and update cleanly with `shikkui update`.
- Your personal overrides, custom themes, menu extensions, and hooks live in `~/.config/shikkui/`. **`shikkui update` never silently overwrites a file you edited.** It tracks hashes of what it shipped versus what is on disk; if you customized a file, it leaves yours alone and lets you inspect a diff before choosing whether to refresh it.
- Runtime state, snapshots, and migration markers live in `~/.local/state/shikkui/`, cleanly out of your dotfiles repository.

Before every update, `shikkui` snapshots your current `defaults` domains, active theme, and managed configs. Before upgrading external Homebrew apps like OmniWM, StableBar, or Vicinae, it checks them against tested versions in `compat-matrix.json` and holds back any external release known to break an adapter rather than breaking your desktop mid-workday.

A quiet background check looks for new `shikkui` releases twice a day and lights up an indicator in the bar when one is ready. Nothing installs behind your back.

## One-command rollback and clean removal

If an update ever feels wrong, step back immediately:

```sh
shikkui rollback
```

And if you decide `shikkui` isn't for you, take it all off cleanly:

```sh
shikkui uninstall --restore
```

That unloads `shikkui`'s agents, removes generated Web Apps and managed blocks, and restores your original `defaults` and dotfiles from the pre-install snapshot.

Next: [Roadmap & Versioning](05-roadmap-and-versioning.md).

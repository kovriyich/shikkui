# Roadmap & Versioning

## Where `shikkui` is right now

`shikkui` is in active `0.x` development. Upstream `omacom/omarchy` is our compatibility baseline, not a cap on what `shikkui` can become: milestones combine Omarchy parity with `shikkui`'s own personality (starting with its signature default theme) and original macOS-native ideas. Rather than chasing every weekly upstream commit while the core is still being built, the target Omarchy baseline is pinned in `upstream/lock.json` through `v1.0.0`, and newer upstream releases are triaged cleanly into `v1.1.0` so goalposts never drift mid-milestone.

The live roadmap lives in [GitHub Milestones](https://github.com/kovriyich/shikkui/milestones) — there is no separate roadmap document to go stale:

- **`v0.1.0` — Core MVP:** CLI router, 3-tier layout, pre-flight snapshot, SHA-256 drift detection, rollback and `uninstall --restore`, theme compiler (shipping `shikkui`'s own default theme alongside synced Omarchy themes), AeroSpace + JankyBorders, StableBar, Vicinae (`omarchy-menu.jsonc`), Ghostty Quake console, non-root `Right-Cmd` Super profile, `doctor`, `update`, and Tier-1 upstream theme sync.
- **`v0.5.0` — Full Workflow Parity:** OmniWM and Rift adapters (dwindle, floating, scrolling), `CapsLock` Super profile, native WebApp `.app` bundles with themed icons, local AI (Ollama/MLX) and voice (Handy/Omavoice), capture stack, SketchyBar and `fzf` fallbacks, and Tier-2 triage automation.
- **`v1.0.0` — GA & Polish:** Idempotent migrations engine, optional Developer ID-signed `ShikkuiHelpers.app` Cask (CoreWLAN Wi-Fi and video wallpapers), interactive macOS Privacy onboarding, multi-monitor/notch/non-US keyboard certification, and GA release.
- **`v1.1.0` — Post-GA Baseline Bump & Beyond:** Pulls in the deferred upstream `omacom/omarchy` parity queue alongside original `shikkui` features and macOS-native improvements once `v1.0.0` is solid.

## Versioning

`shikkui` follows [Semantic Versioning](https://semver.org/) and keeps its own version number independent of `omacom/omarchy`.

Mirroring upstream as `vX.Y.Z-mac.2` looks neat until a macOS point release forces a breaking adapter change while Omarchy hasn't moved at all — or until Omarchy ships a Linux-only Wi-Fi patch that changes nothing on macOS. Instead, `shikkui` versions its own CLI and config contract, and records the Omarchy release it targets in `upstream/lock.json`.

Run `shikkui version` and you see both on one line:

```text
shikkui v0.1.0 (commit abc1234, built 2026-12-25, omarchy <pinned-baseline>)
```

### Pre-1.0 (`0.Y.Z`) vs. post-1.0 (`X.Y.Z`)

Before `v1.0.0`:

- **Minor (`0.Y.0`)** marks a milestone jump (`v0.1.0`, `v0.5.0`) and may adjust adapter configs or flags (with a snapshot and migration where practical).
- **Patch (`0.Y.Z`)** ships bug fixes, compatibility matrix updates, and zero-touch theme or template syncs.

Once `v1.0.0` ships:

- **Major (`X.0.0`)** — breaking config/adapter contracts or a major upstream architectural leap.
- **Minor (`X.Y.0`)** — new adapters, original `shikkui` features, new Omarchy feature-release parity (`v1.1.0` and beyond), and backwards-compatible commands.
- **Patch (`X.Y.Z`)** — bug fixes, macOS compatibility fixes, and zero-touch theme or template syncs.

### Prereleases and channels

Release candidates are tagged `vX.Y.Z-rc.N` (for example, `v0.5.0-rc.1`) so early testers can validate macOS betas and upstream Omarchy `-rc` releases before they reach everyone else.

- **Stable (default):** tagged releases via `brew install kovriyich/tap/shikkui`.
- **RC:** opt-in prerelease tags from GitHub Releases.
- **Edge:** `brew install --HEAD kovriyich/tap/shikkui`, built directly from `main`.

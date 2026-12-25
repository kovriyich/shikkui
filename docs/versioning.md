# Versioning

`shikkui` uses standard [Semantic Versioning](https://semver.org/), and it keeps its own version number independent of `omacom/omarchy`.

## Why shikkui doesn't mirror Omarchy's version

Mirroring upstream as `v4.6.3-mac.2` looks neat until a macOS point release breaks a window manager adapter and you need a breaking `shikkui` release while upstream hasn't moved at all. Or until upstream ships a Linux-only Wi-Fi patch (`v4.6.3`) that requires zero macOS changes.

Instead, `shikkui` versions its own CLI, adapters, and config contract directly, and tracks which upstream Omarchy release it targets inside `upstream/lock.json`.

Run `shikkui version` and you see both on one line:

```text
shikkui v0.1.0 (commit abc1234, built 2026-12-25, omarchy v4.6.3)
```

## Pre-1.0 vs. post-1.0

Before `v1.0.0`, `shikkui` follows `0.Y.Z`:

- **Minor (`0.Y.0`)** marks a milestone jump (`v0.1.0` core MVP, `v0.5.0` full workflow parity) and may change internal adapter configs or command flags (with a snapshot and migration where practical).
- **Patch (`0.Y.Z`)** ships bug fixes, compatibility matrix bumps, and Tier-1 theme/template syncs without breaking existing setups.

Once `v1.0.0` ships, `X.Y.Z` carries strict SemVer guarantees:

- **Major (`X.0.0`)** — breaking config/adapter contracts or a major upstream architectural leap (such as a future Omarchy v5).
- **Minor (`X.Y.0`)** — new adapters, new Omarchy feature-release parity (`v1.1.0` bumps the baseline past `v4.6.3`), and backwards-compatible commands.
- **Patch (`X.Y.Z`)** — bug fixes, macOS compatibility fixes, and zero-touch theme or template syncs.

## Prereleases and channels

Release candidates are tagged `vX.Y.Z-rc.N` (for example, `v0.5.0-rc.1`) to validate macOS beta point releases and upstream Omarchy `-rc` builds before they hit everyone else.

- **Stable (default):** tagged releases installed via `brew install kovriyich/tap/shikkui`.
- **RC:** opt-in prerelease tags published on GitHub Releases for testing macOS point-release shifts early.
- **Edge:** `brew install --HEAD kovriyich/tap/shikkui`, built straight from `main`.

## Checking compatibility

`shikkui` also ships `default/compat-matrix.json` pinning tested version ranges of external Homebrew apps (`OmniWM`, `Rift`, `AeroSpace`, `StableBar`, `Vicinae`, `Ghostty`, `Hidden Bar`, `Handy`, `skhd.zig`). During `shikkui update`, any external app with a known breaking change is held back with a clear warning rather than silently breaking your desktop.

Switching channels or rolling back to a previous pre-update snapshot is always one command: `shikkui rollback`.

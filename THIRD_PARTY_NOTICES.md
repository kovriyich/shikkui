# Third-Party Notices and License Boundaries

`shikkui` (its Go CLI, templates, sync tooling, optional Swift micro-helpers in `native-helpers/`, and documentation) is licensed under the **MIT License**.

## 1. Upstream MIT Data and Credited Prior Art

This repository syncs declarative data and adapts specifications from MIT-licensed projects:

- **omacom/omarchy** (MIT) — `themes/*/colors.toml`, `shell.toml`, portable `default/themed/*.tpl` templates, `omarchy-menu.jsonc` schema, `papercraft`/`arcade` SVG icon templates, Chromium extensions, and CLI conventions. `shikkui` is an independent project and is not affiliated with or endorsed by Omarchy or the Omacom Foundation.
- **omacom/omarchy-themes-{backgrounds,intros,loops}** (MIT) — pinned by SHA in `upstream/lock.json` and fetched on demand.
- **Credited macOS prior art (MIT):** design lessons from `paulsp94/omacosy`, `dividendsolo/omarchy4mac`, `dough654/omachy`, and `InsaneArts/scene`.

## 2. External Tools Orchestrated via Homebrew (Not Linked or Bundled)

`shikkui` does not link against, vendor, or bundle third-party window managers, status bars, launchers, or desktop utilities inside its binaries or release archives. Users install these tools directly from their own upstream Homebrew formulas and casks. `shikkui` communicates with them strictly across process boundaries (CLI calls, IPC, and configuration files — mere aggregation under GPLv3 Section 5).

### Permissive (MIT / Apache-2.0 / Unlicense)
- `AeroSpace`, `aerospace-scratchpad`, `StableBar`, `Defi`, `Paneru`, `Ghostty`, `Hidden Bar` (`consolelabs/hidden`), `Capso`, `Maccy`, `skhd.zig`, `Handy`, `argmaxinc/argmax-oss-swift` (WhisperKit), `ml-explore/mlx-lm`, `Neywa-Labs/mlx-audio`, `ollama`, `llama.cpp`, `whisper.cpp`, `Colima`, `mise`, `volumeHUD`, `alerter`, `terminaltexteffects`, `aether.nvim`, `Auren` — **MIT**
- `Rift`, `apple/container` — **Apache-2.0**
- `Karabiner-Elements` — **Unlicense**

### Copyleft (External Process / Homebrew Boundary Only)
- `OmniWM`, `batt` — **GPL-2.0**
- `Vicinae`, `SketchyBar`, `SbarLua`, `JankyBorders`, `macshot`, `FlashSpace`, `VoiceInk` — **GPL-3.0**
- `Kanata` — **LGPL-3.0**

Contributors must **never** copy source code from GPL-2.0, GPL-3.0, or LGPL-3.0 repositories into `cmd/`, `internal/`, or `native-helpers/`. CI enforces permissive Go dependencies via `go-licenses`.

## 3. Isolated Vicinae Extension Sub-Package

When added, `extensions/vicinae-shikkui-menu/` is maintained as an independent sub-package with its own `package.json` and `LICENSE` matching `@vicinae/api` licensing requirements. It communicates with the MIT Go core exclusively by reading `~/.local/state/shikkui/current/menu-merged.json` and spawning `shikkui` as a subprocess.

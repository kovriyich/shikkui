#!/usr/bin/env bash
set -euo pipefail

REPO="kovriyich/shikkui"
DRY_RUN=false

usage() {
  cat <<'EOF'
Usage: scripts/seed-github.sh [--repo owner/repo] [--dry-run]

Idempotently seeds labels, release milestones (v0.1.0, v0.5.0, v1.0.0, v1.1.0),
and the 22 initial roadmap issues for shikkui.
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --repo)
      [[ $# -ge 2 ]] || { echo "error: --repo requires an argument" >&2; exit 2; }
      REPO="$2"
      shift 2
      ;;
    --dry-run)
      DRY_RUN=true
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "error: unknown flag: $1" >&2
      usage >&2
      exit 2
      ;;
  esac
done

EXISTING_LABELS=""
EXISTING_MILESTONES=""
EXISTING_ISSUES=""

if command -v gh >/dev/null 2>&1 && gh auth status >/dev/null 2>&1; then
  if gh repo view "$REPO" >/dev/null 2>&1; then
    EXISTING_LABELS="$(gh label list --repo "$REPO" --limit 200 --json name --jq '.[].name')"
    EXISTING_MILESTONES="$(gh api "repos/${REPO}/milestones?state=all&per_page=100" --jq '.[].title')"
    EXISTING_ISSUES="$(gh issue list --repo "$REPO" --state all --limit 500 --json title --jq '.[].title')"
  elif [[ "$DRY_RUN" != "true" ]]; then
    echo "error: repository '${REPO}' not found or inaccessible via gh CLI" >&2
    exit 1
  fi
elif [[ "$DRY_RUN" != "true" ]]; then
  echo "error: gh CLI must be installed and authenticated (run: gh auth login)" >&2
  exit 1
fi

has_line() {
  local haystack="$1"
  local needle="$2"
  [[ -n "$haystack" ]] && printf '%s\n' "$haystack" | grep -Fxq -- "$needle"
}

ensure_label() {
  local name="$1"
  local color="$2"
  local desc="$3"
  if has_line "$EXISTING_LABELS" "$name"; then
    printf 'skip label: %s\n' "$name"
    return 0
  fi
  if [[ "$DRY_RUN" == "true" ]]; then
    printf '[dry-run] create label: %s (#%s) - %s\n' "$name" "$color" "$desc"
  else
    gh label create "$name" --repo "$REPO" --color "$color" --description "$desc"
    printf 'created label: %s\n' "$name"
  fi
}

ensure_milestone() {
  local title="$1"
  local desc="$2"
  if has_line "$EXISTING_MILESTONES" "$title"; then
    printf 'skip milestone: %s\n' "$title"
    return 0
  fi
  if [[ "$DRY_RUN" == "true" ]]; then
    printf '[dry-run] create milestone: %s - %s\n' "$title" "$desc"
  else
    gh api "repos/${REPO}/milestones" \
      --method POST \
      -f "title=${title}" \
      -f "description=${desc}" >/dev/null
    printf 'created milestone: %s\n' "$title"
  fi
}

ensure_issue() {
  local milestone="$1"
  local labels="$2"
  local title="$3"
  local body="$4"
  if has_line "$EXISTING_ISSUES" "$title"; then
    printf 'skip issue: %s\n' "$title"
    return 0
  fi
  if [[ "$DRY_RUN" == "true" ]]; then
    printf '[dry-run] create issue [%s] (%s): %s\n' "$milestone" "$labels" "$title"
  else
    gh issue create \
      --repo "$REPO" \
      --title "$title" \
      --milestone "$milestone" \
      --label "$labels" \
      --body "$body" >/dev/null
    printf 'created issue [%s]: %s\n' "$milestone" "$title"
  fi
}

# --- 1. Labels (22) ---
ensure_label "bug"              "d73a4a" "Verified bug in shikkui"
ensure_label "enhancement"      "a2eeef" "Focused feature request with real-world impact"
ensure_label "adapter-proposal" "5319e7" "Proposal for a new macOS tool adapter"
ensure_label "upstream-sync"    "0e8a16" "Upstream omacom/omarchy tracking and sync"
ensure_label "tier-1-auto"      "1d76db" "Zero-touch upstream asset sync PR"
ensure_label "tier-2-port"      "fbca04" "Upstream feature port tracked via port-brief.json"
ensure_label "rfc"              "c5def5" "Architecture RFC or major upstream transition"
ensure_label "roadmap"          "0052cc" "Planned milestone work item"
ensure_label "invalid-report"   "e4e669" "Missing valid title prefix or required report fields"
ensure_label "needs-info"       "d876e3" "Waiting on author diagnostics or reproduction steps"
ensure_label "closing-soon"     "b60205" "Will close automatically as not_planned in 24h"
ensure_label "on-roadmap"       "cfd3d7" "Duplicate of work already tracked in open Milestones"
ensure_label "non-goal"         "cfd3d7" "Outside SIP-on macOS boundaries"
ensure_label "in-progress"      "006b75" "Work currently underway"
ensure_label "pinned"           "ededed" "Exempt from automated stale cleanup"
ensure_label "adapter:wm"       "bfdadc" "Window manager adapter"
ensure_label "adapter:bar"      "bfdadc" "Status bar and HUD adapter"
ensure_label "adapter:launcher" "bfdadc" "Launcher and menu adapter"
ensure_label "adapter:theme"    "bfdadc" "Theme compiler and retint target adapter"
ensure_label "adapter:keymap"   "bfdadc" "Super key and hotkey profile adapter"
ensure_label "adapter:voice"    "bfdadc" "Local AI and voice adapter"
ensure_label "adapter:cli"      "bfdadc" "CLI, shell stack, and utilities adapter"

# --- 2. Milestones (4) ---
ensure_milestone "v0.1.0" "Core MVP: zero-TCC Homebrew Formula, 24 Omarchy themes, AeroSpace + StableBar + Vicinae, safe snapshot/rollback/uninstall, Tier-1 sync."
ensure_milestone "v0.5.0" "Full Workflow Parity against the pinned Omarchy baseline: OmniWM + Rift, CapsLock 3-mod Super, WebApps, Local AI + Omavoice, fallbacks, Tier-2 sync."
ensure_milestone "v1.0.0" "GA & Polish: migrations engine, optional signed ShikkuiHelpers.app + notarized Cask, TCC wizard, multi-monitor/non-US QA, public launch."
ensure_milestone "v1.1.0" "First Post-GA Omarchy Baseline Bump & Deferred Sync Queue (post-baseline upstream releases)."

# --- 3. Roadmap Issues (22 total: 9 in v0.1.0, 8 in v0.5.0, 5 in v1.0.0) ---

# v0.1.0 (9 issues)
ensure_issue "v0.1.0" "roadmap,enhancement,adapter:cli" \
  "(feat-req) Implement CLI router and 3-tier XDG layout" \
  "## Goal
Build the longest-prefix \`shikkui\` CLI router and 3-tier path resolver (\`pkgshare\` defaults, \`~/.config/shikkui\` user overrides, \`~/.local/state/shikkui\` runtime state).

## Scope
- \`cmd/shikkui/\`, \`internal/router/\`, \`internal/state/\`

## Depends on
- None (foundational)

## Definition of Done
- \`shikkui <group> <cmd>\` resolves cleanly with \`--help\` and \`--help --json\`.
- Path resolver strictly forbids writing managed state under \`~/Documents\`, \`~/Desktop\`, or \`~/Downloads\`.
- Unit tests cover prefix matching, XDG env overrides, and Homebrew \`pkgshare\` discovery.

## References
- \`AGENTS.md\`, \`manual/03-macos-boundaries.md\`"

ensure_issue "v0.1.0" "roadmap,enhancement,adapter:cli" \
  "(feat-req) Implement pre-flight snapshot, 3-way SHA-256 drift, rollback, and uninstall --restore" \
  "## Goal
Guarantee zero silent clobbering and 100% reversible installation on real Macs.

## Scope
- \`internal/snapshot/\`, \`internal/drift/\`, \`tests/integration/\`

## Depends on
- \`(feat-req) Implement CLI router and 3-tier XDG layout\`

## Definition of Done
- \`shikkui install\` captures \`defaults export\`, \`baseline.Brewfile\`, touched dotfiles, and managed manifest before mutating the host.
- 3-way SHA-256 drift (\`shipped\` vs \`applied\` vs \`disk\`) protects user edits and powers \`shikkui refresh-config <path>\` with diff + \`.bak.<epoch>\`.
- \`shikkui rollback [id]\` and \`shikkui uninstall --restore\` pass sandboxed integration tests on \`macos-15\` and \`macos-26\` with zero leftover files.

## References
- \`AGENTS.md\`, \`docs/parity-matrix.md\`"

ensure_issue "v0.1.0" "roadmap,upstream-sync,adapter:theme" \
  "(parity) Implement 24-theme colors.toml compiler, INSTALLED_THEME_DENIED filter, and live retint targets" \
  "## Goal
Compile all official Omarchy \`colors.toml\` + \`shell.toml\` themes from the pinned baseline and live-retheme core macOS apps without restarts.

## Scope
- \`internal/adapters/theme/\`, \`default/themes/\`, \`default/themes-shikkui/shikkui/\`, \`default/themed/\`, \`default/themed-macos/\`

## Depends on
- \`(feat-req) Implement CLI router and 3-tier XDG layout\`

## Definition of Done
- Single-pass compiler supports \`{{ key }}\`, \`_strip\`, \`_rgb\`, \`mix\`, and \`gradient_start\`.
- Ships \`shikkui\`'s own signature default theme (\`shikkui\`, standard Omarchy \`colors.toml\` + \`shell.toml\` + wallpaper format) under \`default/themes-shikkui/shikkui/\`, protected from upstream sync prune and applied by default on \`shikkui install\` alongside all synced Omarchy themes (palette and aesthetics to be groomed when picking up this issue).
- Community theme installs enforce \`INSTALLED_THEME_DENIED\` (strip symlinks, \`*.lua\`, terminal configs, \`vscode.json\`) with adversarial unit tests.
- Live targets work: AppleScript \`System Events -> every desktop\` wallpaper + readback, Dark/Light mode, Ghostty BSD \`pkill -SIGUSR2 -x ghostty\` + optional OSC, Chrome/Brave \`--refresh-platform-policy\`, Neovim \`SIGUSR1\`, tmux, btop, VS Code.

## References
- \`AGENTS.md\`, \`upstream/lock.json\`, \`upstream/parity-matrix.yaml\`"

ensure_issue "v0.1.0" "roadmap,adapter-proposal,adapter:wm" \
  "(adapter) Implement AeroSpace and JankyBorders window manager adapter" \
  "## Goal
Deliver the public-AX, SIP-on baseline window manager adapter supporting macOS 13–27 (Apple Silicon and Intel).

## Scope
- \`internal/adapters/wm/aerospace.go\`, \`internal/adapters/theme/targets/borders.go\`, \`default/wm/aerospace.toml\`

## Depends on
- \`(feat-req) Implement pre-flight snapshot, 3-way SHA-256 drift, rollback, and uninstall --restore\`

## Definition of Done
- Renders AeroSpace config with user override include (\`~/.config/shikkui/wm.local.toml\`), \`aerospace-scratchpad\`, and supervised single-instance JankyBorders LaunchAgent (no duplicate PIDs on reload).
- Live border recoloring applies solid and gradient tokens from active theme.
- Verified on macOS 15 or 26+ with unit tests for config rendering and health checks.

## References
- \`AGENTS.md\`, \`default/compat-matrix.json\`"

ensure_issue "v0.1.0" "roadmap,adapter-proposal,adapter:bar" \
  "(adapter) Implement StableBar preset and atomic JSON theme adapter" \
  "## Goal
Deliver the native Swift status bar integration using \`StableBar\` with zero shell-fork latency and atomic live theming.

## Scope
- \`internal/adapters/bar/stablebar.go\`, \`packages/stablebar-shikkui/\`, \`default/themed-macos/stablebar.json.tpl\`

## Depends on
- \`(parity) Implement 24-theme colors.toml compiler, INSTALLED_THEME_DENIED filter, and live retint targets\`

## Definition of Done
- Generates validated JSON payload applied via \`StableBar.app/Contents/MacOS/StableBar --batch ... --persist\`.
- Configures Omarchy 5-section layout, notch-aware spacing, workspace pills, and silent update indicator reading \`~/.local/state/shikkui/update-available.json\`.
- Gracefully handles \`StableBar\` Labs features (\`Coding agents\`, \`Contextual HUD\`) when disabled.

## References
- \`AGENTS.md\`, \`default/compat-matrix.json\`"

ensure_issue "v0.1.0" "roadmap,adapter-proposal,adapter:launcher" \
  "(adapter) Implement Vicinae omarchy-menu.jsonc extension and launcher adapter" \
  "## Goal
Project Omarchy's declarative \`omarchy-menu.jsonc\` tree, pickers, and clipboard into \`Vicinae\`.

## Scope
- \`internal/adapters/launcher/vicinae.go\`, \`extensions/vicinae-shikkui-menu/\`, \`default/omarchy/omarchy-menu.jsonc\`, \`default/themed-macos/vicinae.toml.tpl\`

## Depends on
- \`(parity) Implement 24-theme colors.toml compiler, INSTALLED_THEME_DENIED filter, and live retint targets\`

## Definition of Done
- Isolated sub-package \`extensions/vicinae-shikkui-menu/\` has its own \`package.json\` and \`LICENSE\`, reading \`menu-merged.json\` and invoking \`shikkui\` via subprocess only.
- Supports multi-word path search, cached Brew install guards, \`Alt\`/\`Ctrl\` variants, and \`vicinae dmenu\` Quick Look pickers for themes and wallpapers.
- \`vicinae theme set\` updates launcher styling atomically on theme switch.

## References
- \`THIRD_PARTY_NOTICES.md\`, \`docs/parity-matrix.md\`"

ensure_issue "v0.1.0" "roadmap,enhancement,adapter:keymap" \
  "(feat-req) Implement Ghostty Quake AI console and skhd.zig Right-Cmd keymap profile" \
  "## Goal
Deliver the corporate-MDM-safe, non-root Super key profile and 1:1 Ghostty Quake drop-down console (\`Super+\`\`).

## Scope
- \`internal/adapters/keymap/skhd_zig.go\`, \`internal/adapters/keymap/wm_option.go\`, \`default/omarchy/keybindings.toml\`, \`default/shell/\`

## Depends on
- \`(adapter) Implement AeroSpace and JankyBorders window manager adapter\`

## Definition of Done
- Profile 1 binds \`Right-Cmd\` as Super via \`jackielii/tap/skhd-zig\` (zero DriverKit, preserves Left \`Cmd+A/C/X/V/W/Q/T/Space\` and EU \`Option\` diacritics) with optional \`Option-as-Super\` fallback.
- Ghostty \`quick-terminal\` drops 50% from top and attaches/creates \`tmux\` session \`qconsole\`.
- Unit tests verify generated keybind tables have zero macOS \`Cmd\` collisions.

## References
- \`AGENTS.md\`, \`default/compat-matrix.json\`"

ensure_issue "v0.1.0" "roadmap,enhancement,adapter:cli" \
  "(feat-req) Implement shikkui doctor, compat-matrix update engine, and 12h ETag LaunchAgent" \
  "## Goal
Provide actionable macOS diagnostics and safe, non-destructive upgrades with compatibility gating.

## Scope
- \`internal/doctor/\`, \`internal/update/\`, \`default/compat-matrix.json\`, \`default/launchd/dev.shikkui.update-check.plist\`

## Depends on
- \`(feat-req) Implement pre-flight snapshot, 3-way SHA-256 drift, rollback, and uninstall --restore\`

## Definition of Done
- \`shikkui doctor [--redact]\` checks SIP, macOS version/arch, duplicate daemon PIDs, Secure Input offender PID (\`CGSSessionSecureInputPID\`), font fallback, wallpaper readback, and adapter health.
- \`shikkui update [--only=cli|themes|apps] [--dry-run]\` snapshots, upgrades Formula, re-execs, reconciles drift, gates external Brew upgrades via \`default/compat-matrix.json\`, and reloads live apps.
- 12h \`LaunchAgent\` uses GitHub API \`If-None-Match\` ETag and writes \`update-available.json\` without silent installs.

## References
- \`AGENTS.md\`, \`manual/05-roadmap-and-versioning.md\`"

ensure_issue "v0.1.0" "roadmap,upstream-sync,adapter:theme" \
  "(parity) Implement shikkui-sync Tier-1 classifier, theme sync, and security verifier" \
  "## Goal
Make \`.github/workflows/upstream-sync.yml\` operational for zero-touch theme, template, and icon syncs against \`omacom/omarchy\`.

## Scope
- \`cmd/shikkui-sync/\`, \`internal/sync/\`, \`upstream/lock.json\`, \`upstream/parity-matrix.yaml\`

## Depends on
- \`(parity) Implement 24-theme colors.toml compiler, INSTALLED_THEME_DENIED filter, and live retint targets\`

## Definition of Done
- Implements \`pull\`, \`verify-security\`, \`comment-pr\`, and \`parity render\` subcommands.
- Enforces \`upstream/parity-matrix.yaml\` v1.1 4-bucket classification, \`INSTALLED_THEME_DENIED\`, WCAG contrast table, and \`pr-gate.yml\`-compliant PR body generation.
- Unit tests cover classifier regressions (nested \`shell/plugins/{panels,services}/\`, USB4 \`docks\` false-positive, deleted migrations) and denylist stripping.

## References
- \`upstream/parity-matrix.yaml\`, \`upstream/lock.json\`, \`manual/04-staying-in-sync.md\`"

# v0.5.0 (8 issues)
ensure_issue "v0.5.0" "roadmap,adapter-proposal,adapter:wm" \
  "(adapter) Implement OmniWM adapter for macOS 26+ Apple Silicon" \
  "## Goal
Add first-class \`OmniWM\` support as the recommended macOS 26+ Apple Silicon WM backend (Hyprland dwindle + Niri scrolling + built-in glow borders).

## Scope
- \`internal/adapters/wm/omniwm.go\`, \`default/wm/omniwm.toml\`

## Depends on
- \`(adapter) Implement AeroSpace and JankyBorders window manager adapter\`

## Definition of Done
- Declares \`BuiltInBorders: true\` so JankyBorders is skipped automatically when OmniWM is active.
- Supports \`shikkui setup wm omniwm\` switching, live \`omniwmctl\` theme color updates, and OS/arch guard (requires macOS 26.0+ arm64).
- Verified on real macOS 26+ Apple Silicon hardware.

## References
- \`AGENTS.md\`, \`default/compat-matrix.json\`"

ensure_issue "v0.5.0" "roadmap,adapter-proposal,adapter:wm" \
  "(adapter) Implement Rift 3-mode window manager adapter (dwindle, floating, scrolling)" \
  "## Goal
Add \`acsandmann/tap/rift\` adapter delivering full Omarchy 3-mode workspace cycling (\`Super+L\`) and per-display 1–10 workspaces on macOS 14–27.

## Scope
- \`internal/adapters/wm/rift.go\`, \`default/wm/rift.toml\`

## Depends on
- \`(adapter) Implement AeroSpace and JankyBorders window manager adapter\`

## Definition of Done
- Maps \`bsp\` (dwindle), \`floating\`, and \`scrolling\` layouts, \`per_display\` workspaces 1–10, \`rift-cli subscribe\`, and centered float rules.
- Declares \`UsesPrivateAPIs: true\` so \`shikkui doctor\` surfaces breakage risk clearly and offers 1-command fallback to AeroSpace.
- Verified on real macOS hardware with unit tests for config rendering.

## References
- \`docs/parity-matrix.md\`, \`default/compat-matrix.json\`"

ensure_issue "v0.5.0" "roadmap,enhancement,adapter:keymap" \
  "(feat-req) Implement CapsLock 3-mod Super keymap profile (Kanata, Karabiner, hidutil)" \
  "## Goal
Add the optional power-user real Super key profile: \`CapsLock\` hold -> \`Ctrl+Alt+Cmd\` (3-mod, keeping \`Shift\` free for \`Super+Shift+*\`), tap -> \`Escape\`.

## Scope
- \`internal/adapters/keymap/{kanata,karabiner,hidutil}.go\`, \`default/keymap/\`

## Depends on
- \`(feat-req) Implement Ghostty Quake AI console and skhd.zig Right-Cmd keymap profile\`

## Definition of Done
- Generates Kanata (\`.kbd\`), Karabiner-Elements (\`karabiner.json\` copied, never symlinked for TCC safety), and non-root \`hidutil\` (\`Caps -> F18\`) profiles.
- \`shikkui setup keymap\` switches cleanly between Profile 1 (\`Right-Cmd\`) and Profile 2 (\`CapsLock\`) with full rollback support.
- Verified on macOS without breaking \`Cmd+C/V/W/Q/T/Space\` or \`Super+Shift+1..0\`.

## References
- \`docs/parity-matrix.md\`, \`THIRD_PARTY_NOTICES.md\`"

ensure_issue "v0.5.0" "roadmap,upstream-sync,adapter:cli" \
  "(parity) Implement WebApps .app bundle generator with papercraft and arcade icons" \
  "## Goal
Generate native \`~/Applications/Shikkui WebApps/<Name>.app\` bundles indexed by Vicinae, Spotlight, and WM window rules.

## Scope
- \`internal/webapps/\`, \`default/icons/\`, \`default/chromium/extensions/\`

## Depends on
- \`(parity) Implement 24-theme colors.toml compiler, INSTALLED_THEME_DENIED filter, and live retint targets\`

## Definition of Done
- Generates valid \`Info.plist\` (\`dev.shikkui.webapp.<slug>\`), converts PNG/SVG (\`papercraft\`/\`arcade\`) to \`.icns\` via \`sips\` + \`iconutil\`, and registers with \`lsregister -f\`.
- \`shikkui webapp remove\` and \`shikkui uninstall --restore\` deregister (\`lsregister -u\`) and clean up bundles cleanly.
- Integration test on macOS validates generated bundles with \`plutil -lint\`.

## References
- \`docs/parity-matrix.md\`"

ensure_issue "v0.5.0" "roadmap,adapter-proposal,adapter:voice" \
  "(adapter) Implement local AI (Ollama, MLX) and voice pipeline (Handy, WhisperKit, Omavoice)" \
  "## Goal
Deliver Apple Silicon local AI models, offline dictation (\`Alt+Space\` / \`Right-Alt\`), and composable Omavoice (\`Super+D\`) parity.

## Scope
- \`internal/adapters/voice/\`, \`default/agents/\`, \`default/voice/\`

## Depends on
- \`(adapter) Implement Vicinae omarchy-menu.jsonc extension and launcher adapter\`

## Definition of Done
- Integrates \`ollama\`, \`ml-explore/mlx-lm\`, \`Neywa-Labs/mlx-audio\`, \`llama.cpp\`, \`Handy\`, \`argmaxinc/argmax-oss-swift\` (WhisperKit), and optional \`Auren\` bridge.
- Ports shared \`~/.agents/AGENTS.md\` and portable agent skills; adds spoken confirmation gate before destructive voice commands.
- Verified cleanly with MIT/Apache-2.0 license boundaries intact (\`VoiceInk\` strictly external optional).

## References
- \`THIRD_PARTY_NOTICES.md\`, \`docs/parity-matrix.md\`"

ensure_issue "v0.5.0" "roadmap,enhancement,adapter:cli" \
  "(feat-req) Implement capture, TTE screensaver, Hidden Bar, alerter, and volumeHUD adapters" \
  "## Goal
Complete system UX parity for screenshots, screen recording, OCR/QR, notifications, OSD, stay-awake, and TTE screensaver.

## Scope
- \`internal/adapters/osd/\`, \`internal/capture/\`, \`default/launchd/\`

## Depends on
- \`(adapter) Implement StableBar preset and atomic JSON theme adapter\`

## Definition of Done
- Wires \`macshot\` / \`Capso\`, CLI \`screencapture -v\`/\`ffmpeg\` with pulsing StableBar indicator, \`tesseract\` OCR, \`zbarimg\` QR (excluded from clipboard history), and \`terminaltexteffects\` in fullscreen Ghostty.
- Configures \`Hidden Bar\`, \`alerter\`, \`volumeHUD\` OSD fallback, \`caffeinate\` Stay Awake toggle, \`blueutil\`, and \`batt\` charge limit.
- All created LaunchAgents register with \`internal/snapshot\` for clean \`uninstall --restore\`.

## References
- \`docs/parity-matrix.md\`, \`THIRD_PARTY_NOTICES.md\`"

ensure_issue "v0.5.0" "roadmap,adapter-proposal,adapter:bar" \
  "(adapter) Implement SketchyBar + SbarLua and Ghostty + fzf fallback adapters" \
  "## Goal
Provide lightweight, zero-Qt and Intel/macOS-13 compatible fallback adapters for bar and menu.

## Scope
- \`internal/adapters/bar/sketchybar.go\`, \`internal/adapters/launcher/tui_fzf.go\`, \`default/wm/sketchybarrc.lua\`, \`default/themed-macos/sketchybar.lua.tpl\`

## Depends on
- \`(adapter) Implement StableBar preset and atomic JSON theme adapter\`
- \`(adapter) Implement Vicinae omarchy-menu.jsonc extension and launcher adapter\`

## Definition of Done
- SketchyBar adapter uses persistent \`SbarLua\` + event subscriptions only (zero polling shell loops) and live-rethemes via \`sketchybar --trigger\`.
- \`shikkui menu --tui\` renders full \`omarchy-menu.jsonc\` hierarchy in floating Ghostty + \`fzf\`/\`gum\`.
- Verified on macOS with \`shikkui setup bar sketchybar\` and \`shikkui setup launcher tui\`.

## References
- \`AGENTS.md\`, \`THIRD_PARTY_NOTICES.md\`"

ensure_issue "v0.5.0" "roadmap,upstream-sync,adapter:cli" \
  "(parity) Implement shikkui-sync Tier-2 triage, port-brief.json generator, and scaffold-port" \
  "## Goal
Complete automated Tier-2 issue upserting, machine-readable \`port-brief.json\` generation, and \`/port draft\` scaffolding.

## Scope
- \`cmd/shikkui-sync/\`, \`internal/sync/{triage,brief,scaffold}.go\`

## Depends on
- \`(parity) Implement shikkui-sync Tier-1 classifier, theme sync, and security verifier\`

## Definition of Done
- \`triage\` upserts deduplicated \`(parity) \` / \`(rfc) \` issues by \`shikkui-sync-id\`, respects closed \`wontfix\`/\`non-goal\`, folds patch waves into digests, and routes post-baseline items to \`v1.1.0\`.
- \`scaffold-port --require-committed-brief --enforce-pr-contract\` emits allowed adapter scope, lowercase \`>=7\`-char title, and full PR template body.
- Unit tests verify anti-spam cap (\`<=1\` umbrella + \`<=6\` subsystem issues) and dedup idempotency.

## References
- \`.github/workflows/upstream-sync.yml\`, \`.github/workflows/port-draft.yml\`, \`manual/04-staying-in-sync.md\`"

# v1.0.0 (5 issues)
ensure_issue "v1.0.0" "roadmap,enhancement,adapter:cli" \
  "(feat-req) Implement idempotent migrations engine with code-75 deferral and compat hardening" \
  "## Goal
Deliver safe, repeatable user state upgrades across releases without breaking customized machines.

## Scope
- \`internal/migrate/\`, \`migrations/\`, \`internal/update/\`

## Depends on
- \`(feat-req) Implement shikkui doctor, compat-matrix update engine, and 12h ETag LaunchAgent\`

## Definition of Done
- Ordered \`migrations/<epoch>-<slug>\` runner tracks per-user markers in \`~/.local/state/shikkui/migrations/\` and defers cleanly on exit code \`75\`.
- \`shikkui update\` integrates migration execution with automatic rollback prompt on failure and strict \`compat-matrix.json\` breaking-version guards.
- Integration tests verify idempotent re-runs, exit-75 deferral, and rollback recovery.

## References
- \`manual/05-roadmap-and-versioning.md\`, \`default/compat-matrix.json\`"

ensure_issue "v1.0.0" "roadmap,enhancement,adapter:cli" \
  "(feat-req) Implement optional signed ShikkuiHelpers.app and notarized Homebrew Cask" \
  "## Goal
Add optional Developer ID-signed and Apple-notarized Swift micro-helpers (\`<2,000 LOC\`) for macOS APIs Go cannot access directly.

## Scope
- \`native-helpers/\`, \`.goreleaser.yaml\`, \`.github/workflows/release.yml\`

## Depends on
- \`(feat-req) Implement shikkui doctor, compat-matrix update engine, and 12h ETag LaunchAgent\`

## Definition of Done
- Ships minimal SwiftPM helpers (CoreWLAN Wi-Fi SSID helper, \`NSColorSampler\` color picker, \`SACLockScreenImmediate\` lock, optional \`AVFoundation\` video wallpaper) strictly under 2,000 LOC total.
- CI signs with Hardened Runtime, notarizes via \`xcrun notarytool\`, staples, verifies \`spctl --assess\`, and publishes Cask without breaking v0.1 Formula users.
- TCC grants survive a real \`vN -> vN+1\` Cask upgrade without re-prompting.

## References
- \`AGENTS.md\`, \`manual/03-macos-boundaries.md\`, \`manual/05-roadmap-and-versioning.md\`"

ensure_issue "v1.0.0" "roadmap,enhancement,adapter:cli" \
  "(feat-req) Implement interactive TCC onboarding wizard with macOS 27.3+ pane awareness" \
  "## Goal
Replace guesswork around macOS Privacy toggles with a transparent, version-aware guided setup flow.

## Scope
- \`internal/doctor/\`, \`cmd/shikkui/\`, \`docs/permissions.md\`

## Depends on
- \`(feat-req) Implement shikkui doctor, compat-matrix update engine, and 12h ETag LaunchAgent\`

## Definition of Done
- \`shikkui setup permissions\` opens exact System Settings panes, documents graceful degradation per toggle, and reflects macOS 27.3+'s renamed Accessibility pane (*System & App Protection Override* / *Device Control and Data Access*).
- Includes visual diff and undo flow for \`shikkui refresh-config\` and theme previews.
- Verified end-to-end on macOS 15 and macOS 26+.

## References
- \`AGENTS.md\`, \`manual/03-macos-boundaries.md\`"

ensure_issue "v1.0.0" "roadmap,enhancement,adapter:cli" \
  "(feat-req) Build multi-monitor, notch, non-US keyboard QA suite and openai/tart smoke checklist" \
  "## Goal
Certify real-world Apple Silicon desktop ergonomics before tagging \`v1.0.0\`.

## Scope
- \`tests/hardware-vm/\`, \`docs/qa-checklist.md\`

## Depends on
- \`(adapter) Implement OmniWM adapter for macOS 26+ Apple Silicon\`
- \`(adapter) Implement Rift 3-mode window manager adapter (dwindle, floating, scrolling)\`

## Definition of Done
- Automated \`openai/tart\` / \`trycua/cua\` VM smoke script verifies tiling, \`<5ms\` StableBar repaint, AppleScript wallpaper readback, notch clearance, and \`uninstall --restore\`.
- Non-US keyboard layout matrix (US, DE, IT, UK, JIS) verified with zero \`Option\` diacritic breakage.
- Signed-off release QA checklist template committed for \`rc -> stable\` promotion.

## References
- \`AGENTS.md\`, \`docs/parity-matrix.md\`"

ensure_issue "v1.0.0" "roadmap,enhancement,adapter:cli" \
  "(feat-req) Complete v1.0.0 GA release polish and public launch checklist" \
  "## Goal
Finalize documentation, parity verification against the pinned Omarchy baseline, and community launch readiness for \`v1.0.0\`.

## Scope
- \`README.md\`, \`manual/\`, \`docs/\`, \`upstream/lock.json\`

## Depends on
- \`(feat-req) Build multi-monitor, notch, non-US keyboard QA suite and openai/tart smoke checklist\`

## Definition of Done
- All \`v0.1.0\`, \`v0.5.0\`, and \`v1.0.0\` milestone issues closed with green CI on \`macos-15\` and \`macos-26\`.
- \`docs/parity-matrix.md\` regenerated against the pinned baseline in \`upstream/lock.json\` with verified hardware screenshot in \`docs/assets/desktop.png\`.
- \`v1.0.0\` tag published via \`release.yml\`, verified with fresh \`brew install kovriyich/tap/shikkui\`, and ready to unfreeze \`v1.1.0\` upstream bump.

## References
- \`manual/05-roadmap-and-versioning.md\`, \`upstream/lock.json\`"

printf 'Done seeding %s (dry_run=%s).\n' "$REPO" "$DRY_RUN"

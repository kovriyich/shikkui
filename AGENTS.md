# AGENTS.md

Concise engineering briefing for working in `kovriyich/shikkui` (author and fresh coding-agent sessions).

## Stateless Session Workflow

Start every session clean and narrowly scoped:

1. Read the target GitHub Issue (`v0.1.0` / `v0.5.0` / `v1.0.0` milestone).
2. Read the settled design choices and invariants below so settled decisions are never re-litigated.
3. Read `internal/adapters/interfaces.go` and one adjacent adapter or package for local style.
4. Keep the diff scoped strictly to that single issue. Do not refactor unrelated adapters or touch files outside the issue's listed scope.

## Settled Design Choices

- **Homebrew Formula over unsigned Cask in `v0.1`:** Homebrew removed `--no-quarantine` (`#23363`) and blocks unsigned Casks via Gatekeeper, whereas a Formula never sets `com.apple.quarantine` and Go auto ad-hoc signs `darwin/arm64`. Because GoReleaser deprecated `brews:`, `release.yml` publishes `Formula/shikkui.rb` to `kovriyich/homebrew-tap` directly; Cask arrives only in `v1.0.0` with Developer ID signing and `notarytool`.
- **Zero custom TCC binaries in `v0.1`:** Local ad-hoc or free `Apple Development` signing causes TCC amnesia across upgrades (broke on macOS 26.3 in `omacosy`) and forces ~12 GB Xcode installs. All Privacy grants in `v0.1` belong to already-notarized upstream apps; keep `native-helpers/` empty until `v1.0.0` and `<2,000 LOC` total once added.
- **Orchestrate, don't fork:** Compose external macOS tools behind strict Go adapter interfaces (`WM`, `Bar`, `Launcher`, `ThemeTarget`, `Keymap`, `Voice`) instead of forking WMs or bars (avoiding `omacchiato`-style burnout and preserving clean MIT/GPL process boundaries).
- **Pinned upstream baseline & Milestones as sole roadmap:** Target the pinned `omacom/omarchy` baseline recorded in `upstream/lock.json` through `v1.0.0`, routing newer upstream releases automatically into the `v1.1.0` Milestone, while shipping `shikkui`'s own default theme and original macOS-native improvements alongside Omarchy parity. GitHub Milestones and Issues are the single source of truth for the roadmap — never add a separate Markdown roadmap file.

## Repository Layout

- `cmd/shikkui/` — user CLI entry point (`version`, `install`, `update`, `rollback`, `uninstall`, `doctor`, `theme`, `setup`).
- `cmd/shikkui-sync/` — CI and sync tool for upstream `omacom/omarchy` sync, security checks, and parity rendering.
- `internal/version/` — build version metadata injected via `-ldflags` (`Version`, `Commit`, `Date`).
- `internal/adapters/` — strict adapter interfaces (`WM`, `Bar`, `Launcher`, `ThemeTarget`, `Keymap`, `Voice`) and implementations.
- `internal/{drift,snapshot,doctor,migrate,state,theme}/` — 3-tier config state, SHA-256 drift, rollback, and migrations (added per milestone issue).
- `default/` — immutable package defaults (`compat-matrix.json`, templates, `shikkui`'s own default theme, and synced Omarchy themes/icons/menus).
- `upstream/` — `lock.json` (pinned upstream baseline) and `parity-matrix.yaml` classifier.
- `tests/integration/` — sandboxed macOS integration suite (`//go:build integration`).
- `manual/` — end-user manual (`01-welcome.md` through `05-roadmap-and-versioning.md`).
- `docs/` — live `parity-matrix.md` generated against `upstream/lock.json`.

## Five Non-Negotiable macOS 26/27 Invariants

1. **Wallpapers via AppleScript + readback.** Never rely on `NSWorkspace.setDesktopImageURL` alone — it silently no-ops on macOS 26/27. Apply wallpapers via AppleScript `System Events -> every desktop` and verify with readback.
2. **Ghostty live reload via BSD `pkill`.** Reload Ghostty using `pkill -SIGUSR2 -x ghostty` (native macOS support since Ghostty PR `#7759`; never pass GNU `--require-handler`, which does not exist on macOS BSD `pkill`). OSC 10/11/12/4 broadcast is optional for color-only fast paths.
3. **Strict MIT / GPL process boundary.** `shikkui` is MIT. Never copy source code from GPL-2.0 (`OmniWM`, `batt`), GPL-3.0 (`Vicinae`, `SketchyBar`, `JankyBorders`, `macshot`), or LGPL-3.0 (`Kanata`) repositories into Go or Swift files. Communicate strictly over CLI, IPC, and config files. Keep `go-licenses` green.
4. **Zero custom TCC binaries in `v0.1`.** Do not add `native-helpers/` Swift binaries or Casks in `v0.1.0`. When `native-helpers/` arrives in `v1.0.0`, keep total Swift code strictly under 2,000 LOC.
5. **Reversible 3-tier state.** Never silently overwrite `~/.config/shikkui/`. Never store managed state or LaunchAgent targets under `~/Documents`, `~/Desktop`, or `~/Downloads` (TCC blocks `launchd`). Every managed file or `defaults` mutation must register with `snapshot`, `drift`, and `uninstall --restore`.

## Commands & Verification

Run Go checks locally before opening any PR (keep `go.mod` dependency-light; `v0.1` scaffold is stdlib-only):

```sh
go vet ./...
go test -race ./...
go test -race -tags=integration ./tests/integration/...
golangci-lint run
```

When touching workflows, manifests, or shell scripts, also validate:

```sh
actionlint
yamllint .github upstream
jq empty default/compat-matrix.json upstream/lock.json
shellcheck scripts/*.sh
```

## Testing Rules

- **No change-detector tests.** Never write tests that grep a config or source file for a string you just added, or snapshot giant file lists. Every test must fail when the behavior or bugfix under test is reverted.
- **Test real behavior:** parsing, template rendering, security denylist enforcement (`INSTALLED_THEME_DENIED`), SHA-256 drift classification, snapshot/restore round-trips, and error paths.

## Commit & PR Hygiene

- **One problem per PR.** Keep diffs focused on the target issue; do not mix unrelated refactors or touch multiple adapters unless the issue explicitly requires it.
- **PR titles** use Conventional Commits (`<type>(<optional-scope>): <subject>`). Allowed types: `feat` (new capability), `fix` (bug fix), `port` (upstream Omarchy feature port), `sync` (upstream themes/templates/lockfile sync), `docs` (documentation only), `refactor` (internal restructure), `test` (tests only), `chore` (maintenance/release metadata), `ci` (workflows/linters). Allowed scopes are enforced by `.github/workflows/pr-gate.yml`.
- **Auto-closing issues:** Link the target issue in the PR body with a GitHub closing keyword — `Closes #<n>` (`close`/`closed`, features & tasks), `Fixes #<n>` (`fix`/`fixed`, bugs), or `Resolves #<n>` (`resolve`/`resolved`, parity/RFCs). All three close the issue with status **`completed`** on merge into `main` (never `not_planned`, which must be closed manually); non-keywords like `Implements #<n>` or `Refs #<n>` only cross-reference without closing.
- **Go AI Policy ([go.dev/blog/llm-era](https://go.dev/blog/llm-era)):** AI coding sessions are fine, but the human author reviews and owns every line. **Never** add AI `Co-Authored-By:` trailers or AI commit authors (`pr-gate.yml` rejects them on every commit, including commits pushed onto bot Draft PRs). Write the `## What changes` PR summary by hand and verify every line changed.
- **Verification proof (`## Verification`):** Bare `"tests pass"` is rejected by `pr-gate.yml`. State exact commands run, observed results, and (for `wm`, `bar`, `launcher`, `keymap`, wallpaper, or TCC changes) macOS version, chip, monitor count, and keyboard layout.
- **Visual proof (`## Screenshots`):** PRs changing themes, bar presets, launcher UI, or defaults must include a screenshot or short recording in `## Screenshots`, or a one-line `No visible change: <reason>`.

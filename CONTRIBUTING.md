# Contributing to shikkui

Keep changes small, focused on one real problem, and verified on real macOS hardware.

Before proposing new features, check the active [GitHub Milestones](https://github.com/kovriyich/shikkui/milestones) and [Honest macOS Boundaries](manual/03-macos-boundaries.md). Milestones and Issues are the single source of truth for what is planned.

## Issue title conventions

Blank issues are disabled — use the Issue Forms. Every issue title must start with one of five prefixes followed by a clear description (at least 10 characters):

- **`(bug)`** — a verified bug in `shikkui` itself (not inside OmniWM, AeroSpace, Rift, StableBar, Vicinae, or Ghostty unless caused by our adapter).
- **`(feat-req)`** — a feature request for `shikkui` backed by a real macOS workflow that works with System Integrity Protection (SIP) enabled.
- **`(adapter)`** — a proposal to add support for a new external macOS tool or backend (a window manager (WM), status bar, launcher, on-screen display, or voice backend).
- **`(parity)`** — an upstream Omarchy feature or change being ported to macOS (mostly opened automatically by our sync bot).
- **`(rfc)`** — *Request for Comments*: an architectural proposal to discuss before writing code (for example, breaking config changes or major upstream Omarchy leaps).

Incomplete or placeholder bug reports are labeled `needs-info` / `invalid-report` and closed automatically as `not_planned` after 72 hours.

## Pull request title conventions

Pull requests use Conventional Commits: `<type>(<optional-scope>): <subject>` (for example, `fix(wm): preserve scratchpad geometry on Rift`, `feat(theme): support icon_mark token`, `port(launcher): sync upstream menu split`, `sync: update upstream themes and templates`).

Allowed PR types:

- **`feat`** — a new `shikkui` feature or adapter capability.
- **`fix`** — a bug fix.
- **`port`** — porting a cross-platform feature or workflow change from upstream `omacom/omarchy`.
- **`sync`** — automated or manual syncing of upstream themes, templates, icons, or lockfile manifests.
- **`docs`** — changes limited to documentation (`README.md`, `manual/`, `docs/`, `CONTRIBUTING.md`, `AGENTS.md`).
- **`refactor`** — internal code restructuring with no user-visible behavior change.
- **`test`** — adding or fixing tests only.
- **`chore`** — routine repository maintenance, dependencies, or release metadata.
- **`ci`** — GitHub Actions workflow, linter, or build pipeline changes.

## Architecture rules

See [AGENTS.md](AGENTS.md) for the full list of settled design choices and macOS 26/27 invariants. The core rules:

1. **Orchestrate, don't fork.** Do not fork or vendor upstream window managers, bars, launchers, or terminals.
2. **Zero custom macOS Privacy (TCC — Transparency, Consent, and Control) binaries in `v0.1`.** Keep `shikkui` a plain Go Homebrew Formula with no custom signed helper bundles until `v1.0.0`, and keep any future `native-helpers/` Swift code under 2,000 LOC total.
3. **Respect the 3-tier layout.** Never silently overwrite user files in `~/.config/shikkui/`. Every managed file and `defaults` write must register with `snapshot` and `drift` so `shikkui rollback` and `shikkui uninstall --restore` leave the machine clean. Never store state under `~/Documents`, `~/Desktop`, or `~/Downloads` (TCC blocks `launchd`).
4. **Stay on the MIT side of the license line.** Never copy source code from GPL-2.0, GPL-3.0, or LGPL-3.0 repositories (`OmniWM`, `Vicinae`, `SketchyBar`, `JankyBorders`, `macshot`, `Kanata`) into Go or Swift files. `go-licenses` runs on every PR.
5. **macOS 26/27 invariants.** Apply wallpapers via AppleScript `System Events -> every desktop` with readback verification, reload Ghostty via BSD `pkill -SIGUSR2 -x ghostty` (no GNU `--require-handler`), and account for macOS 27.3+'s renamed Accessibility settings pane in `doctor` hints.

## Testing and hardware proof

- Run `go vet ./...`, `go test -race ./...`, and on macOS `go test -race -tags=integration ./tests/integration/...`.
- **No change-detector tests.** Do not write tests that merely grep files for lines you just wrote. Every test must fail if the fix is reverted.
- **Hardware proof is required** for changes touching `wm`, `bar`, `launcher`, `keymap`, wallpaper, or TCC logic. State the exact macOS version, chip, monitor count, and keyboard layout tested on, and attach a screenshot or short recording when anything visible changes (or write `No visible change: <reason>`).

## AI / LLM contribution policy

Adopted from Go's [Contributions in the LLM Era](https://go.dev/blog/llm-era) policy: AI tools are allowed, but **humans bear 100% accountability** for every contribution.

1. **Line-by-line accountability.** You must personally review, edit, and understand every line of code, test, commit message, and issue comment you submit, and be able to explain it in review.
2. **No AI co-authors.** AI tools must **not** be listed in `Co-Authored-By:` trailers or commit authors (`pr-gate.yml` rejects these on every commit). Only human contributors can accept accountability.
3. **Hand-written summary at the top.** Start every PR description with a short summary written by hand explaining what changes, why it matters in real-world use, and how you verified it.
4. **Drafts only for rough LLM output.** Unreviewed LLM explorations are acceptable only as a Draft PR explicitly labeled `WIP` or `unreviewed LLM draft`.
5. **Real-world impact.** Bug reports and PRs must fix real issues affecting actual users — not hypothetical refactors, formatting churn, or third-party bugs (report OmniWM, AeroSpace, Rift, StableBar, Vicinae, or Ghostty bugs upstream unless caused by our adapter).
6. **Enforcement.** Non-compliant PRs and issues — including unreviewed AI slop, hallucinated APIs, or bare `"tests pass"` verification — will be closed without review. Repeat offenders will be blocked from the repository.

## Before opening an issue

Search open and closed issues first. A duplicate issue costs more maintainer time than no report. Use [GitHub Discussions](https://github.com/kovriyich/shikkui/discussions) for setup questions and early ideas.

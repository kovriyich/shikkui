# Contributing to shikkui

Keep changes small, focused on one real problem, and verified on real macOS hardware.

Before proposing new features, check the active [GitHub Milestones](https://github.com/kovriyich/shikkui/milestones) and the [Honest macOS boundaries](README.md#honest-macos-boundaries) section of the README. Milestones and Issues are the single source of truth for what is planned.

## Issue and PR conventions

- **Issues** must start with one of five prefixes: `(bug)`, `(feat-req)`, `(adapter)`, `(parity)`, or `(rfc)`, followed by a clear description of at least 10 characters. Blank issues are disabled — use the Issue Forms. Incomplete or placeholder bug reports are labeled `needs-info` / `invalid-report` and closed automatically as `not_planned` after 72 hours.
- **Pull requests** use Conventional Commits: `<type>(<optional-scope>): <subject>` (for example, `fix(wm): preserve scratchpad geometry on Rift`, `feat(theme): support icon_mark token`, `port(launcher): sync v4.6 menu split`, `sync: track omacom/omarchy v4.6.3`). Allowed types: `feat`, `fix`, `port`, `sync`, `docs`, `refactor`, `test`, `chore`, `ci`.

## Architecture rules

1. **Orchestrate, don't fork.** Do not fork or vendor upstream WMs, bars, launchers, or terminals (see `docs/decisions/003-orchestrate-dont-fork.md`).
2. **Zero custom TCC binaries in v0.1.** Keep `shikkui` a plain Go Formula with no custom signed helper bundles until `v1.0.0`, and keep any future `native-helpers/` Swift code under 2,000 LOC total (`docs/decisions/001-formula-over-cask.md`, `docs/decisions/002-zero-tcc-v01.md`).
3. **Respect the 3-tier layout.** Never silently overwrite user files in `~/.config/shikkui/`. Every managed file and `defaults` write must register with `snapshot` and `drift` so `shikkui rollback` and `shikkui uninstall --restore` leave the machine clean. Never store state under `~/Documents`, `~/Desktop`, or `~/Downloads`.
4. **Stay on the MIT side of the license line.** Never copy source code from GPL-2.0, GPL-3.0, or LGPL-3.0 repositories (`OmniWM`, `Vicinae`, `SketchyBar`, `JankyBorders`, `macshot`, `Kanata`) into Go or Swift files. `go-licenses` runs on every PR.
5. **macOS 26/27 invariants.** Apply wallpapers via AppleScript `System Events -> every desktop` with readback verification, reload Ghostty via BSD `pkill -SIGUSR2 -x ghostty` (no GNU `--require-handler`), and account for macOS 27.3+'s renamed Accessibility settings pane in doctor hints.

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

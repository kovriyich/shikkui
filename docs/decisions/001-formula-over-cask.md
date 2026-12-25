# ADR 001: Homebrew Formula over Cask in v0.1

- **Status:** Accepted
- **Date:** 2026-12-25

## Context

In `v0.1.0`, `shikkui` ships a single Go CLI binary (`darwin/arm64` and `darwin/amd64`) plus declarative defaults under `pkgshare`, with zero `$99/yr` Apple Developer ID certificate.

Verified against `Homebrew/brew` (`7.0.22`) and Apple Silicon macOS:

- **Homebrew Casks** always apply `com.apple.quarantine`. Homebrew deprecated (`#20755`) and removed (`#23363`, July 2026) `--no-quarantine`, and disabled unsigned casks in `homebrew/cask` (September 2026). Shipping an unsigned Cask causes hard Gatekeeper blocks with no supported Homebrew flag workaround.
- **Homebrew Formulas** never set `com.apple.quarantine` (`quarantine.rb` lives exclusively under `cask/`). Go's linker automatically ad-hoc signs `darwin/arm64` Mach-O binaries (`flags=0x20002(adhoc,linker-signed)`), satisfying Apple Silicon AMFI at `$0` cost with zero Gatekeeper dialog.
- **GoReleaser (`v2.20.7`)** deprecated its built-in `brews:` Formula publisher in `v2.10` in favor of `homebrew_casks:`. Enabling `homebrew_casks:` before Developer ID notarization would trigger Gatekeeper quarantine.

## Decision

1. Ship `v0.1.0` through `v0.5.x` as a **Homebrew Formula** (`Formula/shikkui.rb`) in `kovriyich/homebrew-tap` (`brew install kovriyich/tap/shikkui`), with GoReleaser building release tarballs/checksums/changelogs and a lightweight `release.yml` step updating `Formula/shikkui.rb`.
2. Defer adding a **Homebrew Cask** (`homebrew_casks:`) until `v1.0.0`, only when optional `ShikkuiHelpers.app` bundles are signed with an Apple Developer ID certificate and notarized via `xcrun notarytool`.

## Consequences

Users get a clean, quarantine-free `brew install kovriyich/tap/shikkui` on macOS 15, 26, and 27 at `$0` infrastructure cost, without fighting Gatekeeper or GoReleaser deprecation warnings.

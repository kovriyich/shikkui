# ADR 002: Zero Custom TCC Binaries in v0.1

- **Status:** Accepted
- **Date:** 2026-12-25

## Context

macOS binds Privacy permissions (Accessibility, Input Monitoring, Location Services, Screen Recording) in `TCC.db` to a binary's Designated Code Requirement. When an unsigned or locally compiled Swift helper is rebuilt on update, its ad-hoc `cdhash` changes and macOS silently revokes its grants ("TCC amnesia").

Audit of `paulsp94/omacosy` (`install.sh` + PR `#64`) showed that working around this locally — scanning the login keychain for a free `Apple Development` certificate, wrapping helpers in `.app` bundles, and resetting `tccutil` on drift — still broke Accessibility on macOS 26.3 and forces users to install ~12 GB of Xcode with a personal Apple ID (frequently blocked on corporate MDM Macs).

Meanwhile, every core desktop capability needed for `v0.1.0` is already provided by upstream Developer ID-notarized apps (`OmniWM`, `AeroSpace`, `StableBar`, `Vicinae`, `Ghostty`, `Hidden Bar`, `Handy`, `skhd.zig`).

## Decision

1. Ship **zero custom TCC binaries** in `v0.1.0` (keep `native-helpers/` empty). All Privacy grants belong to already-notarized upstream apps installed from their own Homebrew casks.
2. Defer optional custom Swift micro-helpers (`ShikkuiHelpers.app` for CoreWLAN Wi-Fi SSID and AVFoundation video wallpapers) to `v1.0.0`, gated behind CI Developer ID signing + Apple notarization and a hard `<2,000 LOC` cap.

## Consequences

Zero TCC amnesia on `shikkui update`, zero Xcode/Keychain setup burden, full compatibility with locked-down corporate MDM Macs, and `$0` launch cost. The sole v0.1 tradeoff — no custom CoreWLAN Wi-Fi SSID reader or video wallpaper player yet — is cleanly deferred to `v1.0.0`.

# shikkui

`shikkui` is an omakase, keyboard-first macOS desktop inspired by [Omarchy](https://github.com/omacom/omarchy). It brings Omarchy's aesthetics, live themes, single-menu workflow, tiling, and calm speed natively to macOS — with System Integrity Protection on and no Linux VM.

Omarchy is the inspiration, aesthetic benchmark, and compatible contract (themes, menus, muscle memory), not a ceiling. `shikkui` has its own personality — starting with its own default theme — and gladly adopts original ideas and macOS-native strengths that go beyond cloning Linux.

You love how Omarchy feels, but you stay on a Mac for work MDM, Xcode, battery life, or native apps. Stitching together a tiling window manager, a status bar, a launcher, and fifteen config files by hand turns into fragile weekend maintenance that drifts apart every month. `shikkui` brings the best native macOS tools together under one coherent finish — the way traditional *shikkui* lime plaster turns separate walls into one quiet surface.

If you want Arch Linux itself on a Mac, use [omacom/try-omarchy](https://github.com/omacom/try-omarchy) or read Omarchy's [Mac support guide](https://github.com/omacom/omarchy/blob/quattro/manual/05-mac-support.md). `shikkui` is an independent open-source project and is not affiliated with or endorsed by Omarchy or the Omacom Foundation.

## Install

```sh
brew install kovriyich/tap/shikkui
shikkui install
```

Everything `shikkui` touches is snapshotted first. Update anytime with `shikkui update`, step back with `shikkui rollback`, or return your Mac to how we found it with `shikkui uninstall --restore`.

## The shikkui Manual

Read the manual to see how `shikkui` thinks, how it feels to use, and where macOS draws the line:

- [Welcome & Philosophy](manual/01-welcome.md)
- [The Desktop](manual/02-the-desktop.md)
- [Honest macOS Boundaries](manual/03-macos-boundaries.md)
- [Updates, Safety & Staying in Sync with Omarchy](manual/04-staying-in-sync.md)
- [Roadmap & Versioning](manual/05-roadmap-and-versioning.md)

## Feedback & Project Docs

`shikkui` is built and maintained solo for now, so pull requests are closed to outside submissions — bug reports, hardware notes, and original ideas are very welcome in [Issues](https://github.com/kovriyich/shikkui/issues) and [Discussions](https://github.com/kovriyich/shikkui/discussions).

- [Parity matrix vs. Omarchy](docs/parity-matrix.md)
- [Feedback & contributing](CONTRIBUTING.md)
- [Agent & engineering guide](AGENTS.md)
- [Third-party licenses & notices](THIRD_PARTY_NOTICES.md)

## License

`shikkui` is released under the [MIT License](LICENSE). External tools installed via Homebrew keep their own licenses; see [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

# Feedback & Contributing

`shikkui` is open source under the [MIT License](LICENSE), built and maintained solo for now. Because of that, pull requests are currently closed to outside submissions (Collaborators only). Keeping PRs closed lets me keep the design cohesive and ship steadily without spending evenings reviewing unsolicited diffs. That may open up later — right now, the best way to help is honest, specific feedback.

## How to help

- **Share ideas and questions** in [GitHub Discussions](https://github.com/kovriyich/shikkui/discussions) — setup notes, hardware quirks, and original ideas that go beyond Omarchy are all welcome.
- **Report bugs and propose improvements** using the [Issue Forms](https://github.com/kovriyich/shikkui/issues/new/choose). If you have already tracked down a fix, feel free to paste a short patch snippet or config diff right in the issue or discussion comment.

Before opening a new issue, search existing open and closed issues and glance at [GitHub Milestones](https://github.com/kovriyich/shikkui/milestones) and [Honest macOS Boundaries](manual/03-macos-boundaries.md).

## Issue prefixes

Blank issues are disabled — pick the matching Issue Form. Every issue title starts with one of five prefixes followed by a clear description (at least 10 characters):

- **`(bug)`** — a verified bug in `shikkui` itself (not inside OmniWM, AeroSpace, Rift, StableBar, Vicinae, or Ghostty unless caused by our adapter). Include your macOS version, chip, and exact reproduction steps — and mention macOS Privacy (TCC — Transparency, Consent, and Control) grants if permissions are involved.
- **`(feat-req)`** — a feature request backed by a real macOS workflow that works with System Integrity Protection (SIP) enabled. Original ideas that go beyond upstream Omarchy are very welcome here.
- **`(adapter)`** — a proposal to add support for a new external macOS tool or backend — a window manager (WM), status bar, launcher, on-screen display, or voice backend.
- **`(parity)`** — an upstream Omarchy feature or change to bring to macOS (usually opened automatically by the sync bot).
- **`(rfc)`** — *Request for Comments*: a larger architectural or UX idea worth thinking through before writing code.

Please fill out the form fields — empty or placeholder bug reports are labeled `needs-info` / `invalid-report` and closed automatically after 72 hours.

## Engineering notes

If you are reading the codebase or curious how `shikkui` is put together, see [AGENTS.md](AGENTS.md) for the settled design choices, macOS invariants, and internal commit conventions.

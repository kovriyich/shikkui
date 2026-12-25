# Honest macOS Boundaries

`shikkui` is unapologetically native macOS, and that means telling you upfront what macOS will not let any user-space tool do while System Integrity Protection (SIP) is enabled.

We will never ask you to run `csrutil disable`, weaken Apple's security model, or install brittle private-framework hacks that break on every point release. If a feature requires disabling SIP, it is out of scope here.

## What works cleanly with SIP on

Roughly 82–85% of Omarchy v4.6's daily experience translates natively to macOS:

- Virtual workspaces `1–10` per monitor with instant switching, tiling, scrolling, scratchpads, and active borders.
- A themed, notch-aware top bar with live indicators and popups.
- Omarchy's full searchable menu (`omarchy-menu.jsonc`), clipboard history, emojis, and Quick Look pickers.
- The drop-down Quake AI console, full terminal/Neovim/`tmux`/Starship stack, and Web Apps as native `.app` bundles.
- Live 24-theme switching across terminals, editors, bar, borders, launcher, Chrome/Brave, wallpapers, and Light/Dark mode.
- Screenshots, screen recording, OCR, QR decoding, local dictation, and native Metal/MLX local AI models.

## What macOS does not allow (and we won't fake)

- **Lock and login screens.** macOS owns `LoginWindow` completely. `shikkui` triggers native screen lock with Touch ID and runs a terminal screensaver when idle, but it cannot draw a custom login or lock UI.
- **Custom mouse cursor sets.** WindowServer locks hardware cursor bitmaps. Omarchy's `kite` and `arcade` XCursor sets cannot be applied on macOS.
- **Custom floating titlebars, shadows, and arbitrary app blur or opacity.** Terminals (Ghostty, Alacritty, Kitty) support transparency and blur natively, and `shikkui` themes them. Stripping Cocoa titlebars or making arbitrary Mac apps translucent requires code injection with SIP disabled.
- **System app icons.** `/System/Applications` lives on Apple's sealed Signed System Volume. Omarchy's themed `papercraft` and `arcade` SVG icons work for Web Apps, launcher entries, and bar glyphs, not sealed system apps.
- **Mutating native macOS Spaces.** Apple has steadily locked down private Spaces APIs through macOS 26 and 27.3+. That is why `shikkui` runs virtual workspaces on a single native Space per display instead of fighting Mission Control.
- **Pixel-styled notification banners.** Native Notification Center follows macOS Light/Dark mode and `alerter` gives us interactive buttons, but macOS controls banner layout and styling.

For the exact row-by-row breakdown across all 26 Omarchy v4.6.3 subsystems, see [the parity matrix](../docs/parity-matrix.md).

Next: [Updates, Safety & Staying in Sync with Omarchy](04-staying-in-sync.md).

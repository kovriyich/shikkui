# Welcome to shikkui

You sit in front of this screen for eight hours a day. When your terminal has one palette, your editor has another, your browser ignores both, and every window needs a mouse drag just to sit beside another one, the friction adds up quietly until you stop noticing it.

[Omarchy](https://github.com/omacom/omarchy) proved how different a computer feels when the whole desktop shares one taste: one set of colors, one monospace rhythm, one menu on `Super + Space`, and windows that arrange themselves the moment you open them. A calmer, sharper desktop genuinely makes you want to sit down and build things.

Plenty of us love that idea and still live on macOS. Maybe your laptop is managed by corporate MDM. Maybe you build for Apple platforms, rely on Apple Silicon battery life, or depend on native Mac apps that have no Linux equivalent. You shouldn't have to boot a VM or spend every Sunday debugging broken dotfiles just to get a coherent, keyboard-first desktop on your Mac.

That is why `shikkui` exists.

The name comes from traditional Japanese lime plaster (*shikkui*) — the matte mineral finish laid across separate walls and joints until the whole room reads as one calm, unified surface. `shikkui` does the same thing for macOS. It doesn't try to turn macOS into Linux, and it doesn't ask you to tear down Apple's security model. It takes the best open-source macOS tools and finishes them into one cohesive desktop that speaks Omarchy's themes, menus, and muscle memory while keeping a personality of its own.

## Four beliefs behind everything here

**Inspired by Omarchy, not limited to cloning it.** Omarchy sets the aesthetic bar and gives us a shared contract for themes, menus, and keyboard habits. Beyond that, `shikkui` is its own desktop — shipping with its own signature default theme and happily adopting original ideas and macOS-native strengths (Apple Silicon MLX models, Touch ID, Quick Look previews, native `.app` Web Apps) wherever they make daily work better.

**Cohesion over configuration.** You shouldn't have to edit twelve config files to switch from `shikkui`'s default theme to Tokyo Night, Gruvbox, or Catppuccin Latte. Pick a theme once and everything moves together — terminal, editor, status bar, borders, launcher, browser, wallpaper, and Light or Dark mode. Your own overrides live in `~/.config/shikkui/` and stay yours.

**Orchestrate, don't fork.** Maintaining a private fork of a window manager or a status bar on macOS is how good projects burn out. Great native open-source tools already exist. `shikkui` sits above them as a thin Go CLI and adapter layer so they feel like one product, and so swapping a backend when a new macOS release breaks a private API takes one command instead of a rewrite.

**Reversible by default.** A desktop setup you can't safely undo doesn't belong on a machine you work on. Before `shikkui install` changes a single setting or dotfile, it snapshots what you had. You can step back with `shikkui rollback` or put your Mac back to its exact starting state with `shikkui uninstall --restore`.

Next: [The Desktop](02-the-desktop.md).

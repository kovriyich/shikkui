# The Desktop

`shikkui` is designed so your hands stay on the keyboard and every tool on screen feels like it belongs to the same machine. Here is what daily life in `shikkui` looks like once installed.

## Windows that stay out of your way

Every monitor gets its own instant virtual workspaces (`1` through `10`) with zero Space-switching lag. Open a terminal and a browser and they tile cleanly side by side. Cycle layouts, toggle floating windows, pull up a scratchpad, and move across monitors with the same muscle memory Omarchy uses.

Because macOS window managers have real tradeoffs across OS versions, `shikkui` lets you switch backends anytime with `shikkui setup wm <name>`:

- **AeroSpace** uses public Accessibility APIs only — steady across macOS 15, 26, and 27.
- **OmniWM** brings dwindle and Niri-style scrolling with native borders on macOS 26+ Apple Silicon.
- **Rift** covers all three Omarchy v4.6 modes (dwindle, floating, and scrolling) with per-display workspaces across macOS 14–27.

Active windows carry a crisp theme-colored border (via OmniWM's native borders or JankyBorders), so you always know where focus sits at a glance.

## A quiet top bar

macOS's native menu bar auto-hides out of the way, replaced by **StableBar** — a fast native Swift bar that respects the MacBook notch, updates in milliseconds, and switches themes atomically. Stray macOS menu-bar icons stay tucked away behind **Hidden Bar**. If you run Intel or prefer Lua scripting, `shikkui` supports **SketchyBar + SbarLua** as a drop-in fallback.

## One menu for everything

Press `Super + Space` and **Vicinae** opens Omarchy's full `omarchy-menu.jsonc` tree alongside your apps, clipboard history, emojis, and Quick Look theme and wallpaper pickers. Appearance, Toggles, Capture, Setup, Install, Update, System — every workflow lives behind one searchable keyboard surface. Prefer pure terminal? A floating **Ghostty + `fzf`** menu stands in cleanly.

## A Quake console for your agent

Press ``Super + ` `` and a half-height **Ghostty** terminal slides down from the top of the screen over whatever you're doing, ready for your coding agent or `tmux` session. Underneath, the shell stack matches Omarchy's rhythm: Ghostty (live-reloading colors without dropping your panes), Neovim, `tmux`, Starship, `btop`, `lazygit`, `yazi`, `fzf`, `bat`, `eza`, and `zoxide`.

## A real Super key without breaking macOS

On Linux, `Super` owns the desktop. On macOS, `Cmd` already owns `Cmd+C`, `Cmd+V`, `Cmd+W`, `Cmd+Q`, and `Cmd+T` inside every app, and `Option` types accents on European keyboards. Breaking those makes a Mac miserable.

`shikkui` ships two clean profiles so you never fight macOS shortcuts:

- **Default (zero root, MDM-safe):** `Right-Cmd` acts as `Super` via `skhd.zig`. Left `Cmd` and `Option` stay completely untouched.
- **Optional power profile:** `CapsLock` becomes a 3-modifier `Super` (`Ctrl+Alt+Cmd`, tapping `Esc` when pressed alone) via Kanata or Karabiner-Elements, leaving `Shift` free for `Super+Shift` app hotkeys.

## Twenty-four themes, switched in one beat

Pick any of the 24 official Omarchy themes — Tokyo Night, Catppuccin, Catppuccin Latte, Gruvbox, Nord, Lumon, Everforest, Matte Black, Starship, and the rest — or install a community theme from Git. Ghostty, Neovim, `tmux`, `btop`, StableBar, window borders, Vicinae, Chrome/Brave, your wallpaper, and macOS Light/Dark mode all shift together.

## Local AI and voice on Apple Silicon

`mise` manages your language runtimes, Colima handles Docker containers when you need them, and local models run natively on Apple Silicon's unified memory via Ollama and MLX (`mlx-lm`, `mlx-audio`) — no Linux container overhead required. Dictation works locally with **Handy**, with an optional **Omavoice** pipeline on `Super + D`.

Next: [Honest macOS Boundaries](03-macos-boundaries.md).

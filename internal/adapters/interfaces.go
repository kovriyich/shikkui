// Package adapters defines the process-boundary contracts between the MIT shikkui
// core and orchestrated macOS desktop tools (window managers, bars, launchers,
// theme targets, keymap engines, and voice backends).
package adapters

import "context"

// Capability declares an optional feature supported by an adapter implementation.
type Capability string

const (
	// CapDwindle indicates binary space partitioning (Hyprland dwindle-style) layout support.
	CapDwindle Capability = "wm.dwindle"
	// CapScrolling indicates Niri-style horizontal scrolling workspace columns.
	CapScrolling Capability = "wm.scrolling"
	// CapFloating indicates managed floating workspace mode with window rules.
	CapFloating Capability = "wm.floating"
	// CapPerDisplayWorkspaces indicates isolated workspace sets per physical display.
	CapPerDisplayWorkspaces Capability = "wm.per_display_workspaces"
	// CapScratchpad indicates toggleable scratchpad window support.
	CapScratchpad Capability = "wm.scratchpad"
	// CapLiveThemeBatch indicates atomic live theme application without process restart.
	CapLiveThemeBatch Capability = "theme.live_batch"
	// CapContextualHUD indicates built-in on-screen display (OSD) notifications.
	CapContextualHUD Capability = "bar.contextual_hud"
	// CapDmenu indicates stdin/stdout dynamic menu picker support.
	CapDmenu Capability = "launcher.dmenu"
	// CapNonRootSuper indicates a Super modifier profile requiring no DriverKit/root daemon.
	CapNonRootSuper Capability = "keymap.non_root_super"
	// CapLocalVoice indicates offline Apple Silicon speech-to-text / voice support.
	CapLocalVoice Capability = "voice.local"
)

// Status describes the live installation and runtime health of an orchestrated tool.
type Status struct {
	Name      string
	Installed bool
	Running   bool
	Version   string
	Detail    string
}

// ThemeBundle points to a staged, rendered shikkui theme directory and metadata.
type ThemeBundle struct {
	Name       string
	Mode       string
	Dir        string
	Generation string
}

// Adapter is the common metadata and health contract implemented by every backend.
type Adapter interface {
	Name() string
	Capabilities() []Capability
	Status(ctx context.Context) (Status, error)
}

// WM abstracts macOS tiling and workspace managers (AeroSpace, OmniWM, Rift, yabai).
type WM interface {
	Adapter
	SwitchWorkspace(ctx context.Context, workspace string) error
	MoveWindowToWorkspace(ctx context.Context, workspace string) error
	CycleLayout(ctx context.Context) error
	ToggleFloat(ctx context.Context) error
	Reload(ctx context.Context) error
}

// Bar abstracts status bar backends (StableBar, SketchyBar + SbarLua).
type Bar interface {
	Adapter
	ApplyTheme(ctx context.Context, theme ThemeBundle) error
	SetIndicator(ctx context.Context, key string, active bool) error
	Reload(ctx context.Context) error
}

// Launcher abstracts app launchers and hierarchical Omarchy menu frontends (Vicinae, Ghostty+fzf).
type Launcher interface {
	Adapter
	ToggleMenu(ctx context.Context, route string) error
	ToggleApps(ctx context.Context) error
	ApplyTheme(ctx context.Context, theme ThemeBundle) error
}

// ThemeTarget abstracts any application or macOS surface that consumes a rendered theme.
type ThemeTarget interface {
	Adapter
	Apply(ctx context.Context, theme ThemeBundle) error
}

// Keymap abstracts macOS Super-key and hotkey profiles (skhd.zig, Kanata, Karabiner, hidutil).
type Keymap interface {
	Adapter
	Profile() string
	ApplyProfile(ctx context.Context, profile string) error
	Reload(ctx context.Context) error
}

// Voice abstracts local dictation and voice assistant backends (Handy, WhisperKit, mlx-audio).
type Voice interface {
	Adapter
	ToggleDictation(ctx context.Context) error
	ToggleAssistant(ctx context.Context) error
}

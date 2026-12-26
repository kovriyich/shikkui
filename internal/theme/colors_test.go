package theme

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func readFixture(t *testing.T, name string) string {
	t.Helper()
	path := filepath.Join("testdata", "colors", name, "colors.toml")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture %s: %v", path, err)
	}
	return string(data)
}

func assertResolved(t *testing.T, resolved map[string]string, want map[string]string) {
	t.Helper()
	for key, expected := range want {
		got, ok := resolved[key]
		if !ok {
			t.Errorf("resolved[%q] missing, want %q", key, expected)
			continue
		}
		if got != expected {
			t.Errorf("resolved[%q] = %q, want %q", key, got, expected)
		}
	}
}

func TestParseColorsFixture(t *testing.T) {
	raw, warnings, err := ParseColors(strings.NewReader(readFixture(t, "parse")))
	if err != nil {
		t.Fatalf("ParseColors returned error: %v", err)
	}

	wantRaw := map[string]string{
		"mode":            "dark",
		"accent":          "#7aa2f7",
		"background":      "#1a1b26",
		"foreground":      "#c0caf5",
		"quoted_spaces":   " a b ",
		"unquoted_spaces": "hello world",
		"empty_value":     "",
		"after_bad":       "#00ff00",
	}
	if !reflect.DeepEqual(raw, wantRaw) {
		t.Fatalf("raw = %#v, want %#v", raw, wantRaw)
	}

	wantWarnings := []Warning{
		{Key: "bad.key", Reason: "unsupported characters in key"},
		{Key: "bad?key", Reason: "unsupported characters in key"},
		{Key: "ok_key", Reason: "unsupported characters in value"},
		{Key: "ok_key2", Reason: "unsupported characters in value"},
	}
	if !reflect.DeepEqual(warnings, wantWarnings) {
		t.Fatalf("warnings = %#v, want %#v", warnings, wantWarnings)
	}
}

func TestParseColorsDuplicateLastWins(t *testing.T) {
	raw, warnings, err := ParseColors(strings.NewReader("mode = \"dark\"\nmode = \"light\"\n"))
	if err != nil {
		t.Fatalf("ParseColors returned error: %v", err)
	}
	if len(warnings) != 0 {
		t.Fatalf("warnings = %#v, want none", warnings)
	}
	if raw["mode"] != "light" {
		t.Fatalf("raw[mode] = %q, want light", raw["mode"])
	}
}

type failingReader struct {
	err error
}

func (r failingReader) Read([]byte) (int, error) {
	return 0, r.err
}

func TestParseColorsErrors(t *testing.T) {
	if _, _, err := ParseColors(nil); err == nil {
		t.Fatal("ParseColors(nil) returned nil error")
	}
	if _, _, err := ParseColors(failingReader{err: errors.New("boom")}); err == nil {
		t.Fatal("ParseColors(failingReader) returned nil error")
	}
}

func TestResolvePaletteTokyoNight(t *testing.T) {
	palette, warnings, err := ResolvePalette(filepath.Join("testdata", "colors", "tokyo-night"))
	if err != nil {
		t.Fatalf("ResolvePalette returned error: %v", err)
	}
	if len(warnings) != 0 {
		t.Fatalf("warnings = %#v, want none", warnings)
	}
	if palette.Mode != "dark" {
		t.Fatalf("palette.Mode = %q, want dark", palette.Mode)
	}

	missingRawKeys := []string{
		"selection_background", "selection_foreground", "cursor", "theme_type",
		"color0", "color1", "color2", "color3", "color4", "color5", "color6", "color7",
		"color8", "color9", "color10", "color11", "color12", "color13", "color14", "color15",
	}
	for _, key := range missingRawKeys {
		if _, ok := palette.Raw[key]; ok {
			t.Errorf("palette.Raw unexpectedly contains %q", key)
		}
	}

	want := map[string]string{
		"mode":                 "dark",
		"theme_type":           "dark",
		"background":           "#1a1b26",
		"foreground":           "#a9b1d6",
		"cursor":               "#c0caf5",
		"selection":            "#292e42",
		"selection_background": "#292e42",
		"selection_foreground": "#c0caf5",
		"muted":                "#414868",
		"accent":               "#7aa2f7",
		"color0":               "#1a1b26",
		"color1":               "#f7768e",
		"color2":               "#9ece6a",
		"color3":               "#e0af68",
		"color4":               "#7aa2f7",
		"color5":               "#ad8ee6",
		"color6":               "#449dab",
		"color7":               "#a9b1d6",
		"color8":               "#414868",
		"color9":               "#ff7a93",
		"color10":              "#b9f27c",
		"color11":              "#ff9e64",
		"color12":              "#7da6ff",
		"color13":              "#bb9af7",
		"color14":              "#0db9d7",
		"color15":              "#c0caf5",
		"bg":                   "#1a1b26",
		"fg":                   "#a9b1d6",
		"dark_bg":              "#13141c",
		"darker_bg":            "#0e0e14",
		"lighter_bg":           "#24283b",
		"dark_fg":              "#565f89",
		"light_fg":             "#b4bee6",
		"bright_fg":            "#c0caf5",
		"purple":               "#ad8ee6",
		"bright_purple":        "#bb9af7",
		"light_foreground":     "#b4bee6",
		"bright_foreground":    "#c0caf5",
		"dark_foreground":      "#565f89",
		"lighter_background":   "#24283b",
		"dark_background":      "#13141c",
		"darker_background":    "#0e0e14",
		"orange":               "#eb927b",
		"brown":                "#75493d",
		"splash_accent":        "#a8cd76",
		"splash_foreground":    "#c0caf5",
	}
	assertResolved(t, palette.Resolved, want)
}

func TestResolvePaletteLightFixture(t *testing.T) {
	palette, warnings, err := ResolvePalette(filepath.Join("testdata", "colors", "catppuccin-latte"))
	if err != nil {
		t.Fatalf("ResolvePalette returned error: %v", err)
	}
	if len(warnings) != 0 {
		t.Fatalf("warnings = %#v, want none", warnings)
	}
	if palette.Mode != "light" {
		t.Fatalf("palette.Mode = %q, want light", palette.Mode)
	}
	assertResolved(t, palette.Resolved, map[string]string{
		"mode":                 "light",
		"theme_type":           "light",
		"background":           "#eff1f5",
		"foreground":           "#4c4f69",
		"cursor":               "#4c4f69",
		"selection_background": "#ccd0da",
		"selection_foreground": "#4c4f69",
		"color0":               "#eff1f5",
		"color4":               "#1e66f5",
		"accent":               "#1e66f5",
		"bright_yellow":        "#df8e1d",
		"bg":                   "#eff1f5",
		"fg":                   "#4c4f69",
		"icon_mark":            "#8839ef",
	})
}

func TestResolvePaletteLightModeFallback(t *testing.T) {
	palette, warnings, err := ResolvePalette(filepath.Join("testdata", "colors", "light-mode"))
	if err != nil {
		t.Fatalf("ResolvePalette returned error: %v", err)
	}
	if len(warnings) != 0 {
		t.Fatalf("warnings = %#v, want none", warnings)
	}
	if palette.Mode != "light" {
		t.Fatalf("palette.Mode = %q, want light from light.mode", palette.Mode)
	}
	assertResolved(t, palette.Resolved, map[string]string{
		"mode":       "light",
		"theme_type": "light",
		"background": "#000000",
		"cursor":     "#ffffff",
	})

	raw, _, err := ParseColors(strings.NewReader(readFixture(t, "light-mode")))
	if err != nil {
		t.Fatalf("ParseColors returned error: %v", err)
	}
	withoutMarker := ResolvePaletteFromRaw(raw, false)
	if withoutMarker.Mode != "dark" {
		t.Fatalf("without light.mode Mode = %q, want dark", withoutMarker.Mode)
	}
	assertResolved(t, withoutMarker.Resolved, map[string]string{
		"mode":       "dark",
		"theme_type": "dark",
	})
}

func TestResolvePaletteModePrecedenceAndLuminance(t *testing.T) {
	tests := []struct {
		name         string
		raw          map[string]string
		hasLightMode bool
		want         string
	}{
		{
			name:         "mode beats theme_type, light.mode and luminance",
			raw:          map[string]string{"mode": "dark", "theme_type": "light", "background": "#ffffff"},
			hasLightMode: true,
			want:         "dark",
		},
		{
			name:         "theme_type beats light.mode and luminance",
			raw:          map[string]string{"theme_type": "light", "background": "#000000"},
			hasLightMode: false,
			want:         "light",
		},
		{
			name:         "light.mode beats luminance",
			raw:          map[string]string{"background": "#000000"},
			hasLightMode: true,
			want:         "light",
		},
		{
			name:         "luminance sum 382 is dark",
			raw:          map[string]string{"background": "#ff7f00"},
			hasLightMode: false,
			want:         "dark",
		},
		{
			name:         "luminance sum 383 is light",
			raw:          map[string]string{"background": "#ff8000"},
			hasLightMode: false,
			want:         "light",
		},
		{
			name:         "invalid background falls back to dark",
			raw:          map[string]string{"background": "not-a-color"},
			hasLightMode: false,
			want:         "dark",
		},
		{
			name:         "missing background falls back to dark",
			raw:          map[string]string{},
			hasLightMode: false,
			want:         "dark",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			palette := ResolvePaletteFromRaw(tt.raw, tt.hasLightMode)
			if palette.Mode != tt.want {
				t.Fatalf("Mode = %q, want %q", palette.Mode, tt.want)
			}
			assertResolved(t, palette.Resolved, map[string]string{
				"mode":       tt.want,
				"theme_type": tt.want,
			})
		})
	}
}

func TestResolvePaletteLegacyAnsi(t *testing.T) {
	palette, warnings, err := ResolvePalette(filepath.Join("testdata", "colors", "legacy-ansi"))
	if err != nil {
		t.Fatalf("ResolvePalette returned error: %v", err)
	}
	if len(warnings) != 0 {
		t.Fatalf("warnings = %#v, want none", warnings)
	}
	if palette.Mode != "dark" {
		t.Fatalf("palette.Mode = %q, want dark", palette.Mode)
	}
	assertResolved(t, palette.Resolved, map[string]string{
		"mode":                 "dark",
		"theme_type":           "dark",
		"background":           "#202020",
		"bg":                   "#202020",
		"color0":               "#202020",
		"foreground":           "#d0d0d0",
		"fg":                   "#d0d0d0",
		"color7":               "#d0d0d0",
		"red":                  "#aa0000",
		"green":                "#00aa00",
		"yellow":               "#aaaa00",
		"blue":                 "#0000aa",
		"magenta":              "#aa00aa",
		"cyan":                 "#00aaaa",
		"purple":               "#aa00aa",
		"bright_red":           "#ff5555",
		"bright_green":         "#55ff55",
		"bright_yellow":        "#ffff55",
		"bright_blue":          "#5555ff",
		"bright_magenta":       "#ff55ff",
		"bright_cyan":          "#55ffff",
		"bright_purple":        "#ff55ff",
		"color1":               "#aa0000",
		"color2":               "#00aa00",
		"color3":               "#aaaa00",
		"color4":               "#0000aa",
		"color5":               "#aa00aa",
		"color6":               "#00aaaa",
		"color8":               "#555555",
		"color9":               "#ff5555",
		"color10":              "#55ff55",
		"color11":              "#ffff55",
		"color12":              "#5555ff",
		"color13":              "#ff55ff",
		"color14":              "#55ffff",
		"color15":              "#f0f0f0",
		"bright_foreground":    "#ffffff",
		"bright_fg":            "#ffffff",
		"dark_background":      "#1c1c1c",
		"dark_bg":              "#1c1c1c",
		"darker_background":    "#181818",
		"darker_bg":            "#181818",
		"lighter_background":   "#2a2a2a",
		"lighter_bg":           "#2a2a2a",
		"dark_foreground":      "#808080",
		"dark_fg":              "#808080",
		"light_foreground":     "#ddddee",
		"light_fg":             "#ddddee",
		"muted":                "#555555",
		"selection":            "#555555",
		"selection_background": "#555555",
		"selection_foreground": "#ffffff",
		"cursor":               "#ffffff",
		"orange":               "#aaaa00",
		"brown":                "#555500",
		"accent":               "#0000aa",
	})
}

func TestResolvePaletteAutoDerivedShades(t *testing.T) {
	raw := map[string]string{
		"background": "#ffffff",
		"foreground": "#eeeeee",
		"red":        "#000000",
		"yellow":     "#000000",
		"green":      "#000000",
		"cyan":       "#000000",
		"blue":       "#000000",
		"magenta":    "#000000",
	}
	palette := ResolvePaletteFromRaw(raw, false)
	if palette.Mode != "light" {
		t.Fatalf("palette.Mode = %q, want light", palette.Mode)
	}
	assertResolved(t, palette.Resolved, map[string]string{
		"dark_background":      "#bfbfbf",
		"darker_background":    "#808080",
		"bright_red":           "#333333",
		"bright_yellow":        "#333333",
		"bright_green":         "#333333",
		"bright_cyan":          "#333333",
		"bright_blue":          "#333333",
		"bright_magenta":       "#333333",
		"purple":               "#000000",
		"bright_purple":        "#333333",
		"orange":               "#000000",
		"brown":                "#000000",
		"selection":            "#ffffff",
		"selection_background": "#ffffff",
		"cursor":               "#eeeeee",
		"accent":               "#000000",
		"color0":               "#ffffff",
		"muted":                "#eeeeee",
		"color8":               "#eeeeee",
	})
}

func TestResolvePalettePropagatesWarnings(t *testing.T) {
	palette, warnings, err := ResolvePalette(filepath.Join("testdata", "colors", "parse"))
	if err != nil {
		t.Fatalf("ResolvePalette returned error: %v", err)
	}
	if len(warnings) != 4 {
		t.Fatalf("len(warnings) = %d, want 4: %#v", len(warnings), warnings)
	}
	for _, key := range []string{"bad.key", "bad?key", "ok_key", "ok_key2"} {
		if _, ok := palette.Raw[key]; ok {
			t.Errorf("palette.Raw contains rejected key %q", key)
		}
		if _, ok := palette.Resolved[key]; ok {
			t.Errorf("palette.Resolved contains rejected key %q", key)
		}
	}
	if palette.Raw["after_bad"] != "#00ff00" {
		t.Fatalf("palette.Raw[after_bad] = %q, want #00ff00", palette.Raw["after_bad"])
	}
	if palette.Resolved["after_bad"] != "#00ff00" {
		t.Fatalf("palette.Resolved[after_bad] = %q, want #00ff00", palette.Resolved["after_bad"])
	}
}

func TestResolvePaletteMissingColorsFile(t *testing.T) {
	palette, warnings, err := ResolvePalette(t.TempDir())
	if err == nil {
		t.Fatal("ResolvePalette returned nil error for missing colors.toml")
	}
	if len(warnings) != 0 {
		t.Fatalf("warnings = %#v, want none", warnings)
	}
	if palette.Mode != "" || len(palette.Raw) != 0 || len(palette.Resolved) != 0 {
		t.Fatalf("palette = %#v, want zero value", palette)
	}
}

func TestMixHex(t *testing.T) {
	tests := []struct {
		name   string
		start  string
		end    string
		amount string
		want   string
	}{
		{"zero percent", "#ff0000", "#0000ff", "0%", "#ff0000"},
		{"hundred percent", "#ff0000", "#0000ff", "100%", "#0000ff"},
		{"34 percent", "#ff0000", "#0000ff", "34%", "#a80057"},
		{"0.34 fraction", "#ff0000", "#0000ff", "0.34", "#a80057"},
		{"34 bare percent", "#ff0000", "#0000ff", "34", "#a80057"},
		{"clamp negative percent", "#ff0000", "#0000ff", "-10%", "#ff0000"},
		{"clamp negative fraction", "#ff0000", "#0000ff", "-0.1", "#ff0000"},
		{"clamp above 100 percent", "#ff0000", "#0000ff", "150%", "#0000ff"},
		{"clamp huge decimal", "#ff0000", "#0000ff", "999999999999999.0", "#0000ff"},
		{"clamp huge percent", "#ff0000", "#0000ff", "100000000000000000%", "#0000ff"},
		{"clamp huge integer", "#ff0000", "#0000ff", "99999999999999999999999999999999999999999999999999%", "#0000ff"},
		{"clamp huge negative decimal", "#ff0000", "#0000ff", "-999999999999999.0", "#ff0000"},
		{"clamp huge negative percent", "#ff0000", "#0000ff", "-100000000000000000%", "#ff0000"},
		{"leading zeros", "#ff0000", "#0000ff", "00000000000000000000000000000000000000034%", "#a80057"},
		{"round half up zero to one", "#000000", "#010101", "50%", "#010101"},
		{"round half up 127.5", "#ffffff", "#000000", "50%", "#808080"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := MixHex(tt.start, tt.end, tt.amount)
			if err != nil {
				t.Fatalf("MixHex(%q, %q, %q) returned error: %v", tt.start, tt.end, tt.amount, err)
			}
			if got != tt.want {
				t.Fatalf("MixHex(%q, %q, %q) = %q, want %q", tt.start, tt.end, tt.amount, got, tt.want)
			}
		})
	}

	invalid := []struct {
		start  string
		end    string
		amount string
	}{
		{"#12345", "#000000", "50%"},
		{"#gggggg", "#000000", "50%"},
		{"ff0000", "#0000ff", "50%"},
		{"#000000", "zzzzzz", "50%"},
		{"#000000", "#ffffff", ""},
		{"#000000", "#ffffff", "abc"},
		{"#000000", "#ffffff", "10%%"},
	}

	for _, tc := range invalid {
		if got, err := MixHex(tc.start, tc.end, tc.amount); err == nil {
			t.Errorf("MixHex(%q, %q, %q) = %q, want error", tc.start, tc.end, tc.amount, got)
		}
	}
}

func TestHexToRGB(t *testing.T) {
	tests := []struct {
		hex  string
		want string
	}{
		{"#1e1e2e", "30,30,46"},
		{"#000000", "0,0,0"},
		{"#ffffff", "255,255,255"},
		{"#FFFFFF", "255,255,255"},
		{"#7aa2f7", "122,162,247"},
	}
	for _, tt := range tests {
		got, err := HexToRGB(tt.hex)
		if err != nil {
			t.Fatalf("HexToRGB(%q) returned error: %v", tt.hex, err)
		}
		if got != tt.want {
			t.Fatalf("HexToRGB(%q) = %q, want %q", tt.hex, got, tt.want)
		}
	}

	for _, hex := range []string{"", "#12345", "1e1e2e", "#gggggg", "#1234567"} {
		if got, err := HexToRGB(hex); err == nil {
			t.Errorf("HexToRGB(%q) = %q, want error", hex, got)
		}
	}
}

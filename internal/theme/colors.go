// Package theme implements the pure-Go Omarchy theme engine: colors.toml
// parsing, palette derivation, and template rendering.
package theme

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var (
	validKeyPattern   = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
	validValuePattern = regexp.MustCompile(`^[A-Za-z0-9#(),._+/% -]*$`)
)

// Warning describes a non-fatal parse rejection of a colors.toml entry.
type Warning struct {
	Key    string
	Reason string
}

// Palette holds the literal and resolved views of a theme palette.
type Palette struct {
	Raw      map[string]string // keys literally present in colors.toml
	Resolved map[string]string // full resolved palette after alias/derivation cascade
	Mode     string            // "dark" or "light"
}

// ParseColors parses Omarchy colors.toml line syntax (single/double quoted values ignoring
// inline comments, trimmed unquoted values). Rejects keys outside ^[A-Za-z0-9_-]+$ and
// values outside ^[A-Za-z0-9#(),._+/% -]*$ with non-fatal Warnings (never silent drops).
func ParseColors(r io.Reader) (raw map[string]string, warnings []Warning, err error) {
	if r == nil {
		return nil, nil, errors.New("parse colors: nil reader")
	}

	raw = make(map[string]string)
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSuffix(scanner.Text(), "\r")
		key, value := splitColorLine(line)
		if key == "" || strings.HasPrefix(key, "#") {
			continue
		}
		if !validKeyPattern.MatchString(key) {
			warnings = append(warnings, Warning{
				Key:    key,
				Reason: "unsupported characters in key",
			})
			continue
		}
		if !validValuePattern.MatchString(value) {
			warnings = append(warnings, Warning{
				Key:    key,
				Reason: "unsupported characters in value",
			})
			continue
		}
		raw[key] = value
	}
	if err := scanner.Err(); err != nil {
		return raw, warnings, err
	}
	return raw, warnings, nil
}

func splitColorLine(line string) (key, value string) {
	rawKey, rawValue, _ := strings.Cut(line, "=")
	key = strings.Map(func(r rune) rune {
		if r == ' ' || r == '"' || r == '\'' {
			return -1
		}
		return r
	}, rawKey)
	value = parseColorValue(rawValue)
	return key, value
}

func parseColorValue(value string) string {
	if i := strings.IndexAny(value, "\"'"); i >= 0 {
		rest := value[i+1:]
		if j := strings.IndexAny(rest, "\"'"); j >= 0 {
			rest = rest[:j]
		}
		return rest
	}
	return strings.TrimSpace(value)
}

// ResolvePalette reads colors.toml from themeDir (plus optional light.mode sibling) and
// runs the full omarchy-theme-color v4.6.3 derivation cascade.
func ResolvePalette(themeDir string) (Palette, []Warning, error) {
	colorsPath := filepath.Join(themeDir, "colors.toml")
	data, err := os.ReadFile(colorsPath)
	if err != nil {
		return Palette{}, nil, fmt.Errorf("read %s: %w", colorsPath, err)
	}
	raw, warnings, err := ParseColors(bytes.NewReader(data))
	if err != nil {
		return Palette{}, warnings, fmt.Errorf("parse %s: %w", colorsPath, err)
	}

	hasLightMode := false
	if info, err := os.Stat(filepath.Join(themeDir, "light.mode")); err == nil && info.Mode().IsRegular() {
		hasLightMode = true
	}
	return ResolvePaletteFromRaw(raw, hasLightMode), warnings, nil
}

// ResolvePaletteFromRaw resolves a pre-parsed raw map; hasLightMode indicates a light.mode sibling file.
func ResolvePaletteFromRaw(raw map[string]string, hasLightMode bool) Palette {
	rawCopy := make(map[string]string, len(raw))
	resolved := make(map[string]string, len(raw)+32)
	for key, value := range raw {
		rawCopy[key] = value
		resolved[key] = value
	}

	alias := func(dst, src string) {
		if resolved[dst] == "" {
			resolved[dst] = resolved[src]
		}
	}
	aliasChain := func(dst string, srcs ...string) {
		if resolved[dst] != "" {
			return
		}
		for _, src := range srcs {
			if value := resolved[src]; value != "" {
				resolved[dst] = value
				return
			}
		}
		resolved[dst] = ""
	}

	legacyPaletteAlias := [][2]string{
		{"background", "bg"},
		{"dark_background", "dark_bg"},
		{"darker_background", "darker_bg"},
		{"lighter_background", "lighter_bg"},
		{"foreground", "fg"},
		{"dark_foreground", "dark_fg"},
		{"light_foreground", "light_fg"},
		{"bright_foreground", "bright_fg"},
	}

	// 1. Legacy short names -> canonical.
	for _, pair := range legacyPaletteAlias {
		alias(pair[0], pair[1])
	}

	// 2. Primary ANSI sync.
	alias("background", "color0")
	alias("foreground", "color7")
	if resolved["background"] != "" {
		resolved["color0"] = resolved["background"]
	}
	if resolved["foreground"] != "" {
		resolved["color7"] = resolved["foreground"]
	}

	// 3. Legacy ANSI -> semantic.
	legacyAnsiAlias := [][2]string{
		{"red", "color1"},
		{"green", "color2"},
		{"yellow", "color3"},
		{"blue", "color4"},
		{"magenta", "color5"},
		{"cyan", "color6"},
		{"bright_red", "color9"},
		{"bright_green", "color10"},
		{"bright_yellow", "color11"},
		{"bright_blue", "color12"},
		{"bright_magenta", "color13"},
		{"bright_cyan", "color14"},
	}
	for _, pair := range legacyAnsiAlias {
		alias(pair[0], pair[1])
	}
	alias("magenta", "purple")
	alias("bright_magenta", "bright_purple")

	// 4. Derived UI tokens.
	aliasChain("light_foreground", "color7", "foreground")
	aliasChain("bright_foreground", "color15", "foreground")
	resolved["cursor"] = resolved["bright_foreground"]
	aliasChain("lighter_background", "color0", "background")
	aliasChain("dark_foreground", "color8", "foreground")
	aliasChain("muted", "color8", "dark_foreground")
	aliasChain("selection", "selection_background", "color8", "color0", "background")
	alias("selection_background", "selection")
	aliasChain("selection_foreground", "bright_foreground")
	aliasChain("orange", "yellow")
	if resolved["brown"] == "" {
		resolved["brown"] = mixHexLenient(resolved["orange"], "#000000", "50%")
	}

	// 5. Auto-derived shades (only when unset).
	if resolved["dark_background"] == "" {
		resolved["dark_background"] = mixHexLenient(resolved["background"], "#000000", "25%")
	}
	if resolved["darker_background"] == "" {
		resolved["darker_background"] = mixHexLenient(resolved["background"], "#000000", "50%")
	}
	brightDerivations := [][2]string{
		{"red", "bright_red"},
		{"yellow", "bright_yellow"},
		{"green", "bright_green"},
		{"cyan", "bright_cyan"},
		{"blue", "bright_blue"},
		{"magenta", "bright_magenta"},
	}
	for _, pair := range brightDerivations {
		if resolved[pair[1]] == "" {
			resolved[pair[1]] = mixHexLenient(resolved[pair[0]], "#ffffff", "20%")
		}
	}
	alias("purple", "magenta")
	alias("bright_purple", "bright_magenta")

	// 6. Reverse ANSI color0..color15 & accent.
	ansiAlias := [][2]string{
		{"color0", "background"},
		{"color1", "red"},
		{"color2", "green"},
		{"color3", "yellow"},
		{"color4", "blue"},
		{"color5", "magenta"},
		{"color6", "cyan"},
		{"color7", "foreground"},
		{"color8", "muted"},
		{"color9", "bright_red"},
		{"color10", "bright_green"},
		{"color11", "bright_yellow"},
		{"color12", "bright_blue"},
		{"color13", "bright_magenta"},
		{"color14", "bright_cyan"},
		{"color15", "bright_foreground"},
	}
	for _, pair := range ansiAlias {
		alias(pair[0], pair[1])
	}
	alias("accent", "color4")
	for _, pair := range legacyPaletteAlias {
		if resolved[pair[0]] != "" {
			resolved[pair[1]] = resolved[pair[0]]
		}
	}

	// 7. Theme mode precedence.
	mode := resolved["mode"]
	if mode == "" {
		mode = resolved["theme_type"]
	}
	if mode == "" {
		switch {
		case hasLightMode:
			mode = "light"
		default:
			if r, g, b, err := parseStrictHex(resolved["background"]); err == nil && r+g+b > 382 {
				mode = "light"
			} else {
				mode = "dark"
			}
		}
	}
	resolved["mode"] = mode
	resolved["theme_type"] = mode

	return Palette{Raw: rawCopy, Resolved: resolved, Mode: mode}
}

// MixHex blends start and end (#RRGGBB) by amount ("34%", "0.34", "34").
// Clamps to [0, 1] and rounds half-up matching upstream awk int(x + 0.5) / bash rounding.
func MixHex(start, end, amount string) (string, error) {
	startR, startG, startB, err := parseStrictHex(start)
	if err != nil {
		return "", err
	}
	endR, endG, endB, err := parseStrictHex(end)
	if err != nil {
		return "", err
	}
	scaled, err := parseAmountScaled(amount)
	if err != nil {
		return "", err
	}
	return mixRGB(startR, startG, startB, endR, endG, endB, scaled), nil
}

// HexToRGB converts "#1e1e2e" -> "30,30,46".
func HexToRGB(hex string) (string, error) {
	r, g, b, err := parseStrictHex(hex)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%d,%d,%d", r, g, b), nil
}

func mixHexLenient(start, end, amount string) string {
	startR, startG, startB, ok := parseFlexibleHex(start)
	if !ok {
		startR, startG, startB = 0, 0, 0
	}
	endR, endG, endB, ok := parseFlexibleHex(end)
	if !ok {
		endR, endG, endB = 0, 0, 0
	}
	scaled, err := parseAmountScaled(amount)
	if err != nil {
		scaled = 0
	}
	return mixRGB(startR, startG, startB, endR, endG, endB, scaled)
}

func mixRGB(startR, startG, startB, endR, endG, endB, scaled int) string {
	r := (startR*(10000-scaled) + endR*scaled + 5000) / 10000
	g := (startG*(10000-scaled) + endG*scaled + 5000) / 10000
	b := (startB*(10000-scaled) + endB*scaled + 5000) / 10000
	return fmt.Sprintf("#%02x%02x%02x", r, g, b)
}

func parseStrictHex(value string) (r, g, b int, err error) {
	if len(value) != 7 || value[0] != '#' {
		return 0, 0, 0, fmt.Errorf("invalid hex color %q", value)
	}
	r, g, b, ok := parseHexDigits(value[1:])
	if !ok {
		return 0, 0, 0, fmt.Errorf("invalid hex color %q", value)
	}
	return r, g, b, nil
}

func parseFlexibleHex(value string) (r, g, b int, ok bool) {
	value = strings.TrimPrefix(value, "#")
	if len(value) != 6 {
		return 0, 0, 0, false
	}
	return parseHexDigits(value)
}

func parseHexDigits(digits string) (r, g, b int, ok bool) {
	if len(digits) != 6 {
		return 0, 0, 0, false
	}
	channels := [3]int{}
	for i := 0; i < 3; i++ {
		hi, okHi := hexNibble(digits[i*2])
		lo, okLo := hexNibble(digits[i*2+1])
		if !okHi || !okLo {
			return 0, 0, 0, false
		}
		channels[i] = hi*16 + lo
	}
	return channels[0], channels[1], channels[2], true
}

func hexNibble(c byte) (int, bool) {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0'), true
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10, true
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10, true
	default:
		return 0, false
	}
}

// parseAmountScaled returns the blend amount as an integer in [0, 10000],
// matching omarchy-theme-color's bash amount parsing and clamping.
func parseAmountScaled(amount string) (int, error) {
	if amount == "" {
		return 0, fmt.Errorf("invalid mix amount %q", amount)
	}
	body := amount
	isPercent := strings.HasSuffix(body, "%")
	if isPercent {
		body = strings.TrimSuffix(body, "%")
	}
	if body == "" {
		return 0, fmt.Errorf("invalid mix amount %q", amount)
	}

	negative := false
	switch body[0] {
	case '-':
		negative = true
		body = body[1:]
	case '+':
		body = body[1:]
	}
	if body == "" {
		return 0, fmt.Errorf("invalid mix amount %q", amount)
	}

	intPart := body
	fracPart := ""
	hasDot := false
	if dot := strings.IndexByte(body, '.'); dot >= 0 {
		hasDot = true
		intPart = body[:dot]
		fracPart = body[dot+1:]
	}
	if intPart == "" && fracPart == "" {
		return 0, fmt.Errorf("invalid mix amount %q", amount)
	}
	if !allDigits(intPart) || !allDigits(fracPart) {
		return 0, fmt.Errorf("invalid mix amount %q", amount)
	}
	if negative {
		return 0, nil
	}
	trimmedIntPart := strings.TrimLeft(intPart, "0")
	if len(trimmedIntPart) >= 3 {
		return 10000, nil
	}

	intValue := 0
	if trimmedIntPart != "" {
		parsed, err := strconv.Atoi(trimmedIntPart)
		if err != nil {
			return 0, fmt.Errorf("invalid mix amount %q: %w", amount, err)
		}
		intValue = parsed
	}

	var scaled int
	switch {
	case isPercent:
		scaled = intValue*100 + fractionValue(fracPart, 2)
	case hasDot:
		scaled = intValue*10000 + fractionValue(fracPart, 4)
		if scaled > 10000 {
			scaled /= 100
		}
	default:
		scaled = intValue * 100
		if scaled == 100 {
			scaled = 10000
		}
	}
	if scaled < 0 {
		scaled = 0
	}
	if scaled > 10000 {
		scaled = 10000
	}
	return scaled, nil
}

func allDigits(value string) bool {
	for i := 0; i < len(value); i++ {
		if value[i] < '0' || value[i] > '9' {
			return false
		}
	}
	return true
}

func fractionValue(frac string, digits int) int {
	if len(frac) > digits {
		frac = frac[:digits]
	}
	for len(frac) < digits {
		frac += "0"
	}
	if frac == "" {
		return 0
	}
	value, err := strconv.Atoi(frac)
	if err != nil {
		return 0
	}
	return value
}

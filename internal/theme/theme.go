// Package theme is the panel's colors. The default, terminal, draws with the sixteen colors of the terminal's own
// theme (Ghostty's `theme =`), so the panel changes with it, light or dark. A named theme brings its own exact
// colors, its background and its text included, whatever the terminal's theme is.
package theme

import (
	"fmt"
	"image/color"
	"math"
	"strconv"
)

// Color is a color of the terminal's palette (0-15), an exact one, or none: the zero Color leaves the terminal's own.
type Color struct {
	kind    uint8 // 0 none, 1 palette, 2 exact
	n       uint8
	r, g, b uint8
}

const (
	none = iota
	palette
	exact
)

// ANSI is color n (0-15) of the terminal's palette.
func ANSI(n uint8) Color { return Color{kind: palette, n: n % 16} }

// Hex is the exact color #rrggbb. It panics on anything else: the themes are written in this file.
func Hex(s string) Color {
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if len(s) != 7 || s[0] != '#' || err != nil {
		panic("theme: not a #rrggbb color: " + s)
	}
	return Color{kind: exact, r: uint8(v >> 16), g: uint8(v >> 8), b: uint8(v)}
}

func rgb(r, g, b uint8) Color { return Color{kind: exact, r: r, g: g, b: b} }

// IsZero is true when the color is none.
func (c Color) IsZero() bool { return c.kind == none }

// FG is the SGR parameters that draw text in the color; "" for none.
func (c Color) FG() string { return c.sgr(30, 90, 38) }

// BG is the SGR parameters that draw the background in the color; "" for none.
func (c Color) BG() string { return c.sgr(40, 100, 48) }

func (c Color) sgr(base, bright, extended int) string {
	switch {
	case c.kind == palette && c.n < 8:
		return strconv.Itoa(base + int(c.n))
	case c.kind == palette:
		return strconv.Itoa(bright + int(c.n) - 8)
	case c.kind == exact:
		return fmt.Sprintf("%d;2;%d;%d;%d", extended, c.r, c.g, c.b)
	}
	return ""
}

// RGBA is the exact color, for the terminal's default colors; nil for a palette color or none.
func (c Color) RGBA() color.Color {
	if c.kind != exact {
		return nil
	}
	return color.RGBA{R: c.r, G: c.g, B: c.b, A: 0xff}
}

func (c Color) String() string {
	if c.kind == palette {
		return fmt.Sprintf("palette %d", c.n)
	}
	return fmt.Sprintf("#%02x%02x%02x", c.r, c.g, c.b)
}

// Theme is the color of each thing the panel draws.
type Theme struct {
	Name  string // what IROOST_COLORS and the menu call it
	Title string // what the menu shows
	// Fg and Bg are the panel's text and background. None: the terminal's.
	Fg, Bg Color
	// The colors of the text styles.
	Dim, Cyan, Yellow, Green, Red, White Color
	// Selection is the highlighted row's background. None: the row is drawn in reverse video.
	Selection Color
	// Rule is the lines between the sections; Track is the music bar's part still to play.
	Rule, Track Color
}

// Terminal is the terminal's own colors: the default.
var Terminal = Theme{Name: "terminal", Title: "terminal's own colors (follows Ghostty's theme)",
	Dim: ANSI(8), Cyan: ANSI(6), Yellow: ANSI(3), Green: ANSI(2), Red: ANSI(1), White: ANSI(7), Rule: ANSI(8), Track: ANSI(8)}

// named builds a theme with every color exact, in the order of Theme's fields.
func named(name, title, fg, bg, dim, cyan, yellow, green, red, white, selection, rule string) Theme {
	return Theme{Name: name, Title: title, Fg: Hex(fg), Bg: Hex(bg), Dim: Hex(dim), Cyan: Hex(cyan), Yellow: Hex(yellow),
		Green: Hex(green), Red: Hex(red), White: Hex(white), Selection: Hex(selection), Rule: Hex(rule), Track: Hex(rule)}
}

// All are the themes, the default first.
var All = []Theme{
	Terminal,
	//    name                title                          fg         bg         dim        cyan       yellow     green      red        white      selection  rule
	named("tokyo-night", "Tokyo Night", "#c0caf5", "#1a1b26", "#737aa2", "#7dcfff", "#e0af68", "#9ece6a", "#f7768e", "#a9b1d6", "#283457", "#3b4261"),
	named("tokyo-night-day", "Tokyo Night Day (light)", "#2c4f9e", "#e1e2e7", "#6172b0", "#007197", "#8c6c3e", "#587539", "#c64343", "#2c4f9e", "#d3d6e4", "#a8aecb"),
	named("monokai", "Monokai", "#f8f8f2", "#272822", "#90908a", "#66d9ef", "#e6db74", "#a6e22e", "#f92672", "#f8f8f2", "#49483e", "#3e3d32"),
	named("monokai-pro", "Monokai Pro", "#fcfcfa", "#2d2a2e", "#939293", "#78dce8", "#ffd866", "#a9dc76", "#ff6188", "#fcfcfa", "#403e41", "#5b595c"),
	named("monokai-light", "Monokai Pro Light", "#29242a", "#faf4f2", "#8a8587", "#1c8ca8", "#cc7a0a", "#269d69", "#e14775", "#29242a", "#e6dedc", "#d3cdcc"),
	named("catppuccin-mocha", "Catppuccin Mocha", "#cdd6f4", "#1e1e2e", "#9399b2", "#89dceb", "#f9e2af", "#a6e3a1", "#f38ba8", "#bac2de", "#313244", "#45475a"),
	named("catppuccin-latte", "Catppuccin Latte (light)", "#4c4f69", "#eff1f5", "#7c7f93", "#04a5e5", "#df8e1d", "#40a02b", "#d20f39", "#5c5f77", "#ccd0da", "#bcc0cc"),
	named("gruvbox-dark", "Gruvbox Dark", "#ebdbb2", "#282828", "#a89984", "#8ec07c", "#fabd2f", "#b8bb26", "#fb4934", "#d5c4a1", "#3c3836", "#504945"),
	named("gruvbox-light", "Gruvbox Light", "#3c3836", "#fbf1c7", "#7c6f64", "#427b58", "#b57614", "#79740e", "#9d0006", "#504945", "#ebdbb2", "#d5c4a1"),
	named("nord", "Nord", "#d8dee9", "#2e3440", "#8891a3", "#88c0d0", "#ebcb8b", "#a3be8c", "#bf616a", "#e5e9f0", "#3b4252", "#434c5e"),
	named("dracula", "Dracula", "#f8f8f2", "#282a36", "#8a93c2", "#8be9fd", "#f1fa8c", "#50fa7b", "#ff5555", "#f8f8f2", "#44475a", "#44475a"),
}

// Named is the theme called name.
func Named(name string) (Theme, bool) {
	for _, t := range All {
		if t.Name == name {
			return t, true
		}
	}
	return Theme{}, false
}

// On is the theme on a terminal whose background is bg, nil when the terminal did not say. The terminal's own colors
// get a highlight tinted from it: a little lighter on a dark background, a little darker on a light one. A theme
// with a highlight of its own keeps it.
func (t Theme) On(bg color.Color) Theme {
	if !t.Selection.IsZero() || bg == nil {
		return t
	}
	r, g, b, _ := bg.RGBA()
	base := rgb(uint8(r>>8), uint8(g>>8), uint8(b>>8))
	if luminance(base) < 0.5 {
		t.Selection = mix(base, rgb(0xff, 0xff, 0xff), 0.14)
	} else {
		t.Selection = mix(base, rgb(0, 0, 0), 0.10)
	}
	return t
}

func mix(a, b Color, f float64) Color {
	m := func(x, y uint8) uint8 { return uint8(math.Round(float64(x) + (float64(y)-float64(x))*f)) }
	return rgb(m(a.r, b.r), m(a.g, b.g), m(a.b, b.b))
}

// luminance is the color's relative luminance (WCAG), 0 black to 1 white.
func luminance(c Color) float64 {
	lin := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= 0.03928 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c.r) + 0.7152*lin(c.g) + 0.0722*lin(c.b)
}

// contrast is the WCAG contrast ratio of two exact colors, 1 to 21.
func contrast(a, b Color) float64 {
	la, lb := luminance(a), luminance(b)
	return (max(la, lb) + 0.05) / (min(la, lb) + 0.05)
}

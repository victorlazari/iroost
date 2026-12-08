package theme

import (
	"image/color"
	"math"
	"strings"
	"testing"
)

func TestTerminalUsesTheTerminalsOwnColors(t *testing.T) {
	for role, want := range map[string]string{
		"dim": Terminal.Dim.FG(), "cyan": Terminal.Cyan.FG(), "yellow": Terminal.Yellow.FG(),
		"green": Terminal.Green.FG(), "red": Terminal.Red.FG(), "white": Terminal.White.FG(), "rule": Terminal.Rule.FG(),
	} {
		got := map[string]string{"dim": "90", "cyan": "36", "yellow": "33", "green": "32", "red": "31", "white": "37", "rule": "90"}[role]
		if want != got {
			t.Errorf("%s: %q, want %q", role, want, got)
		}
	}
	if !Terminal.Selection.IsZero() || !Terminal.Bg.IsZero() || !Terminal.Fg.IsZero() {
		t.Fatal("the terminal theme must leave the background, the text and the highlight to the terminal")
	}
}

func TestHexIsTrueColor(t *testing.T) {
	c := Hex("#1a1b26")
	if c.FG() != "38;2;26;27;38" || c.BG() != "48;2;26;27;38" {
		t.Fatalf("FG %q BG %q", c.FG(), c.BG())
	}
	r, g, b, _ := c.RGBA().RGBA()
	if r>>8 != 26 || g>>8 != 27 || b>>8 != 38 {
		t.Fatalf("RGBA %d %d %d", r>>8, g>>8, b>>8)
	}
}

func TestHexRefusesAnythingButRRGGBB(t *testing.T) {
	for _, bad := range []string{"#12345", "1a1b26x", "#zzzzzz", "#1a1b2600"} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("Hex(%q) did not panic", bad)
				}
			}()
			Hex(bad)
		}()
	}
}

func TestBrightANSIColorsUseTheBrightCodes(t *testing.T) {
	if ANSI(8).FG() != "90" || ANSI(15).FG() != "97" || ANSI(8).BG() != "100" || ANSI(1).BG() != "41" {
		t.Fatal(ANSI(8).FG(), ANSI(15).FG(), ANSI(8).BG(), ANSI(1).BG())
	}
}

func TestZeroColorPaintsNothing(t *testing.T) {
	var c Color
	if c.FG() != "" || c.BG() != "" || c.RGBA() != nil {
		t.Fatal("a zero color must leave the terminal's own")
	}
}

func TestNamedFindsEveryBuiltInAndOnlyThem(t *testing.T) {
	for _, th := range All {
		got, ok := Named(th.Name)
		if !ok || got.Name != th.Name {
			t.Errorf("Named(%q) = %q, %v", th.Name, got.Name, ok)
		}
	}
	for _, name := range []string{"", "nope", "Tokyo-Night"} {
		if _, ok := Named(name); ok {
			t.Errorf("Named(%q) found a theme", name)
		}
	}
}

func TestEveryNamedThemeIsComplete(t *testing.T) {
	for _, th := range All[1:] {
		for role, c := range map[string]Color{"fg": th.Fg, "bg": th.Bg, "dim": th.Dim, "cyan": th.Cyan, "yellow": th.Yellow,
			"green": th.Green, "red": th.Red, "white": th.White, "selection": th.Selection, "rule": th.Rule, "track": th.Track} {
			if c.IsZero() {
				t.Errorf("%s has no %s", th.Name, role)
			}
		}
		if th.Title == "" || strings.ToLower(th.Name) != th.Name {
			t.Errorf("%q: a title, and a lowercase name", th.Name)
		}
	}
	if All[0].Name != Terminal.Name {
		t.Fatal("the terminal's own colors come first: they are the default")
	}
}

// The text of a named theme must read on its background: the contrast of its plain text and of its dim text is
// checked, both on the background and on the highlight.
func TestNamedThemesKeepTheirTextReadable(t *testing.T) {
	for _, th := range All[1:] {
		for _, bg := range []Color{th.Bg, th.Selection} {
			if r := contrast(th.Fg, bg); r < 4.5 {
				t.Errorf("%s: text %.1f:1 on %s", th.Name, r, bg.BG())
			}
			if r := contrast(th.Dim, bg); r < 2.2 {
				t.Errorf("%s: dim text %.1f:1 on %s", th.Name, r, bg.BG())
			}
		}
	}
}

func TestOnTintsTheHighlightFromTheTerminalsBackground(t *testing.T) {
	dark := Terminal.On(color.RGBA{0x1a, 0x1b, 0x26, 0xff})
	light := Terminal.On(color.RGBA{0xfa, 0xf4, 0xf2, 0xff})
	if dark.Selection.IsZero() || light.Selection.IsZero() {
		t.Fatal("a known background gives the highlight a color")
	}
	if luminance(dark.Selection) <= luminance(Hex("#1a1b26")) {
		t.Error("on a dark background the highlight is lighter")
	}
	if luminance(light.Selection) >= luminance(Hex("#faf4f2")) {
		t.Error("on a light background the highlight is darker")
	}
	if Terminal.On(nil).Selection != Terminal.Selection {
		t.Error("an unknown background leaves the highlight as it was")
	}
	named, _ := Named("tokyo-night")
	if named.On(color.RGBA{0xff, 0xff, 0xff, 0xff}) != named {
		t.Error("a named theme keeps its own highlight")
	}
}

func TestTheTintIsExact(t *testing.T) {
	if got := Terminal.On(color.RGBA{0x1a, 0x1b, 0x26, 0xff}).Selection; got != Hex("#3a3b44") {
		t.Errorf("dark: %s, want 14%% toward white", got.BG())
	}
	if got := Terminal.On(color.RGBA{0xfa, 0xf4, 0xf2, 0xff}).Selection; got != Hex("#e1dcda") {
		t.Errorf("light: %s, want 10%% toward black", got.BG())
	}
	// Mid grey #777777 is darker than half (luminance 0.18): it is lightened.
	if got := Terminal.On(color.RGBA{0x77, 0x77, 0x77, 0xff}).Selection; got != Hex("#8a8a8a") {
		t.Errorf("mid grey: %s", got.BG())
	}
}

func TestLuminanceAndContrastAreWCAGs(t *testing.T) {
	white, black := Hex("#ffffff"), Hex("#000000")
	if luminance(white) != 1 || luminance(black) != 0 {
		t.Fatal(luminance(white), luminance(black))
	}
	if r := contrast(black, white); r != 21 || contrast(white, black) != r {
		t.Fatal(r)
	}
	// #767676 is WCAG's darkest grey that reads at 4.5:1 on white; #777777 is just under.
	if contrast(Hex("#767676"), white) < 4.5 || contrast(Hex("#777777"), white) >= 4.5 {
		t.Fatal(contrast(Hex("#767676"), white), contrast(Hex("#777777"), white))
	}
	// The linear part of the curve: a channel at or under 10 (0.039) is divided, not raised.
	if l := luminance(Hex("#0a0a0a")); math.Abs(l-0.0030353) > 1e-6 {
		t.Fatal(l)
	}
}

func TestEveryNamedThemeHasAFullPalette(t *testing.T) {
	for _, th := range All[1:] {
		for i, c := range th.Palette {
			if c.IsZero() {
				t.Errorf("%s: no color %d", th.Name, i)
			}
		}
	}
	var none [16]Color
	if Terminal.Palette != none {
		t.Fatal("the terminal's own theme keeps the terminal's palette")
	}
}

func TestPaneIsWhatTmuxIsToldForASessionsPane(t *testing.T) {
	tn, _ := Named("tokyo-night")
	style, palette := tn.Pane()
	if style != "bg=#1a1b26,fg=#c0caf5" {
		t.Errorf("style %q", style)
	}
	if !strings.HasPrefix(palette, "#15161e #f7768e #9ece6a") || len(strings.Fields(palette)) != 16 {
		t.Errorf("palette %q", palette)
	}
	if style, palette := Terminal.Pane(); style != "-" || palette != "-" {
		t.Errorf("the terminal's own theme gives the panes their own colors back: %q %q", style, palette)
	}
}

package render

import (
	"image/color"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/victorlazari/iroost/internal/theme"
)

func themedList() List {
	return List{Summary: "2 sessions", Items: []Item{
		{Key: "p/", Lines: []Line{{{Text: "personal", Style: Bold}, {Text: " local", Style: Dim}}}},
		{Key: "p/a", Lines: []Line{{{Text: "daily "}, {Text: "opus", Style: Cyan}}}},
	}}
}

func TestANamedThemeDrawsWithItsOwnColors(t *testing.T) {
	tn, _ := theme.Named("tokyo-night")
	f := themedList().Frame(View{Width: 30, Height: 12, Selected: 1, Theme: tn, Music: &Music{Name: "x", Dur: 10, Pos: 5}})
	all := strings.Join(f.Lines, "\n")
	for what, code := range map[string]string{"rule": tn.Rule.FG(), "dim": tn.Dim.FG(), "cyan": tn.Cyan.FG(),
		"highlight": tn.Selection.BG(), "pointer": tn.Yellow.FG(), "track": tn.Track.FG()} {
		if !strings.Contains(all, code) {
			t.Errorf("no %s (%s) in the frame", what, code)
		}
	}
	for _, fixed := range []string{"48;5;236", "38;5;238", "\x1b[90m", "\x1b[36m"} {
		if strings.Contains(all, fixed) {
			t.Errorf("a fixed color %q is left in a themed frame", fixed)
		}
	}
}

func TestTheOverlayDrawsWithTheTheme(t *testing.T) {
	tn, _ := theme.Named("monokai-light")
	o := Overlay{Title: []string{" menu"}, Choices: []Choice{{ID: "a", Line: Line{{Text: "one"}}}, {ID: "b", Line: Line{{Text: "two", Style: Red}}}},
		Selected: 0, Theme: tn}
	all := strings.Join(o.Frame(30, 6).Lines, "\n")
	for _, code := range []string{tn.Rule.FG(), tn.Selection.BG(), tn.Red.FG()} {
		if !strings.Contains(all, code) {
			t.Errorf("no %s in the overlay", code)
		}
	}
}

// Without a highlight color (the terminal's own theme, its background not known yet), the highlighted row is drawn
// in reverse video, which reads on any theme, light or dark: never on a fixed dark grey.
func TestTheTerminalsHighlightIsReverseVideoUntilItsBackgroundIsKnown(t *testing.T) {
	f := themedList().Frame(View{Width: 30, Height: 6, Selected: 1})
	sel := f.Lines[3]
	if strings.Contains(sel, "236") || !strings.Contains(sel, "7m") {
		t.Fatalf("%q", sel)
	}
	if got := ansi.Strip(sel); !strings.HasPrefix(got, "▌ daily opus") || ansi.StringWidth(sel) != 30 {
		t.Fatalf("%q (%d cells)", got, ansi.StringWidth(sel))
	}
	tinted := theme.Terminal.On(color.RGBA{0x1a, 0x1b, 0x26, 0xff})
	f = themedList().Frame(View{Width: 30, Height: 6, Selected: 1, Theme: tinted})
	if !strings.Contains(f.Lines[3], tinted.Selection.BG()) || strings.Contains(f.Lines[3], ";7m") {
		t.Fatalf("%q", f.Lines[3])
	}
}

func TestSampleDrawsACardInTheTheme(t *testing.T) {
	tn, _ := theme.Named("tokyo-night")
	s := Sample(tn, 40)
	if len(s) != 2 || ansi.StringWidth(s[0]) != 38 {
		t.Fatalf("%q", s)
	}
	if !strings.HasPrefix(ansi.Strip(s[0]), "▌ daily  opus · 4m") || !strings.Contains(s[0], tn.Selection.BG()) {
		t.Errorf("the card, highlighted: %q", s[0])
	}
	for _, c := range []string{tn.Green.FG(), "1;" + tn.Yellow.FG(), tn.Red.FG(), tn.Dim.FG()} {
		if !strings.Contains(s[1], c) {
			t.Errorf("no %s in %q", c, s[1])
		}
	}
	if got := ansi.Strip(Sample(theme.Theme{}, 40)[1]); got != "  ✓ done  ❯ asks  ✕ ended  · idle" {
		t.Errorf("the zero theme is the terminal's: %q", got)
	}
}

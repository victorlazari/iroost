package panel

import (
	"image/color"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/victorlazari/iroost/internal/theme"
)

// rowWith is the raw line, colors included, that holds text.
func (h *harness) rowWith(text string) string {
	h.t.Helper()
	return strings.Split(h.m.View().Content, "\n")[h.lineOf(text)]
}

func TestThePanelStartsInTheTerminalsOwnColorsAndTintsItsHighlight(t *testing.T) {
	h, _ := open(t, nil)
	if h.bgAsks != 1 {
		t.Fatalf("the panel asks the terminal for its background once, at the start: %d", h.bgAsks)
	}
	v := h.m.View()
	if v.BackgroundColor != nil || v.ForegroundColor != nil {
		t.Fatal("the terminal's own theme leaves its background and its text alone")
	}
	sel := h.highlighted()
	if !strings.Contains(h.rowWith(sel), "\x1b[7m") {
		t.Fatalf("before the background is known, the highlight is reverse video: %q", h.rowWith(sel))
	}
	h.send(tea.BackgroundColorMsg{Color: color.RGBA{0x1a, 0x1b, 0x26, 0xff}})
	tint := theme.Terminal.On(color.RGBA{0x1a, 0x1b, 0x26, 0xff}).Selection.BG()
	if !strings.Contains(h.rowWith(sel), tint) {
		t.Fatalf("the highlight is tinted from the terminal's background (%s): %q", tint, h.rowWith(sel))
	}
}

func TestASavedThemePaintsThePanelsBackgroundAndText(t *testing.T) {
	h, _ := open(t, func(w *fakeWorld) { w.colors = Colors{Name: "tokyo-night"} })
	tn, _ := theme.Named("tokyo-night")
	v := h.m.View()
	if v.BackgroundColor != tn.Bg.RGBA() || v.ForegroundColor != tn.Fg.RGBA() {
		t.Fatalf("bg %v fg %v", v.BackgroundColor, v.ForegroundColor)
	}
	h.send(tea.BackgroundColorMsg{Color: color.White}) // its own background, read back: changes nothing
	if row := h.rowWith(h.highlighted()); !strings.Contains(row, tn.Selection.BG()) {
		t.Fatalf("%q", row)
	}
}

func TestAnUnknownThemeIsTheTerminalsOwn(t *testing.T) {
	h, _ := open(t, func(w *fakeWorld) { w.colors = Colors{Name: "nope"} })
	if h.m.View().BackgroundColor != nil {
		t.Fatal("a theme that does not exist paints nothing")
	}
}

func TestTheColorsMenuSwitchesThemeAtOnceAndKeepsIt(t *testing.T) {
	h, w := open(t, nil)
	h.click("≡ menu", tea.MouseLeft)
	if !strings.Contains(h.screen(), "🎨 color theme: terminal") {
		t.Fatalf("%s", h.screen())
	}
	h.choose("colors")
	golden(t, "menu-colors.txt", h)
	if got := strings.Join(h.choices(), " "); !strings.HasPrefix(got, "terminal tokyo-night tokyo-night-day monokai") ||
		!strings.HasSuffix(got, "cancel") {
		t.Fatalf("%s", got)
	}
	h.choose("cancel")
	if len(w.colorSets) != 0 {
		t.Fatal("cancel keeps the theme")
	}
	h.click("≡ menu", tea.MouseLeft)
	h.choose("colors")
	h.choose("monokai-light")
	ml, _ := theme.Named("monokai-light")
	if strings.Join(w.colorSets, ",") != "monokai-light" || h.m.View().BackgroundColor != ml.Bg.RGBA() {
		t.Fatalf("saved %v, bg %v", w.colorSets, h.m.View().BackgroundColor)
	}
	if h.fire(askBgMsg{}) != 0 {
		t.Fatal("a named theme has its own background: the terminal is not asked for one")
	}
	asks := h.bgAsks
	h.click("≡ menu", tea.MouseLeft)
	h.choose("colors")
	h.choose("terminal")
	if h.bgAsks != asks || h.fire(askBgMsg{}) != 1 {
		t.Fatal("the terminal is asked once the named theme's background is gone, not before")
	}
	if h.m.View().BackgroundColor != nil || h.bgAsks != asks+1 {
		t.Fatalf("back to the terminal's colors, its background is asked again: bg %v, asks %d", h.m.View().BackgroundColor, h.bgAsks-asks)
	}
}

func TestTheShellsThemeWinsOverTheMenu(t *testing.T) {
	h, w := open(t, func(w *fakeWorld) { w.colors = Colors{Name: "nord", Forced: "nord"} })
	h.click("≡ menu", tea.MouseLeft)
	h.choose("colors")
	if !strings.Contains(h.title(), "IROOST_COLORS=nord") {
		t.Fatalf("%q", h.title())
	}
	h.choose("dracula")
	nord, _ := theme.Named("nord")
	if strings.Join(w.colorSets, ",") != "dracula" || h.m.View().BackgroundColor != nord.Bg.RGBA() {
		t.Fatalf("the choice is kept for later, the shell's theme stays: %v %v", w.colorSets, h.m.View().BackgroundColor)
	}
}

func TestTheColorsMenuPreviewsTheHighlightedTheme(t *testing.T) {
	h, w := open(t, nil)
	h.click("≡ menu", tea.MouseLeft)
	h.choose("colors")
	tn, _ := theme.Named("tokyo-night")
	h.key("down")
	if h.m.View().BackgroundColor != tn.Bg.RGBA() || !strings.Contains(h.m.View().Content, tn.Selection.BG()) {
		t.Fatalf("the highlighted theme is drawn: bg %v", h.m.View().BackgroundColor)
	}
	if !strings.Contains(h.screen(), "opus · 4m") || !strings.Contains(h.m.View().Content, tn.Cyan.FG()) {
		t.Fatalf("a sample card shows the theme's colors:\n%s", h.screen())
	}
	if len(w.colorSets) != 0 {
		t.Fatal("moving through the list saves nothing")
	}
	h.key("esc")
	if h.m.View().BackgroundColor != nil || len(w.colorSets) != 0 {
		t.Fatalf("esc goes back to the theme there was: %v %v", h.m.View().BackgroundColor, w.colorSets)
	}
	h.click("≡ menu", tea.MouseLeft)
	h.choose("colors")
	h.key("end") // cancel: no theme, the one there is shows
	if h.m.View().BackgroundColor != nil {
		t.Fatal("on cancel, the theme there is")
	}
}

package panel

import (
	"image/color"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/victorlazari/iroost/internal/render"
	"github.com/victorlazari/iroost/internal/theme"
)

// Colors is the panel's color theme.
type Colors struct {
	Name   string // a theme.All name; anything else is the terminal's own colors
	Forced string // IROOST_COLORS, when the shell sets it: it wins over the menu
}

type (
	colorsMsg Colors   // the theme, read again after the menu saved one
	askBgMsg  struct{} // time to ask the terminal for its background
)

// askBgAfter gives the terminal time to drop a named theme's background before it is asked for its own.
const askBgAfter = 150 * time.Millisecond

func (c colorsMsg) on(m *Model) tea.Cmd { return m.recolor(Colors(c)) }
func (askBgMsg) on(*Model) tea.Cmd      { return tea.RequestBackgroundColor }

// pick is the theme called name: the terminal's own colors when there is none by that name.
func pick(name string) theme.Theme {
	if t, ok := theme.Named(name); ok {
		return t
	}
	return theme.Terminal
}

// drawn is the theme drawn now: the one highlighted in the color theme menu while it is open (a preview: esc
// leaves it), else the chosen one.
func (m Model) drawn() theme.Theme {
	if ov := m.ov; ov != nil && ov.themes && ov.Selected < len(ov.Choices) {
		if t, ok := theme.Named(ov.Choices[ov.Selected].ID); ok {
			return t
		}
	}
	return m.colors
}

// palette is the theme drawn now, its highlight tinted from the terminal's background when known.
func (m Model) palette() theme.Theme { return m.drawn().On(m.termBg) }

// background keeps the terminal's background. Under a named theme the answer is that theme's own: it is left.
func (m *Model) background(c color.Color) {
	if m.colors.Name == theme.Terminal.Name {
		m.termBg = c
	}
}

// recolor switches to the theme c names. Back on the terminal's own colors, its background is asked again, once the
// named theme's is gone.
func (m *Model) recolor(c Colors) tea.Cmd {
	was := m.colors.Name
	m.colors = pick(c.Name)
	if m.colors.Name == was || m.colors.Name != theme.Terminal.Name {
		return nil
	}
	m.termBg = nil
	return m.opts.After(askBgAfter, askBgMsg{})
}

// colorsMenu picks the panel's color theme, for good: it changes at once.
func (m *Model) colorsMenu() tea.Cmd {
	c := m.world.Colors()
	title := "Color theme"
	if c.Forced != "" {
		title += " (IROOST_COLORS=" + c.Forced + " in your shell wins over this)"
	}
	var choices []render.Choice
	for _, t := range theme.All {
		mark := render.Span{Text: "  "}
		if t.Name == m.colors.Name {
			mark = render.Span{Text: "● ", Style: render.Green}
		}
		choices = append(choices, render.Choice{ID: t.Name, Line: render.Line{mark, {Text: t.Title}}})
	}
	width := m.width
	m.open(overlay{Overlay: render.Overlay{Title: []string{" " + title, " ↑ ↓ previews · enter keeps · esc goes back"},
		Choices: append(choices, cancelChoice)}, themes: true,
		preview: func(id string, _ int) []string {
			if t, ok := theme.Named(id); ok {
				return render.Sample(t, width)
			}
			return nil
		},
		done: func(m *Model, name string) tea.Cmd {
			if name == "cancel" {
				return nil
			}
			w := m.world
			return tea.Sequence(func() tea.Msg { w.SetColors(name); return nil }, func() tea.Msg { return colorsMsg(w.Colors()) })
		}})
	return nil
}

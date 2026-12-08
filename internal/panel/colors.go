package panel

import (
	"context"
	"image/color"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/victorlazari/iroost/internal/render"
	"github.com/victorlazari/iroost/internal/theme"
	"github.com/victorlazari/iroost/scripts"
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

// recolor switches to the theme c names, picked in the menu, and gives it to every session. Back on the terminal's
// own colors, its background is asked again, once the named theme's is gone.
func (m *Model) recolor(c Colors) tea.Cmd {
	was := m.colors.Name
	m.colors = pick(c.Name)
	m.painted = nil // a theme picked in the menu goes to every session, the one they have included
	cmds := []tea.Cmd{m.paintAll()}
	if m.colors.Name == theme.Terminal.Name && was != theme.Terminal.Name {
		m.termBg = nil
		cmds = append(cmds, m.opts.After(askBgAfter, askBgMsg{}))
	}
	return tea.Batch(cmds...)
}

// paintAll colors every listed session's panes with the chosen theme.
func (m *Model) paintAll() tea.Cmd {
	var cmds []tea.Cmd
	for _, name := range m.names {
		cmds = append(cmds, m.paint(name, true))
	}
	return tea.Batch(cmds...)
}

// paint colors the panes of a machine's sessions that do not have the chosen theme yet, in one run, so Claude Code
// and the rest draw in it too. The terminal's own theme gives them their own colors back only when picked (picked):
// a panel that never had a theme touches no session. A run that fails leaves them to the machine's next scan.
func (m *Model) paint(profileName string, picked bool) tea.Cmd {
	p, ok := m.profiles[profileName]
	if !ok || (m.colors.Bg.IsZero() && !picked) {
		return nil
	}
	names := m.unpainted(profileName)
	if len(names) == 0 {
		return nil
	}
	style, palette := m.colors.Pane()
	w, t := m.world, m.colors.Name
	return func() tea.Msg {
		if _, err := w.Run(context.Background(), p, scripts.PaneTheme, append([]string{style, palette}, names...)...); err != nil {
			return unpaintMsg{profile: profileName, theme: t, names: names}
		}
		return nil
	}
}

// unpainted are the machine's sessions without the chosen theme, marked as having it: a run is on its way.
func (m *Model) unpainted(profileName string) []string {
	if m.painted == nil {
		m.painted = map[string]string{}
	}
	t := m.colors.Name
	var names []string
	for _, r := range m.rows() {
		if r.Profile != profileName {
			continue
		}
		for _, s := range r.Sessions {
			if key := r.Profile + "/" + s.Name; m.painted[key] != t {
				names, m.painted[key] = append(names, s.Name), t
			}
		}
	}
	return names
}

// unpaintMsg is a run that failed: its sessions wait for the machine's next scan, unless a newer theme took them.
type unpaintMsg struct {
	profile, theme string
	names          []string
}

func (u unpaintMsg) on(m *Model) tea.Cmd {
	for _, n := range u.names {
		if key := u.profile + "/" + n; m.painted[key] == u.theme {
			delete(m.painted, key)
		}
	}
	return nil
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
	m.open(overlay{Overlay: render.Overlay{Title: []string{" " + title, " ↑ ↓ previews · enter keeps · esc goes back",
		" Claude: /theme → ANSI colors only, to follow"},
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

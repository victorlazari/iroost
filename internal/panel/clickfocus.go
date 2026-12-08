package panel

import tea "charm.land/bubbletea/v2"

// Toggle is a setting the menu turns on and off.
type Toggle struct {
	On     bool
	Forced string // the shell's variable, when it sets one: it wins over the menu
}

type clickFocusMsg Toggle // the setting, read again after the menu saved it

func (c clickFocusMsg) on(m *Model) tea.Cmd { m.clickFocus = c.On; return nil }

// clickFocusChoice is the footer menu's line for the setting.
func (m *Model) clickFocusChoice() string {
	state := "off"
	if m.clickFocus {
		state = "on"
	}
	line := "⌨ click moves keyboard: " + state
	if m.world.ClickFocus().Forced != "" {
		line += " (IROOST_CLICK_FOCUS wins)"
	}
	return line
}

// toggleClickFocus turns off (or on again) the keyboard following a click on a session to its terminal, for good.
// Off, a click only shows the session; a double-click or enter still moves the keyboard there.
func (m *Model) toggleClickFocus() tea.Cmd {
	w, on := m.world, !m.clickFocus
	return tea.Sequence(func() tea.Msg { w.SetClickFocus(on); return nil },
		func() tea.Msg { return clickFocusMsg(w.ClickFocus()) })
}

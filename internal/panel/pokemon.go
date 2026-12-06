package panel

import tea "charm.land/bubbletea/v2"

func (m *Model) choosePokemon(key string) tea.Cmd { return nil }
func (m *Model) retheme() tea.Cmd                 { return m.rebuild() }

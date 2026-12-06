package panel

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/victorlazari/iroost/internal/render"
	"github.com/victorlazari/iroost/internal/viewer"
)

// inputState is what keys, clicks, the wheel and the clocks leave between events.
type inputState struct {
	started   bool   // the first session went to the viewer
	last      string // a reconnecting browser: the session it showed
	wanted    string // the row the highlight goes to once it is listed
	lastIdx   int    // where the highlight was, for when its row goes away
	pickSeq   int    // the latest highlight move: older waits are void
	wheel     int    // lines the wheel asked for since the last redraw
	wheelSet  bool   // a redraw is armed
	polls     int
	animating bool
	clickKey  string
	clickAt   time.Time
}

const doubleClick = 400 * time.Millisecond

// verbDoneMsg: a verb gave the terminal back. afterVerbMsg: what it left in the files.
type (
	verbDoneMsg  struct{}
	afterVerbMsg struct {
		target   string
		locked   bool
		sess, pr int
		scrolled bool
	}
)

func afterVerbCmd(w World) tea.Cmd {
	return func() tea.Msg {
		msg := afterVerbMsg{target: w.Target(), locked: w.Locked()}
		msg.sess, msg.pr, msg.scrolled = w.ScrollIn()
		return msg
	}
}

// verb hands the terminal to a bin/iroost verb (a menu, a prompt). Phase 2 replaces these with overlays.
func (m *Model) verb(args ...string) tea.Cmd {
	m.world.ScrollOut(m.sessScroll, m.prScroll)
	return m.opts.Exec(m.world.Verb(args...), func(error) tea.Msg { return verbDoneMsg{} })
}

// afterVerb picks up what a verb changed: the lock, the sections' scroll, and the session in the viewer (a new
// session, or the next one after ending one), which the highlight follows. Then it refreshes, now and a moment
// later for what the verb left running.
func (m *Model) afterVerb(msg afterVerbMsg) tea.Cmd {
	m.locked = msg.locked
	if msg.scrolled {
		m.sessScroll, m.prScroll = msg.sess, msg.pr
	}
	if msg.target != "" && msg.target != m.target {
		m.want(msg.target)
	}
	m.target = msg.target
	return tea.Batch(m.rebuild(), m.startRefresh(again), m.opts.After(1200*time.Millisecond, refreshMsg{again}))
}

func (m *Model) quietly(args ...string) tea.Cmd {
	w := m.world
	return func() tea.Msg { w.Quiet(args...); return nil }
}

// moveTo puts the highlight on item i. The viewer follows once the highlight rests.
func (m *Model) moveTo(i int) tea.Cmd {
	if len(m.list.Items) == 0 {
		return nil
	}
	m.selIdx = min(max(i, 0), len(m.list.Items)-1)
	m.selKey = m.list.Items[m.selIdx].Key
	m.input.lastIdx = m.selIdx
	m.input.wanted = ""
	m.reveal()
	m.input.pickSeq++
	return m.opts.After(pickAfter, pickMsg{m.input.pickSeq})
}

func (m *Model) picked(msg pickMsg) tea.Cmd {
	if msg.seq != m.input.pickSeq {
		return nil
	}
	return m.show(m.selKey, false)
}

// page moves the highlight by about a screen.
func (m *Model) page(dir int) tea.Cmd {
	if m.selIdx < 0 {
		return nil
	}
	top, _ := m.list.Span(m.selIdx)
	goal := top + dir*render.ListHeight(m.height)
	i := m.selIdx
	for i+dir >= 0 && i+dir < len(m.list.Items) {
		i += dir
		if t, _ := m.list.Span(i); (dir > 0 && t >= goal) || (dir < 0 && t <= goal) {
			break
		}
	}
	return m.moveTo(i)
}

func (m *Model) key(k string) tea.Cmd {
	switch k {
	case "ctrl+c":
		return tea.Quit
	case "ctrl+l":
		return tea.ClearScreen // draw everything again, whatever was written over it
	}
	if m.locked {
		return nil // only the mouse works: the footer's menu unlocks
	}
	id, key := m.opts.ID, m.selKey
	switch k {
	case "q", "esc":
		return tea.Quit
	case "up":
		return m.moveTo(m.selIdx - 1)
	case "down":
		return m.moveTo(m.selIdx + 1)
	case "pgup":
		return m.page(-1)
	case "pgdown":
		return m.page(+1)
	case "home", "alt+s":
		return m.moveTo(0)
	case "end":
		return m.moveTo(len(m.list.Items) - 1)
	case "alt+p":
		if i := m.index("+pr/"); i >= 0 {
			return m.moveTo(i)
		}
	case "enter":
		return m.enter(key)
	case "r":
		return m.startRefresh(loud)
	case "m":
		return m.verb("_menu", id, key)
	case "l":
		return m.verb("_lmenu", id, key)
	case "p":
		return m.verb("_pokemon", id, key)
	case "n":
		return m.verb("_new", "opus", id, key)
	case "s":
		return m.verb("_new", "sonnet", id, key)
	case "a":
		return m.verb("_new", "agy", id, key)
	case "c":
		return m.verb("_new", "opencode", id, key)
	case "x":
		return m.verb("_kill", key, id)
	case "w":
		return m.verb("_web", id)
	case "?":
		return m.verb("_keyhelp")
	case "t":
		return m.quietly("_tab", id, key)
	case "o":
		return m.quietly("_open_url", key)
	case "f":
		return m.quietly("_full", id)
	case "alt+up", "shift+up":
		return m.arrange(func() bool { return m.move(-1) })
	case "alt+down", "shift+down":
		return m.arrange(func() bool { return m.move(+1) })
	case "+", "=":
		return m.arrange(func() bool { return m.space(+1) })
	case "-":
		return m.arrange(func() bool { return m.space(-1) })
	case "[":
		return m.scroll(key, -1)
	case "]":
		return m.scroll(key, +1)
	}
	return nil
}

// enter is enter and a double-click: a session goes to the viewer with the keyboard, a pull request opens in the
// browser, a heading opens its menu, a scroll row scrolls.
func (m *Model) enter(key string) tea.Cmd {
	switch {
	case key == "+pr:up/" || key == "+sess:up/":
		return m.scroll(key, -1)
	case key == "+pr:dn/" || key == "+sess:dn/":
		return m.scroll(key, +1)
	case strings.HasPrefix(key, "+pr/") && key != "+pr/":
		return m.quietly("_open_url", key)
	case strings.HasSuffix(key, "/"):
		return m.verb("_menu", m.opts.ID, key)
	}
	return m.show(key, true)
}

func isPR(key string) bool { return strings.HasPrefix(key, "+pr") }

// profileOf is the profile a row belongs to; empty for the pull requests and the scroll rows.
func profileOf(key string) string {
	prof, _, _ := strings.Cut(key, "/")
	if strings.HasPrefix(prof, "+") || prof == "-" {
		return ""
	}
	return prof
}

// scroll moves a section's window: the pull requests' from one of their rows (or when the sessions have no cap),
// else the sessions'.
func (m *Model) scroll(key string, delta int) tea.Cmd {
	if isPR(key) || m.layout.SessMax == 0 {
		m.prScroll = max(m.prScroll+delta, 0)
	} else {
		m.sessScroll = max(m.sessScroll+delta, 0)
	}
	return m.rebuild()
}

// arrange applies a layout change and saves it.
func (m *Model) arrange(change func() bool) tea.Cmd {
	if !change() {
		return nil
	}
	w, l := m.world, m.layout
	return tea.Batch(m.rebuild(), func() tea.Msg { w.SaveLayout(l); return nil })
}

// move moves the highlighted row's profile, or the pull requests' section, up or down the sidebar.
func (m *Model) move(delta int) bool {
	if isPR(m.selKey) {
		m.layout.MovePRs(delta)
		return true
	}
	prof := profileOf(m.selKey)
	if prof == "" || !m.layout.MoveProfile(m.names, prof, delta) {
		return false
	}
	m.names = append([]string(nil), m.layout.Order...)
	return true
}

// space adds or removes a blank line above the highlighted row's profile, or a visible pull request.
func (m *Model) space(delta int) bool {
	if isPR(m.selKey) {
		m.layout.StepPRMax(delta)
		return true
	}
	prof := profileOf(m.selKey)
	if prof == "" {
		return false
	}
	m.layout.StepProfileGap(m.names, prof, delta)
	return true
}

func (m *Model) click(x, y int, button tea.MouseButton) tea.Cmd {
	f := m.frame()
	if button == tea.MouseLeft {
		switch f.Footer(x, y) {
		case render.FooterRefresh:
			return m.startRefresh(loud)
		case render.FooterMenu:
			return m.verb("_fmenu", m.opts.ID, m.selKey)
		}
	}
	i, ok := f.ItemAt(y)
	if !ok {
		return nil
	}
	key := m.list.Items[i].Key
	menu := tea.MouseRight
	if m.opts.MenuLeft {
		menu = tea.MouseLeft
	}
	switch button {
	case menu:
		return tea.Batch(m.moveTo(i), m.verb("_menu", m.opts.ID, key))
	case tea.MouseLeft:
		return m.tap(i, key)
	}
	return nil
}

// tap is a left click on a row: a scroll row scrolls its section; a session shows in the viewer with the keyboard,
// as enter does; a heading or a pull request only takes the highlight, and a second click is enter.
func (m *Model) tap(i int, key string) tea.Cmd {
	now := m.world.Now()
	double := key == m.input.clickKey && now.Sub(m.input.clickAt) < doubleClick
	m.input.clickKey, m.input.clickAt = key, now
	_, _, session := viewer.SplitKey(key)
	if strings.HasPrefix(key, "+pr:") || strings.HasPrefix(key, "+sess:") {
		return tea.Batch(m.moveTo(i), m.enter(key))
	}
	if session || double {
		m.input.clickKey = ""
		move := m.moveTo(i)
		m.input.pickSeq++ // the click shows it now: the highlight's own wait is void
		return tea.Batch(move, m.enter(key))
	}
	return m.moveTo(i)
}

// wheel adds a wheel event to the lines asked for. A flick sends dozens of events at once: they are summed, and
// one redraw moves the list. The highlight, and so the viewer, stays where it is.
func (m *Model) wheel(button tea.MouseButton) tea.Cmd {
	switch button {
	case tea.MouseWheelUp:
		m.input.wheel -= m.opts.WheelLines
	case tea.MouseWheelDown:
		m.input.wheel += m.opts.WheelLines
	default:
		return nil
	}
	if m.input.wheelSet {
		return nil
	}
	m.input.wheelSet = true
	return m.opts.After(wheelAfter, wheelMsg{})
}

func (m *Model) flushWheel() {
	m.offset = min(max(m.offset+m.input.wheel, 0), m.list.MaxOffset(m.height))
	m.input.wheel, m.input.wheelSet = 0, false
}

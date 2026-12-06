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
	m.selIdx = m.row(i)
	m.selKey = m.list.Items[m.selIdx].Key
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
func (m *Model) page(down bool) tea.Cmd {
	i, step := m.selIdx, -1
	if down {
		step = 1
	}
	top, _ := m.list.Span(i)
	screen := render.ListHeight(m.height)
	// Step until a row starts a screen away, or the list ends.
	for next := m.row(i + step); next != i; next = m.row(i + step) {
		i = next
		if t, _ := m.list.Span(i); (down && t >= top+screen) || (!down && t <= top-screen) {
			break
		}
	}
	return m.moveTo(i)
}

// row is the listed row nearest to i.
func (m *Model) row(i int) int { return max(min(i, len(m.list.Items)-1), 0) }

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
	if form, ok := verbKeys[k]; ok {
		return m.verb(m.args(form)...)
	}
	if form, ok := quietKeys[k]; ok {
		return m.quietly(m.args(form)...)
	}
	if act, ok := panelKeys[k]; ok {
		return act(m)
	}
	return nil
}

// The keys that run a bin/iroost verb: ID is the panel's, KEY the highlighted row's. verbKeys take the terminal (a
// menu, a prompt, the help); quietKeys need none.
var (
	verbKeys = map[string]string{
		"m": "_menu ID KEY", "l": "_lmenu ID KEY", "p": "_pokemon ID KEY", "x": "_kill KEY ID", "w": "_web ID", "?": "_keyhelp",
		"n": "_new opus ID KEY", "s": "_new sonnet ID KEY", "a": "_new agy ID KEY", "c": "_new opencode ID KEY",
	}
	quietKeys = map[string]string{"t": "_tab ID KEY", "o": "_open_url KEY", "f": "_full ID"}
)

// args fills a verb's form in. A row's key is one argument whatever it holds.
func (m *Model) args(form string) []string {
	args := strings.Fields(form)
	for i, a := range args {
		switch a {
		case "ID":
			args[i] = m.opts.ID
		case "KEY":
			args[i] = m.selKey
		}
	}
	return args
}

// The keys the panel answers itself.
var panelKeys = map[string]func(*Model) tea.Cmd{
	"q":      func(*Model) tea.Cmd { return tea.Quit },
	"esc":    func(*Model) tea.Cmd { return tea.Quit },
	"up":     func(m *Model) tea.Cmd { return m.moveTo(m.selIdx - 1) },
	"down":   func(m *Model) tea.Cmd { return m.moveTo(m.selIdx + 1) },
	"pgup":   func(m *Model) tea.Cmd { return m.page(false) },
	"pgdown": func(m *Model) tea.Cmd { return m.page(true) },
	"home":   func(m *Model) tea.Cmd { return m.moveTo(0) },
	"alt+s":  func(m *Model) tea.Cmd { return m.moveTo(0) },
	"end":    func(m *Model) tea.Cmd { return m.moveTo(len(m.list.Items) - 1) },
	"alt+p":  (*Model).toPRs,
	"enter":  func(m *Model) tea.Cmd { return m.enter(m.selKey) },
	"r":      func(m *Model) tea.Cmd { return m.startRefresh(loud) },
	// The layout: move a profile or the pull requests, add or remove space, scroll a section.
	"alt+up":     func(m *Model) tea.Cmd { return m.arrange(m.move(-1)) },
	"shift+up":   func(m *Model) tea.Cmd { return m.arrange(m.move(-1)) },
	"alt+down":   func(m *Model) tea.Cmd { return m.arrange(m.move(+1)) },
	"shift+down": func(m *Model) tea.Cmd { return m.arrange(m.move(+1)) },
	"+":          func(m *Model) tea.Cmd { return m.arrange(m.space(+1)) },
	"=":          func(m *Model) tea.Cmd { return m.arrange(m.space(+1)) },
	"-":          func(m *Model) tea.Cmd { return m.arrange(m.space(-1)) },
	"[":          func(m *Model) tea.Cmd { return m.scroll(m.selKey, -1) },
	"]":          func(m *Model) tea.Cmd { return m.scroll(m.selKey, +1) },
}

// toPRs puts the highlight on the pull requests' heading.
func (m *Model) toPRs() tea.Cmd {
	if i, listed := m.find("+pr/"); listed {
		return m.moveTo(i)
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
		m.prScroll += delta
	} else {
		m.sessScroll += delta
	}
	return m.rebuild() // the new list keeps each position inside its section
}

// arrange applies a layout change and saves it.
func (m *Model) arrange(changed bool) tea.Cmd {
	if !changed {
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

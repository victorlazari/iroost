package panel

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/victorlazari/iroost/internal/alert"
	"github.com/victorlazari/iroost/internal/collect"
	"github.com/victorlazari/iroost/internal/profile"
	"github.com/victorlazari/iroost/internal/prs"
	"github.com/victorlazari/iroost/internal/render"
	"github.com/victorlazari/iroost/internal/viewer"
)

// Model is the panel's state. Bubble Tea owns the only copy: commands hand their results back as messages.
type Model struct {
	world World
	opts  Options

	width, height int

	// What the machines and GitHub said.
	names    []string
	profiles map[string]profile.Profile
	loaded   bool // the profiles have been read at least once
	layout   profile.Layout
	board    *collect.Board
	prs      *prs.List
	unread   map[string]alert.Kind
	web      bool
	locked   bool
	target   string // the session in the viewer

	// What is drawn.
	list       render.List
	selKey     string
	selIdx     int
	offset     int
	sessScroll int
	prScroll   int
	tick       int
	status     string
	listedKeys string

	refresh refreshState
	input   inputState
}

// New makes a panel.
func New(w World, o Options) Model {
	return Model{world: w, opts: o.withDefaults(), board: collect.NewBoard(), status: idleStatus}
}

type (
	tickMsg  struct{}
	animMsg  struct{}
	wheelMsg struct{}
	pickMsg  struct{ seq int }
	pollMsg  struct {
		follow string
		locked bool
	}
	shownMsg struct {
		target string
		unread map[string]alert.Kind
	}
	prsMsg struct{ list *prs.List }
)

const (
	pollEvery    = time.Second
	refreshEvery = 15 // in polls
	animEvery    = 300 * time.Millisecond
	pickAfter    = 350 * time.Millisecond // the highlight rests this long before the viewer follows it
	wheelAfter   = 16 * time.Millisecond
)

// Init shows the last run's rows at once, and starts the clock.
func (m Model) Init() tea.Cmd {
	return tea.Batch(seedCmd(m.world), m.opts.After(pollEvery, tickMsg{}))
}

// Update is the model's one writer.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if cmd, ok := m.person(msg); ok {
		return m, cmd
	}
	if cmd, ok := m.clock(msg); ok {
		return m, cmd
	}
	return m, m.updateRefresh(msg)
}

// person is what the person did: a key, a click, the wheel, a resize.
func (m *Model) person(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		cmd := m.rebuild()
		m.reveal()
		return cmd, true
	case tea.KeyPressMsg:
		return m.key(msg.String()), true
	case tea.MouseClickMsg:
		return m.click(msg.X, msg.Y, msg.Button), true
	case tea.MouseWheelMsg:
		return m.wheel(msg.Button), true
	case wheelMsg:
		m.flushWheel()
		return nil, true
	case pickMsg:
		return m.picked(msg), true
	}
	return nil, false
}

// clock is what the timers and the work the panel started bring back, other than a refresh.
func (m *Model) clock(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case tickMsg:
		return m.poll(), true
	case pollMsg:
		return m.polled(msg), true
	case animMsg:
		return m.animate(), true
	case shownMsg:
		m.target, m.unread = msg.target, msg.unread
		return m.rebuild(), true
	case prsMsg:
		m.prs = msg.list
		return m.rebuild(), true
	case verbDoneMsg:
		return afterVerbCmd(m.world), true
	case afterVerbMsg:
		return m.afterVerb(msg), true
	}
	return nil, false
}

// View draws the frame. Bubble Tea is the terminal's only writer: it also turns the mouse on and restores the
// terminal when a verb borrows it.
func (m Model) View() tea.View {
	v := tea.NewView(strings.Join(m.frame().Lines, "\n"))
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	v.WindowTitle = "iroost"
	return v
}

func (m Model) frame() render.Frame {
	return m.list.Frame(render.View{Width: m.width, Height: m.height, Selected: m.selIdx, Offset: m.offset,
		Status: m.status, Locked: m.locked})
}

func (m Model) rows() []collect.Rows { return m.board.Rows(m.names) }

// rebuild lays the list out again from what the model knows, keeps the highlight on its row, and starts whatever
// the new rows call for: the first pick, a highlight that was waiting for its row, the animation clock.
func (m *Model) rebuild() tea.Cmd {
	rows := m.rows()
	tick := m.tick
	if !m.opts.Motion {
		tick = 0
	}
	list := m.prs
	if !m.opts.PRs {
		list = nil
	}
	m.list = render.Build(render.Data{Width: m.width, Rows: rows, NoProfiles: m.loaded && len(m.names) == 0, Layout: m.layout,
		PRs: list, Unread: m.unread, Tick: tick, Now: m.world.Now(), Web: m.web, SessScroll: m.sessScroll, PRScroll: m.prScroll})
	m.sessScroll, m.prScroll = m.list.SessScroll, m.list.PRScroll

	cmds := []tea.Cmd{m.firstPick(rows), m.listed(), m.animation(rows)}
	if _, listed := m.find(m.input.wanted); listed {
		m.selKey, m.input.wanted = m.input.wanted, ""
	}
	m.highlight()
	m.offset = min(m.offset, m.list.MaxOffset(m.height))
	return tea.Batch(cmds...)
}

// find is the listed row with that key.
func (m Model) find(key string) (int, bool) {
	for i, it := range m.list.Items {
		if it.Key == key && key != "" {
			return i, true
		}
	}
	return 0, false
}

// highlight finds the highlighted row again in a new list. When it is gone (its session ended), the highlight
// stays where it was on the screen: on the row that took its place, or the last one.
func (m *Model) highlight() {
	i, listed := m.find(m.selKey)
	if !listed {
		i = min(m.selIdx, len(m.list.Items)-1)
	}
	m.selIdx = max(i, 0)
	m.selKey = ""
	if len(m.list.Items) > 0 {
		m.selKey = m.list.Items[m.selIdx].Key
	}
}

// reveal scrolls the list until the highlighted row shows.
func (m *Model) reveal() {
	top, bottom := m.list.Span(m.selIdx)
	if m.selIdx == 0 {
		top = 0
	}
	m.offset = render.Fit(m.offset, top, bottom, render.ListHeight(m.height))
	m.offset = min(max(m.offset, 0), m.list.MaxOffset(m.height))
}

// firstPick shows a session in the viewer once the first rows are in: the one a reconnecting browser showed, else
// the first. The highlight goes with it.
func (m *Model) firstPick(rows []collect.Rows) tea.Cmd {
	if m.input.started {
		return nil
	}
	first := ""
	for _, r := range rows {
		for _, s := range r.Sessions {
			key := r.Profile + "/" + s.Name
			if first == "" {
				first = key
			}
			if key == m.input.last {
				first = key
			}
		}
	}
	if first == "" {
		return nil
	}
	m.input.started = true
	m.selKey = first
	return m.show(first, false)
}

// listed keeps the listed rows where the zsh verbs read them, when they changed.
func (m *Model) listed() tea.Cmd {
	keys := make([]string, len(m.list.Items))
	for i, it := range m.list.Items {
		keys[i] = it.Key
	}
	joined := strings.Join(keys, "\x00")
	if joined == m.listedKeys {
		return nil
	}
	m.listedKeys = joined
	w := m.world
	return func() tea.Msg { w.Listed(keys); return nil }
}

func moving(rows []collect.Rows) bool {
	for _, r := range rows {
		for _, s := range r.Sessions {
			if s.State == collect.Work || (s.State == collect.Wait && !s.Exited()) {
				return true
			}
		}
	}
	return false
}

// animation starts the glyphs' clock when a session works or asks, if it is not running. Nothing ticks otherwise.
func (m *Model) animation(rows []collect.Rows) tea.Cmd {
	if !m.opts.Motion || m.input.animating || !moving(rows) {
		return nil
	}
	m.input.animating = true
	return m.opts.After(animEvery, animMsg{})
}

func (m *Model) animate() tea.Cmd {
	m.input.animating = false
	if !moving(m.rows()) {
		return nil
	}
	m.tick++
	return m.rebuild()
}

// show points the viewer at a session; force also moves the keyboard there (enter, a click).
func (m Model) show(key string, force bool) tea.Cmd {
	prof, name, ok := viewer.SplitKey(key)
	if !ok {
		return nil
	}
	s, _ := m.board.Find(prof, name)
	w, id, rows := m.world, m.opts.ID, m.rows()
	return func() tea.Msg {
		w.Select(viewer.Pick{Key: key, State: s.State, Force: force})
		if force {
			w.Quiet("_focus", id)
		}
		return shownMsg{target: w.Target(), unread: w.Unread(rows)}
	}
}

// poll is the one-second clock: follow the viewer when it moved on by itself, and refresh every 15 s.
func (m *Model) poll() tea.Cmd {
	m.input.polls++
	w := m.world
	cmds := []tea.Cmd{m.opts.After(pollEvery, tickMsg{}), func() tea.Msg { return pollMsg{follow: w.Follow(), locked: w.Locked()} }}
	if m.input.polls%refreshEvery == 0 {
		cmds = append(cmds, m.startRefresh(quiet))
	}
	return tea.Batch(cmds...)
}

func (m *Model) polled(msg pollMsg) tea.Cmd {
	m.locked = msg.locked
	if msg.follow == "" {
		return nil
	}
	m.want(msg.follow)
	return tea.Batch(m.rebuild(), m.startRefresh(quiet))
}

// want moves the highlight to key as soon as the list has it (a session just started is listed a moment later).
func (m *Model) want(key string) {
	m.input.wanted = key
}

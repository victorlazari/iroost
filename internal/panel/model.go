package panel

import (
	"image/color"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/victorlazari/iroost/internal/alert"
	"github.com/victorlazari/iroost/internal/collect"
	"github.com/victorlazari/iroost/internal/mascots"
	"github.com/victorlazari/iroost/internal/profile"
	"github.com/victorlazari/iroost/internal/prs"
	"github.com/victorlazari/iroost/internal/render"
	"github.com/victorlazari/iroost/internal/theme"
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
	lastPick   string // the session last picked in this panel: the keyboard follows no earlier one
	selIdx     int
	offset     int
	sessScroll int
	prScroll   int
	tick       int
	status     string
	listedKeys string

	refresh refreshState
	input   inputState

	ov     *overlay // the menu, prompt or message over the list; nil: none
	ovSeq  int      // counts overlays, so a wait's result finds its own
	ovLine int      // the line the last answer was on: a menu that opens again starts there

	pets  Pets              // the Pokémon theme
	sent  map[int]time.Time // the pictures the terminal has, by image id, and since when
	music *render.Music     // what Spotify plays; nil: nothing

	clickFocus bool              // a click on a session moves the keyboard to its terminal
	colors     theme.Theme       // the color theme chosen
	painted    map[string]string // the theme each session's panes were given, by key
	termBg     color.Color       // the terminal's background, when it said; nil: not known

	// The mascots.
	react    map[string]reaction // a mascot's reaction in progress, by session key
	reactSeq int                 // counts reactions, so the timer that ends one finds its own
	hover    string              // the session whose mascot the pointer is over (where the terminal reports it)
	png      map[int][]byte      // the pictures made so far, by image id
	shown    map[int]bool        // the image ids the cards draw now
	sending  map[int]bool        // the pictures on their way to the terminal
}

// doMsg is work that came back with something to do on the model.
type doMsg func(*Model) tea.Cmd

// New makes a panel.
func New(w World, o Options) Model {
	return Model{world: w, opts: o.withDefaults(), board: collect.NewBoard(), status: idleStatus, colors: pick(w.Colors().Name),
		clickFocus: w.ClickFocus().On}
}

type (
	tickMsg  struct{}
	animMsg  struct{}
	wheelMsg struct{}
	pickMsg  struct{ seq int }
	pollMsg  struct {
		follow             string
		locked             bool
		raise, raiseViewer bool // a notification was clicked
	}
	shownMsg struct {
		target string
		unread map[string]alert.Kind
		focus  focusMsg // the keyboard is to follow this pick; empty: it stays
	}
	// focusMsg is a wait for the viewer to be on the session of key, to move the keyboard there.
	focusMsg struct {
		key   string
		until time.Time
	}
	prsMsg struct {
		list   *prs.List
		events []mascots.Event // what became of the pull requests since the last list
	}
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
	return tea.Batch(seedCmd(m.world), m.opts.After(pollEvery, tickMsg{}), tea.RequestBackgroundColor)
}

// Update is the model's one writer.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	// Each takes the messages that are its own and returns nil for the rest.
	cmd := tea.Batch(m.person(msg), m.clock(msg), m.updateRefresh(msg))
	return m, cmd
}

// person is what the person did: a key, a click, the wheel, a resize.
func (m *Model) person(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		cmd := m.rebuild()
		m.reveal()
		return cmd
	case tea.KeyPressMsg:
		return m.key(msg)
	case tea.MouseClickMsg:
		m.lastPick = "" // as for a key (key): a click on a session asks again
		if m.ov != nil {
			return m.overlayClick(msg.Y, msg.Button)
		}
		return m.click(msg.X, msg.Y, msg.Button)
	case tea.MouseMotionMsg:
		return m.pointer(msg.X, msg.Y)
	case tea.MouseWheelMsg:
		if m.ov != nil {
			m.overlayWheel(msg.Button)
			return nil
		}
		return m.wheel(msg.Button)
	case tea.BackgroundColorMsg:
		m.background(msg.Color)
	case wheelMsg:
		m.flushWheel()
	case pickMsg:
		return m.picked(msg)
	}
	return nil
}

// clock is what the timers and the work the panel started bring back, other than a refresh.
func (m *Model) clock(msg tea.Msg) tea.Cmd {
	if e, ok := msg.(event); ok {
		return e.on(m)
	}
	return nil
}

// event is a message of the panel's own: it says what the model does when it arrives.
type event interface{ on(*Model) tea.Cmd }

func (tickMsg) on(m *Model) tea.Cmd     { return m.poll() }
func (e pollMsg) on(m *Model) tea.Cmd   { return m.polled(e) }
func (animMsg) on(m *Model) tea.Cmd     { return m.animate() }
func (e doneMsg) on(m *Model) tea.Cmd   { return m.finished(e) }
func (editedMsg) on(m *Model) tea.Cmd   { return m.changed() }
func (e doMsg) on(m *Model) tea.Cmd     { return e(m) }
func (e petsMsg) on(m *Model) tea.Cmd   { return m.themed(e.pets) }
func (e sentMsg) on(m *Model) tea.Cmd   { return m.sentPictures(e) }
func (e musicMsg) on(m *Model) tea.Cmd  { return m.playing(e.music) }
func (askMusicMsg) on(m *Model) tea.Cmd { return m.askMusic() }
func (e prsMsg) on(m *Model) tea.Cmd {
	m.prs = e.list
	return tea.Batch(m.rebuild(), m.celebrate(e.events))
}
func (e shownMsg) on(m *Model) tea.Cmd {
	m.target, m.unread = e.target, e.unread
	if e.focus.key == "" {
		return m.rebuild()
	}
	return tea.Batch(m.rebuild(), m.focus(e.focus))
}
func (e focusMsg) on(m *Model) tea.Cmd { return m.focus(e) }

// View draws the frame: the list, or the overlay that is open over it. Bubble Tea is the terminal's only writer.
func (m Model) View() tea.View {
	lines := m.frame().Lines
	if m.ov != nil {
		ov := m.ov.Overlay
		ov.Theme = m.palette()
		lines = ov.Frame(m.width, m.height).Lines
	}
	v := tea.NewView(strings.Join(lines, "\n"))
	// A named theme brings its own background and text; nil leaves the terminal's (and gives them back).
	drawn := m.drawn()
	v.BackgroundColor, v.ForegroundColor = drawn.Bg.RGBA(), drawn.Fg.RGBA()
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	if m.opts.Pointer {
		v.MouseMode = tea.MouseModeAllMotion
	}
	v.WindowTitle = "iroost"
	return v
}

func (m Model) frame() render.Frame {
	return m.list.Frame(render.View{Width: m.width, Height: m.height, Selected: m.selIdx, Offset: m.offset,
		Status: m.status, Locked: m.locked, Music: m.music, Theme: m.palette()})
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
		PRs: list, Unread: m.unread, Tick: tick, Now: m.world.Now(), Web: m.web, SessScroll: m.sessScroll, PRScroll: m.prScroll,
		Pets: m.petsData(rows)})
	m.sessScroll, m.prScroll = m.list.SessScroll, m.list.PRScroll

	cmds := []tea.Cmd{m.firstPick(rows), m.listed(), m.animation(rows), m.transmit()}
	_, landed := m.find(m.input.wanted)
	if landed {
		m.selKey, m.input.wanted = m.input.wanted, ""
	}
	m.highlight()
	if landed {
		m.reveal() // the row the highlight waited for may be below the screen
	}
	m.offset = min(m.offset, m.list.MaxOffset(m.room()))
	return tea.Batch(cmds...)
}

// find is the listed row with that key.
func (m Model) find(key string) (int, bool) {
	i := slices.IndexFunc(m.list.Items, func(it render.Item) bool { return it.Key == key && key != "" })
	return i, i >= 0
}

// highlight finds the highlighted row again in a new list. When it is gone (its session ended), the highlight
// stays where it was on the screen: on the row that took its place, or the last one.
func (m *Model) highlight() {
	i, listed := m.find(m.selKey)
	if !listed {
		i = m.selIdx
	}
	m.selIdx = m.row(i)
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
	m.offset = render.Fit(m.offset, top, bottom, render.ListHeight(m.room()))
	m.offset = min(max(m.offset, 0), m.list.MaxOffset(m.room()))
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
	return m.show(first, false, false)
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

// moving: a session works or asks (its glyph and its mascot move), or a mascot is reacting.
func (m *Model) moving(rows []collect.Rows) bool {
	if len(m.react) > 0 {
		return true
	}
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
	if !m.opts.Motion || m.input.animating || !m.moving(rows) {
		return nil
	}
	m.input.animating = true
	return m.opts.After(animEvery, animMsg{})
}

func (m *Model) animate() tea.Cmd {
	m.input.animating = false
	if !m.moving(m.rows()) {
		return nil
	}
	m.tick++
	return m.rebuild()
}

const (
	focusEvery  = 50 * time.Millisecond
	focusWithin = 3 * time.Second // as `_goto`: later, the person may be typing somewhere else
)

// show points the viewer at a session. force is a choice the person made (enter, a click, a menu), not the
// highlight passing by; focus also moves the keyboard there.
func (m *Model) show(key string, force, focus bool) tea.Cmd {
	prof, name, ok := viewer.SplitKey(key)
	if !ok {
		return nil
	}
	s, _ := m.board.Find(prof, name)
	m.lastPick = key
	w, rows := m.world, m.rows()
	var after focusMsg
	if focus {
		after = focusMsg{key, w.Now().Add(focusWithin)}
	}
	return func() tea.Msg {
		w.Select(viewer.Pick{Key: key, State: s.State, Force: force})
		return shownMsg{target: w.Target(), unread: w.Unread(rows), focus: after}
	}
}

// focus moves the keyboard into the viewer once its pane cannot show another session: ID.target and ID.target.on
// are both the key that was picked. A pick can be ignored (a second click) or overtaken, and a switch takes a
// while: the person would be typing to the wrong agent. It gives up on another pick, and after focusWithin.
func (m *Model) focus(msg focusMsg) tea.Cmd {
	// An overlay that is open now came after the pick: an action that asks for the keyboard closes its own first.
	if m.lastPick != msg.key || m.ov != nil {
		return nil
	}
	w, id, after := m.world, m.opts.ID, m.opts.After
	return func() tea.Msg {
		switch {
		case !w.Now().Before(msg.until) || w.Target() != msg.key:
		case w.On() != msg.key:
			return after(focusEvery, msg)()
		default:
			w.Quiet("_focus", id)
		}
		return nil
	}
}

// poll is the one-second clock: follow the viewer when it moved on by itself, and refresh every 15 s.
func (m *Model) poll() tea.Cmd {
	m.input.polls++
	w := m.world
	cmds := []tea.Cmd{m.opts.After(pollEvery, tickMsg{}), func() tea.Msg {
		msg := pollMsg{follow: w.Follow(), locked: w.Locked()}
		msg.raiseViewer, msg.raise = w.Raise()
		return msg
	}}
	if m.input.polls%refreshEvery == 0 {
		cmds = append(cmds, m.startRefresh(quiet))
	}
	if m.input.polls%musicEvery == 0 {
		cmds = append(cmds, m.askMusic())
	}
	return tea.Batch(cmds...)
}

func (m *Model) polled(msg pollMsg) tea.Cmd {
	m.locked = msg.locked
	var cmds []tea.Cmd
	if msg.follow != "" {
		m.want(msg.follow)
		m.scrollTo(msg.follow)
		cmds = append(cmds, m.rebuild(), m.startRefresh(quiet))
	}
	if msg.raise {
		cmds = append(cmds, m.raise(msg.raiseViewer))
	}
	return tea.Batch(cmds...)
}

// raise brings the panel's window forward, with the keyboard in the viewer or in the panel.
func (m *Model) raise(viewer bool) tea.Cmd {
	w, args := m.world, []string{"_raise", m.opts.ID}
	if viewer {
		args = append(args, "viewer")
	}
	return func() tea.Msg { w.Quiet(args...); return nil }
}

// scrollTo moves a capped sessions list so that key is inside its window: a row that is not listed cannot take the
// highlight.
func (m *Model) scrollTo(key string) {
	n := 0
	for _, r := range m.rows() {
		for _, s := range r.Sessions {
			n++
			if r.Profile+"/"+s.Name == key && m.layout.SessMax > 0 {
				m.sessScroll = max(min(m.sessScroll, n-1), n-m.layout.SessMax)
			}
		}
	}
}

// want moves the highlight to key as soon as the list has it (a session just started is listed a moment later).
func (m *Model) want(key string) {
	m.input.wanted = key
}

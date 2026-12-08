package panel

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/victorlazari/iroost/internal/alert"
	"github.com/victorlazari/iroost/internal/collect"
	"github.com/victorlazari/iroost/internal/mascots"
	"github.com/victorlazari/iroost/internal/profile"
	"github.com/victorlazari/iroost/internal/prs"
)

// refreshKind says how a refresh was asked for.
type refreshKind int

const (
	quiet refreshKind = iota // the 15 s clock: no spinner, pull requests only when due
	again                    // after a change: a spinner, pull requests only when due
	loud                     // r, [↻] and the start: a spinner, and GitHub is asked now
)

// refreshState is one refresh at a time: every profile asked in parallel, each shown as soon as its machine
// answers, then the states compared for alerts. An ask made meanwhile runs once after.
type refreshState struct {
	running  bool
	inflight int
	snap     time.Time // when this refresh started: what it sees is that old
	seeded   bool      // the first refresh is done: later ones alert
	queued   bool
	queuedAs refreshKind
	spinning bool
	frame    int
}

type (
	seededMsg struct {
		Loaded
		seeds map[string]seed
		prs   *prs.List
		last  string
	}
	seed struct {
		raw  string
		down bool
	}
	loadedMsg struct {
		Loaded
		last string
	}
	scanMsg struct {
		name string
		kind profile.Kind
		raw  string
		err  error
	}
	trackedMsg struct {
		unread map[string]alert.Kind
		ok     bool
		events []mascots.Event // the tasks that ended, new to the mascot files
	}
	refreshMsg struct{ kind refreshKind }
	spinMsg    struct{}
	settleMsg  struct{}
)

const (
	idleStatus  = "↻"
	doneStatus  = "✓ refreshed"
	spinEvery   = 80 * time.Millisecond
	minSpin     = 8 // frames: a refresh that ends at once still shows it ran
	doneFor     = 600 * time.Millisecond
	spinnerRune = "⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏"
)

func spinner(frame int) string {
	r := []rune(spinnerRune)
	return string(r[frame%len(r)]) + " refreshing…"
}

// seedCmd reads the profiles and each one's rows from the last run.
func seedCmd(w World) tea.Cmd {
	return func() tea.Msg {
		msg := seededMsg{Loaded: w.Load(), seeds: map[string]seed{}, prs: w.CachedPullRequests(), last: w.LastShown()}
		for _, n := range msg.Names {
			if raw, down, ok := w.Seed(n); ok {
				msg.seeds[n] = seed{raw, down}
			}
		}
		return msg
	}
}

func (m *Model) updateRefresh(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case seededMsg:
		return m.seeded(msg)
	case refreshMsg:
		return m.startRefresh(msg.kind)
	case loadedMsg:
		return m.scan(msg)
	case scanMsg:
		return m.landed(msg)
	case trackedMsg:
		return m.tracked(msg)
	case spinMsg:
		return m.spin()
	case settleMsg:
		if !m.refresh.spinning {
			m.status = idleStatus
		}
	}
	return nil
}

func (m *Model) apply(l Loaded) {
	m.names, m.profiles, m.layout, m.loaded = l.Names, l.Profiles, l.Layout, true
	m.locked, m.web, m.target = l.Locked, l.Web, l.Target
}

func (m *Model) seeded(msg seededMsg) tea.Cmd {
	m.apply(msg.Loaded)
	m.loaded = false // "no profiles yet" waits for the first refresh's own read
	m.prs, m.input.last = msg.prs, msg.last
	for name, s := range msg.seeds {
		m.board.Seed(name, m.profiles[name].Type, collect.ParseSessions(s.raw), s.down, m.world.Now())
	}
	return tea.Batch(m.rebuild(), m.petsCmd(false), m.startRefresh(loud))
}

// startRefresh begins a refresh, or queues one when a refresh is running: it may have read the machines before
// the change that asked for this one.
func (m *Model) startRefresh(kind refreshKind) tea.Cmd {
	r := &m.refresh
	if r.running {
		if kind != quiet {
			r.queued, r.queuedAs = true, max(r.queuedAs, kind)
		}
		return nil
	}
	r.running = true
	w := m.world
	cmds := []tea.Cmd{func() tea.Msg { return loadedMsg{Loaded: w.Load(), last: w.LastShown()} }}
	if m.opts.PRs {
		// The pull requests come on their own: a slow GitHub never holds the sessions up.
		rows := m.rows()
		cmds = append(cmds, func() tea.Msg {
			l := w.PullRequests(context.Background(), kind == loud)
			return prsMsg{l, w.Watch(l, rows)}
		})
	}
	if kind != quiet && !r.spinning {
		r.spinning, r.frame = true, 0
		m.status = spinner(0)
		cmds = append(cmds, m.opts.After(spinEvery, spinMsg{}))
	}
	return tea.Batch(cmds...)
}

// scan asks every profile whose machine is due, in parallel.
func (m *Model) scan(msg loadedMsg) tea.Cmd {
	m.apply(msg.Loaded)
	m.input.last = msg.last
	r := &m.refresh
	r.snap = m.world.Now()
	cmds := []tea.Cmd{m.rebuild()}
	w := m.world
	for _, name := range m.names {
		if !m.board.Due(name, r.snap) {
			continue
		}
		r.inflight++
		p := m.profiles[name]
		cmds = append(cmds, func() tea.Msg {
			raw, err := w.Scan(context.Background(), p)
			w.Keep(p.Name, raw, err != nil)
			return scanMsg{name: p.Name, kind: p.Type, raw: raw, err: err}
		})
	}
	if r.inflight == 0 {
		cmds = append(cmds, m.track())
	}
	return tea.Batch(cmds...)
}

// landed shows one machine's answer as soon as it is in: a slow machine holds up only its own rows.
func (m *Model) landed(msg scanMsg) tea.Cmd {
	cmds := []tea.Cmd{}
	if msg.err != nil {
		m.board.Failed(msg.name, m.world.Now())
	} else {
		m.board.Landed(msg.name, msg.kind, collect.ParseSessions(msg.raw))
		cmds = append(cmds, m.paint(msg.name, false)) // a session new to the panel gets its theme
	}
	cmds = append(cmds, m.rebuild())
	if m.refresh.inflight > 0 {
		m.refresh.inflight--
	}
	if m.refresh.inflight == 0 {
		cmds = append(cmds, m.track())
	}
	return tea.Batch(cmds...)
}

// track ends a refresh: the states it saw are compared with the recorded ones, and the changes alert.
func (m *Model) track() tea.Cmd {
	w, rows, snap, seeded := m.world, m.rows(), m.refresh.snap, m.refresh.seeded
	m.refresh.seeded = true
	return func() tea.Msg {
		alerts, ok := w.Track(rows, w.Target(), snap, seeded)
		if len(alerts) > 0 {
			w.Notify(alerts)
		}
		return trackedMsg{unread: w.Unread(rows), ok: ok, events: w.Count(mascots.TaskEvents(alerts, rows, snap))}
	}
}

func (m *Model) tracked(msg trackedMsg) tea.Cmd {
	m.unread = msg.unread
	r := &m.refresh
	r.running = false
	cmds := []tea.Cmd{m.rebuild(), m.petsCmd(true), m.celebrate(msg.events)}
	if r.queued {
		kind := r.queuedAs
		r.queued, r.queuedAs = false, quiet
		cmds = append(cmds, m.startRefresh(kind))
	}
	return tea.Batch(cmds...)
}

func (m *Model) spin() tea.Cmd {
	r := &m.refresh
	if !r.spinning {
		return nil
	}
	r.frame++
	if r.running || r.frame < minSpin {
		m.status = spinner(r.frame)
		return m.opts.After(spinEvery, spinMsg{})
	}
	r.spinning = false
	m.status = doneStatus
	return m.opts.After(doneFor, settleMsg{})
}

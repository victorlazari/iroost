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
// answers, then the states compared for alerts. An ask made meanwhile runs once after. A round waits patience for
// its machines, and none for one known not to answer: a later answer updates its own rows. No machine is asked
// twice at once.
type refreshState struct {
	running  bool
	inflight int
	snap     time.Time // when this refresh started: what it sees is that old
	seeded   bool      // the first refresh is done: later ones alert
	queued   bool
	queuedAs refreshKind
	spinning bool
	frame    int
	kind     refreshKind     // the running refresh's
	round    int             // counts the refreshes: an answer counts only for the one that asked
	asking   map[string]bool // the machines being asked; true: once more when it answers, a person asked meanwhile
	first    map[string]bool // machines the first comparison did not wait for: their first answer only records
	// readAt is when each machine's rows were asked for: how old what they say is.
	readAt map[string]time.Time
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
		name   string
		kind   profile.Kind
		raw    string
		err    error
		round  int
		waited bool      // its round waits for it, patience at most
		asked  time.Time // what it sees is that old
	}
	lateMsg    struct{ round int } // a round's patience is over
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
	patience    = 2 * time.Second // how long a refresh waits for its machines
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
	case lateMsg:
		return m.late(msg)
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
	r.running, r.kind = true, kind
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

// scan asks every profile whose machine is due, in parallel; a loud refresh asks them all.
func (m *Model) scan(msg loadedMsg) tea.Cmd {
	m.apply(msg.Loaded)
	m.input.last = msg.last
	r := &m.refresh
	r.snap = m.world.Now()
	r.round++
	r.inflight = 0
	cmds := []tea.Cmd{m.rebuild()}
	for _, name := range m.names {
		if _, busy := r.asking[name]; busy {
			if r.kind != quiet {
				r.asking[name] = true
			}
			continue
		}
		if !m.board.Due(name, r.snap) && r.kind != loud {
			continue
		}
		cmds = append(cmds, m.askMachine(name, !m.board.Down(name), r.snap))
	}
	if r.inflight > 0 {
		cmds = append(cmds, m.opts.After(patience, lateMsg{r.round}))
	} else {
		cmds = append(cmds, m.track())
	}
	return tea.Batch(cmds...)
}

// askMachine scans a profile's machine. waited: the running round counts its answer.
func (m *Model) askMachine(name string, waited bool, asked time.Time) tea.Cmd {
	r := &m.refresh
	if r.asking == nil {
		r.asking = map[string]bool{}
	}
	r.asking[name] = false
	if waited {
		r.inflight++
	}
	w, p, round := m.world, m.profiles[name], r.round
	return func() tea.Msg {
		raw, err := w.Scan(context.Background(), p)
		w.Keep(p.Name, raw, err != nil)
		return scanMsg{name: p.Name, kind: p.Type, raw: raw, err: err, round: round, waited: waited, asked: asked}
	}
}

// late ends a round that has waited long enough: its alerts and whatever was asked meanwhile do not wait for the
// machines still out.
func (m *Model) late(msg lateMsg) tea.Cmd {
	r := &m.refresh
	if msg.round != r.round || !r.running || r.inflight == 0 {
		return nil
	}
	r.inflight = 0
	return m.track()
}

// landed shows one machine's answer as soon as it is in: a slow machine holds up only its own rows. One its round
// no longer waits for has its states compared by itself.
func (m *Model) landed(msg scanMsg) tea.Cmd {
	r := &m.refresh
	cmds := []tea.Cmd{}
	if msg.err != nil {
		m.board.Failed(msg.name, msg.kind, msg.asked)
		delete(r.first, msg.name) // it has had its first word: what it answers after is compared as any
	} else {
		if r.readAt == nil {
			r.readAt = map[string]time.Time{}
		}
		r.readAt[msg.name] = msg.asked
		m.board.Landed(msg.name, msg.kind, collect.ParseSessions(msg.raw))
		cmds = append(cmds, m.paint(msg.name, false)) // a session new to the panel gets its theme
	}
	cmds = append(cmds, m.rebuild())
	once := r.asking[msg.name]
	delete(r.asking, msg.name)
	switch {
	case msg.waited && msg.round == r.round && r.inflight > 0:
		if r.inflight--; r.inflight == 0 {
			cmds = append(cmds, m.track())
		}
	case msg.err == nil && !r.running:
		r.running = true
		cmds = append(cmds, m.track())
	}
	if _, listed := m.profiles[msg.name]; once && listed {
		cmds = append(cmds, m.askMachine(msg.name, false, m.world.Now()))
	}
	return tea.Batch(cmds...)
}

// comparison is the rows that one call of Track takes: those of one age.
type comparison struct {
	rows   []collect.Rows
	at     time.Time // when they were asked for
	seeded bool      // false: they only record
}

// track ends a refresh: the states it saw are compared with the recorded ones, and the changes alert. A machine
// still being asked is left out: its rows are older than this round. Each machine's rows go with the time they were
// asked for, so an answer that came late never passes for as new as the round it lands in.
func (m *Model) track() tea.Cmd {
	r := &m.refresh
	w, all := m.world, m.rows()
	batches := []comparison{{at: r.snap, seeded: r.seeded}}
	add := func(row collect.Rows, seeded bool) {
		at, ok := r.readAt[row.Profile]
		if !ok {
			at = r.snap
		}
		for i := range batches {
			if batches[i].at.Equal(at) && batches[i].seeded == seeded {
				batches[i].rows = append(batches[i].rows, row)
				return
			}
		}
		batches = append(batches, comparison{[]collect.Rows{row}, at, seeded})
	}
	for _, row := range all {
		_, out := r.asking[row.Profile]
		switch {
		case out:
		case r.first[row.Profile] && row.Health == collect.Online:
			delete(r.first, row.Profile)
			add(row, false)
		default:
			add(row, r.seeded)
		}
	}
	if !r.seeded {
		r.first = map[string]bool{}
		for name := range r.asking {
			r.first[name] = true
		}
	}
	r.seeded = true
	return func() tea.Msg {
		var alerts []alert.Alert
		var events []mascots.Event
		ok := true
		for _, b := range batches {
			found, tracked := w.Track(b.rows, w.Target(), b.at, b.seeded)
			alerts, ok = append(alerts, found...), ok && tracked
			events = append(events, mascots.TaskEvents(found, b.rows, b.at)...)
		}
		if len(alerts) > 0 {
			w.Notify(alerts)
		}
		return trackedMsg{unread: w.Unread(all), ok: ok, events: w.Count(events)}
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

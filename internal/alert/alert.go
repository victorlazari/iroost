// Package alert decides when a session needs its person: it finished its reply (working, then idle) or shows a new
// question. Each session's last state is kept in the state folder (seen/PROFILE/NAME), shared by every open panel,
// zsh or Go, so one change alerts once however many panels are open. An alert marks the session unread
// (unread/PROFILE/NAME) until someone looks at it.
package alert

import (
	"strings"
	"time"

	"github.com/victorlazari/iroost/internal/collect"
)

// Kind is why a session needs its person.
type Kind string

const (
	Question Kind = "question" // it asks something new
	Done     Kind = "done"     // it finished its reply
)

// Alert is one session that changed into "needs you".
type Alert struct {
	Kind    Kind
	Profile string
	Session string
	Model   string
	Repo    string
	Branch  string
	Text    string
}

// Record is the alert as `iroost _notify` takes it.
func (a Alert) Record() string {
	return strings.Join([]string{string(a.Kind), a.Profile, a.Session, a.Model, a.Repo, a.Branch, a.Text}, "\x1f")
}

// seen is a session's state at the refresh that last recorded it.
type seen struct {
	at      float64 // that refresh's start, in seconds
	state   collect.State
	waitFor string
	exists  bool
	fresh   bool // written in the last minute: another panel keeps it
}

// judge says what changed between the recorded state and now.
func judge(prev seen, s collect.Session) Kind {
	if !prev.exists {
		return ""
	}
	if s.State == collect.Wait && !s.Exited() && (prev.state != collect.Wait || prev.waitFor != s.WaitFor) {
		return Question
	}
	if prev.state == collect.Work && s.State == collect.Idle {
		return Done
	}
	return ""
}

func newAlert(k Kind, profile string, s collect.Session) Alert {
	text := s.Detail
	if text == "" {
		text = s.Title
		if k == Question {
			text = s.WaitFor
		}
	}
	model := s.Model
	if model == "" {
		model = "claude"
	}
	return Alert{Kind: k, Profile: profile, Session: s.Name, Model: model, Repo: s.Repo(), Branch: s.Branch, Text: text}
}

// Tracker compares what a refresh saw with what was recorded.
type Tracker struct {
	Store    Store
	Now      func() time.Time
	LockWait time.Duration // how long to wait for another refresh's lock; 0: two seconds
}

// Track records the states a refresh saw and returns the alerts they make. snap is when that refresh started:
// what it saw is that old, and a session recorded by a later refresh is left alone. A panel's first refresh
// (seeded false) only records, and only what no other panel keeps, so it neither alerts for everything since it was
// last open nor eats a change another panel is due. Stale rows are what a machine said last: no alert comes from
// them and none of their sessions counts as ended. current, the session in the viewer, is read already.
// ok is false when another refresh held the lock: nothing was tracked, and the next refresh catches up.
func (t Tracker) Track(rows []collect.Rows, current string, snap time.Time, seeded bool) (alerts []Alert, ok bool) {
	wait := t.LockWait
	if wait == 0 {
		wait = 2 * time.Second
	}
	if !t.Store.lock(wait) {
		return nil, false
	}
	defer t.Store.unlock()
	pass := tracking{t: t, at: float64(snap.UnixNano()) / 1e9, current: current, seeded: seeded}
	for _, r := range rows {
		if r.Health != collect.Online {
			continue
		}
		live := map[string]bool{}
		for _, s := range r.Sessions {
			live[FileName(s.Name)] = true
			pass.session(r.Profile, s)
		}
		t.Store.sweep(r.Profile, live)
	}
	// The new states are kept last: a refresh killed before here repeats an alert, never loses one.
	for _, w := range pass.keep {
		t.Store.writeSeen(w.profile, w.s.Name, pass.at, w.s, t.Now())
	}
	return pass.alerts, true
}

// tracking is one refresh being compared with the recorded states.
type tracking struct {
	t       Tracker
	at      float64 // when the refresh started, in seconds
	current string  // the session in the viewer
	seeded  bool
	alerts  []Alert
	keep    []seenWrite
}

type seenWrite struct {
	profile string
	s       collect.Session
}

// session compares one session with its recorded state.
func (p *tracking) session(profile string, s collect.Session) {
	store, key := p.t.Store, profile+"/"+s.Name
	if key == p.current {
		store.Read(profile, s.Name)
	}
	prev := store.seen(profile, s.Name, p.t.Now())
	if prev.at > p.at {
		return // a newer refresh already recorded it
	}
	if p.seeded || !prev.fresh {
		p.keep = append(p.keep, seenWrite{profile, s})
	}
	k := judge(prev, s)
	if k == "" || !p.seeded {
		return
	}
	p.alerts = append(p.alerts, newAlert(k, profile, s))
	if key != p.current {
		store.markUnread(profile, s.Name, k)
	}
}

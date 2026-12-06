package collect

import (
	"time"

	"github.com/victorlazari/iroost/internal/profile"
)

// Health says how fresh a profile's rows are.
type Health string

const (
	Online Health = "online" // its machine answered the last ask
	Stale  Health = "stale"  // it did not: these are the rows it sent last
)

// Rows are one profile's sessions, as listed.
type Rows struct {
	Profile  string
	Kind     profile.Kind
	Health   Health
	Sessions []Session
}

// RetryDown is how long a machine that did not answer is left alone.
const RetryDown = time.Minute

type entry struct {
	kind     profile.Kind
	sessions []Session
	heard    bool // it answered at least once (or its last rows were seeded)
	downAt   time.Time
}

// Board is what every machine said last. It has one owner (the panel's model): collections run elsewhere and their
// results are handed to it.
type Board struct{ m map[string]*entry }

func NewBoard() *Board { return &Board{m: map[string]*entry{}} }

func (b *Board) at(name string) *entry {
	e := b.m[name]
	if e == nil {
		e = &entry{}
		b.m[name] = e
	}
	return e
}

// Landed records a machine's answer: these are its sessions now.
func (b *Board) Landed(name string, kind profile.Kind, sessions []Session) {
	*b.at(name) = entry{kind: kind, sessions: sessions, heard: true}
}

// Failed records that a machine did not answer: its last rows stay, stale.
func (b *Board) Failed(name string, now time.Time) { b.at(name).downAt = now }

// Seed shows a profile's rows from the last run before its machine has answered this one.
func (b *Board) Seed(name string, kind profile.Kind, sessions []Session, down bool, now time.Time) {
	e := entry{kind: kind, sessions: sessions, heard: true}
	if down {
		e.downAt = now
	}
	*b.at(name) = e
}

// Due reports whether a profile's machine should be asked now: always, unless it failed less than a minute ago.
func (b *Board) Due(name string, now time.Time) bool {
	e := b.m[name]
	return e == nil || e.downAt.IsZero() || now.Sub(e.downAt) >= RetryDown
}

// Rows lists the named profiles in order. One never heard from is left out until its machine answers.
func (b *Board) Rows(names []string) []Rows {
	var out []Rows
	for _, n := range names {
		e := b.m[n]
		if e == nil || !e.heard {
			continue
		}
		h := Online
		if !e.downAt.IsZero() {
			h = Stale
		}
		out = append(out, Rows{Profile: n, Kind: e.kind, Health: h, Sessions: e.sessions})
	}
	return out
}

// Drop forgets one session at once (it was just ended); the next answer says what the machine really has.
func (b *Board) Drop(name, session string) {
	e := b.m[name]
	if e == nil {
		return
	}
	kept := make([]Session, 0, len(e.sessions))
	for _, s := range e.sessions {
		if s.Name != session {
			kept = append(kept, s)
		}
	}
	e.sessions = kept
}

// Find looks a session up by profile and name.
func (b *Board) Find(name, session string) (Session, bool) {
	if e := b.m[name]; e != nil {
		for _, s := range e.sessions {
			if s.Name == session {
				return s, true
			}
		}
	}
	return Session{}, false
}

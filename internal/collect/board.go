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

// RetryDown is how long after it was asked a machine that did not answer is left alone by the panel's 15 s clock.
// No refresh waits for it, so asking costs little. It is a second short of the clock's period: at 15 s exactly, a
// few milliseconds of drift between two ticks would skip a round and make it 30.
const RetryDown = 14 * time.Second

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

// Failed records that a machine asked at now did not answer: its last rows stay, stale.
func (b *Board) Failed(name string, kind profile.Kind, now time.Time) {
	e := b.at(name)
	e.kind, e.downAt = kind, now
}

// Down reports whether a machine's last ask failed.
func (b *Board) Down(name string) bool {
	e := b.m[name]
	return e != nil && !e.downAt.IsZero()
}

// Seed shows a profile's rows from the last run before its machine has answered this one.
func (b *Board) Seed(name string, kind profile.Kind, sessions []Session, down bool, now time.Time) {
	e := entry{kind: kind, sessions: sessions, heard: true}
	if down {
		e.downAt = now
	}
	*b.at(name) = e
}

// Heard reports whether a machine ever answered (or its last rows were seeded).
func (b *Board) Heard(name string) bool {
	e := b.m[name]
	return e != nil && e.heard
}

// Due reports whether a profile's machine should be asked now: always, unless it failed less than RetryDown ago.
func (b *Board) Due(name string, now time.Time) bool {
	e := b.m[name]
	return e == nil || e.downAt.IsZero() || now.Sub(e.downAt) >= RetryDown
}

// Rows lists the named profiles in order. One whose machine was asked and never answered is listed, stale, with no
// sessions; one never asked is left out until it is.
func (b *Board) Rows(names []string) []Rows {
	var out []Rows
	for _, n := range names {
		e := b.m[n]
		if e == nil || !e.heard && e.downAt.IsZero() {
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

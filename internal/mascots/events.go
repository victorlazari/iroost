package mascots

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/victorlazari/iroost/internal/alert"
	"github.com/victorlazari/iroost/internal/collect"
)

// Kind is what happened to a session's work.
type Kind string

const (
	Finished Kind = "finished" // a task: the agent ended a reply (alert.Done)
	Merged   Kind = "merged"   // a pull request of the session's branch was merged
	Failed   Kind = "failed"   // a pull request of the session's branch started to fail its checks
)

// Event is one thing that happened to a session.
type Event struct {
	Kind    Kind
	Profile string
	Session string
	At      time.Time // when it happened, as well as it is known: a task's end
}

// Key is the session's key as the panel lists it.
func (e Event) Key() string { return e.Profile + "/" + e.Session }

// State is how the mascot reacts: a win celebrates, a failure is sad.
func (e Event) State() State {
	if e.Kind == Failed {
		return StateSad
	}
	return StateCelebrate
}

// TaskEvents are the alerts of replies that ended, with when each ended: the refresh's start less the seconds the
// session had been idle. Two sightings of one reply (another panel's, a refresh repeated after a crash) agree on
// that to within the scan's own delay, which is how CountTask knows them for one.
func TaskEvents(alerts []alert.Alert, rows []collect.Rows, snap time.Time) []Event {
	var events []Event
	for _, a := range alerts {
		if a.Kind != alert.Done {
			continue
		}
		idle := 0
		for _, r := range rows {
			for _, s := range r.Sessions {
				if r.Profile == a.Profile && s.Name == a.Session {
					idle = s.IdleSecs
				}
			}
		}
		events = append(events, Event{Kind: Finished, Profile: a.Profile, Session: a.Session, At: snap.Add(-time.Duration(idle) * time.Second)})
	}
	return events
}

// sameTask is how far apart two sightings of one task's end can be. A reply takes longer than that to produce.
const sameTask = 10 * time.Second

// CountTask counts a task that ended at at, unless it is the one last counted (its end is within sameTask of the
// recorded one): a repeated poll, a second panel or a refresh redone after a crash never count a task twice.
func (s Store) CountTask(profile, session string, at time.Time) (Stats, bool) {
	st := s.StatsOf(profile, session)
	end := at.UnixMilli()
	if st.TaskAt != 0 && end-st.TaskAt < sameTask.Milliseconds() && st.TaskAt-end < sameTask.Milliseconds() {
		return st, false
	}
	st.Tasks++
	st.TaskAt = end
	s.saveStats(profile, session, st)
	return st, true
}

// CountTasks counts each finished task once and returns the ones that were new.
func (s Store) CountTasks(events []Event) []Event {
	var fresh []Event
	for _, e := range events {
		if e.Kind != Finished {
			fresh = append(fresh, e)
		} else if _, counted := s.CountTask(e.Profile, e.Session, e.At); counted {
			fresh = append(fresh, e)
		}
	}
	return fresh
}

// PR is an open pull request as the watch sees it. Repo is the repository's name without its owner, which is how a
// session's folder is named.
type PR struct{ URL, Repo, Branch, Checks string }

// Ref is a session that can have pull requests: its folder's name and its branch.
type Ref struct{ Profile, Session, Repo, Branch string }

// Refs lists the sessions of rows.
func Refs(rows []collect.Rows) []Ref {
	var refs []Ref
	for _, r := range rows {
		for _, s := range r.Sessions {
			refs = append(refs, Ref{r.Profile, s.Name, s.Repo(), s.Branch})
		}
	}
	return refs
}

// seenPR is what the watch kept of a pull request the last time it was open.
type seenPR struct {
	Repo   string `json:"repo"`
	Branch string `json:"branch"`
	Checks string `json:"checks"`
	Asked  int    `json:"asked,omitempty"` // how often GitHub was asked what became of it, without an answer
}

// maxAsked is how often a pull request that left the open list is asked after before it is given up on.
const maxAsked = 3

func (s Store) watchPath() string { return filepath.Join(s.StateDir, "pr-watch.json") }

func (s Store) loadWatch() (map[string]seenPR, bool) {
	b, err := os.ReadFile(s.watchPath())
	if err != nil {
		return nil, false
	}
	var seen map[string]seenPR
	if json.Unmarshal(b, &seen) != nil {
		return nil, false
	}
	return seen, true
}

func (s Store) saveWatch(seen map[string]seenPR) {
	if os.MkdirAll(s.StateDir, 0o755) != nil {
		return
	}
	b, _ := json.Marshal(seen)
	tmp := s.watchPath() + ".tmp"
	if os.WriteFile(tmp, append(b, '\n'), 0o644) != nil || os.Rename(tmp, s.watchPath()) != nil {
		os.Remove(tmp)
	}
}

func failing(checks string) bool { return checks == "FAILURE" || checks == "ERROR" }

// WatchPRs compares the open pull requests with the ones it saw last (kept in StateDir/pr-watch.json, so a repeated
// poll or a restarted panel finds the same list and says nothing new) and returns what happened to the sessions
// whose folder and branch the pull requests are on:
//   - a pull request that was open and is not: state(url) says what became of it, and MERGED is a Merged event;
//     an answer that is no answer (offline) asks again next time, up to maxAsked times;
//   - one whose checks were not failing and are: a Failed event.
//
// The first list ever seen is only kept.
func (s Store) WatchPRs(open []PR, sessions []Ref, state func(url string) string) []Event {
	prev, known := s.loadWatch()
	next := map[string]seenPR{}
	var events []Event
	for _, p := range open {
		now := seenPR{Repo: p.Repo, Branch: p.Branch, Checks: p.Checks}
		if was, ok := prev[p.URL]; known && ok && !failing(was.Checks) && failing(p.Checks) {
			events = append(events, reach(sessions, now, Failed)...)
		}
		next[p.URL] = now
	}
	if known {
		events = append(events, resolve(prev, next, sessions, state)...)
	}
	s.saveWatch(next)
	return events
}

// reach is the kind of event for every session on the pull request's folder and branch.
func reach(sessions []Ref, p seenPR, kind Kind) []Event {
	var events []Event
	for _, r := range sessions {
		if r.Repo == p.Repo && r.Branch == p.Branch && p.Branch != "" {
			events = append(events, Event{Kind: kind, Profile: r.Profile, Session: r.Session})
		}
	}
	return events
}

// resolve asks what became of each pull request that was open and is not: a merge is an event, a close is nothing,
// and no answer keeps it (in next) to be asked again, until it has been asked maxAsked times.
func resolve(prev, next map[string]seenPR, sessions []Ref, state func(url string) string) []Event {
	var events []Event
	for _, url := range sortedKeys(prev) {
		if _, stillOpen := next[url]; stillOpen {
			continue
		}
		was := prev[url]
		switch state(url) {
		case "MERGED":
			events = append(events, reach(sessions, was, Merged)...)
		case "CLOSED":
		default:
			if was.Asked++; was.Asked < maxAsked {
				next[url] = was
			}
		}
	}
	return events
}

func sortedKeys(m map[string]seenPR) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// Package viewer points the viewer (the pane on the right) at a session. The viewer itself is still the zsh tool's
// `_viewer` loop: it and this package agree through small files in the state folder, named after the panel's ID.
// The rules are zsh's `_select`, without its fixed wait: a pick is acted on at once, and the panel's model debounces
// the picks the arrow keys make.
package viewer

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/victorlazari/iroost/internal/collect"
	"github.com/victorlazari/iroost/internal/profile"
	"github.com/victorlazari/iroost/scripts"
)

// SplitKey splits a row's key, PROFILE/SESSION. ok is false for anything that is not a session: a profile's heading
// (PROFILE/), a pull request or a section row (+...).
func SplitKey(key string) (prof, session string, ok bool) {
	prof, session, _ = strings.Cut(key, "/")
	return prof, session, prof != "" && session != "" && !strings.HasPrefix(prof, "+")
}

// Files are a panel's files in the state folder.
type Files struct {
	State string
	ID    string
}

func (f Files) path(name string) string { return filepath.Join(f.State, f.ID+"."+name) }

func (f Files) read(name string) string {
	b, _ := os.ReadFile(f.path(name))
	return strings.TrimRight(string(b), "\n")
}

func (f Files) write(name, content string) { _ = os.WriteFile(f.path(name), []byte(content), 0o644) }

// Target is the session the viewer shows, or is about to.
func (f Files) Target() string { return f.read("target") }

// On is the session the viewer's client is on, or is attaching; empty when that is not known.
func (f Files) On() string { return f.read("target.on") }

// Mode is how the panel and the viewer are laid out: ghostty (a split) or tmux (a layout).
func (f Files) Mode() string { return f.read("mode") }

// TakeFollow returns the session the viewer moved to by itself (the one it showed ended), once.
func (f Files) TakeFollow() string {
	key := f.read("follow")
	if key != "" {
		_ = os.Remove(f.path("follow"))
	}
	return key
}

// gotoFor is how long a request to come forward stands: a panel that was frozen must not take the keyboard late.
const gotoFor = 10 * time.Second

// TakeGoto returns, once, the request a click on a notification left for this panel (ID.goto): where the keyboard
// goes, "viewer" or empty for the panel. ok is false when there is none, or only a stale one.
func (f Files) TakeGoto(now time.Time) (where string, ok bool) {
	// Moved aside, then read: a newer request written meanwhile is left for the next time.
	if os.Rename(f.path("goto"), f.path("goto.taken")) != nil {
		return "", false
	}
	st, err := os.Stat(f.path("goto.taken"))
	if err != nil {
		return "", false
	}
	where = f.read("goto.taken")
	_ = os.Remove(f.path("goto.taken"))
	if now.Sub(st.ModTime()) > gotoFor {
		return "", false
	}
	return where, true
}

// Renamed moves the target, and the session the viewer's client is on, from a session's old key to its new one. It
// reports whether the target moved.
func (f Files) Renamed(old, renamed string) bool {
	if f.read("target.on") == old {
		f.write("target.on", renamed)
	}
	if f.read("target") != old {
		return false
	}
	f.write("target", renamed)
	return true
}

// Clear leaves the viewer with no session to show.
func (f Files) Clear() { f.write("target", "") }

var remoteID = regexp.MustCompile(`^[0-9a-f-]+$`)

// Remote is the remote's UUID when this panel is a browser's layout, else empty.
func (f Files) Remote() string {
	if u := f.read("remote"); remoteID.MatchString(u) {
		return u
	}
	return ""
}

// Snapshot is what the files say when a pick arrives.
type Snapshot struct {
	Target      string
	Detached    string // the session the person left with Ctrl-b d
	Hold        string // a session the panel created in the last 3 s
	On          string // the session the viewer's client is on, as far as is known
	Settled     bool   // the target was named a while ago: whatever was to bring the viewer there has had its time
	ViewerAlive bool
}

// Step is what a pick leads to.
type Step int

const (
	Ignore  Step = iota
	Respawn      // the viewer pane was closed: name the target and open a new pane
	Show         // name the target, and move the viewer's client there
	Retry        // the target again, and the viewer is not on it: it starts over
)

// Decide applies the rules. force is enter, a click or a new session; without it the pick is the highlight moving.
func Decide(s Snapshot, key string, force bool) Step {
	if _, _, ok := SplitKey(key); !ok {
		return Ignore
	}
	switch {
	// A click on another row, enter or a new session brings back a viewer pane that was closed.
	case (force || s.Target != key) && !s.ViewerAlive:
		return Respawn
	case s.Target == key:
		if force && s.On != key && s.Settled {
			return Retry
		}
		return Ignore
	case force || s.follows(key):
		return Show
	}
	return Ignore
}

// follows reports whether the viewer goes where the highlight went.
func (s Snapshot) follows(key string) bool {
	// Right after a new session, the panel briefly re-sends the old row: ignored.
	if s.Hold != "" && s.Hold != key {
		return false
	}
	// The session the viewer was detached from comes back only on enter or a click.
	return s.Detached != key
}

// Viewer acts on picks. Its function fields are the outside world.
type Viewer struct {
	Files
	Runner  collect.Runner
	Load    func(name string) (profile.Profile, error)
	Respawn func()                             // open a new viewer pane
	View    func(key string, st collect.State) // a browser's layout: its title names what the viewer shows, and its state
	Read    func(prof, session string)         // the session is looked at: no longer unread
	Release func()                             // end what the viewer is running, from this side: it then reads the target
	Alive   func(pid int) bool
	Now     func() time.Time
}

const (
	holdFor   = 3 * time.Second
	settleFor = 2 * time.Second // longer than a double click, and than a switch that works takes
	// SwitchWithin is how long a switch in place has to answer.
	SwitchWithin = 10 * time.Second
)

func (v Viewer) snapshot() Snapshot {
	s := Snapshot{Target: v.read("target"), Detached: v.read("target.detached"), On: v.read("target.on")}
	if st, err := os.Stat(v.path("target")); err == nil {
		s.Settled = v.Now().Sub(st.ModTime()) >= settleFor
	}
	if st, err := os.Stat(v.path("hold")); err == nil && v.Now().Sub(st.ModTime()) < holdFor {
		s.Hold = v.read("hold")
	}
	pid, err := strconv.Atoi(v.read("vpid"))
	s.ViewerAlive = err == nil && v.Alive(pid)
	return s
}

// Pick is a row chosen in the panel. Force is enter, a click or a new session; without it, the highlight moved.
type Pick struct {
	Key   string
	State collect.State // the session's state, for a browser's title
	Force bool
}

// Select points the viewer at a pick.
func (v Viewer) Select(ctx context.Context, pick Pick) { v.Point(pick)(ctx) }

// Point is Select in two halves. It names the target in the files at once, so a viewer that starts from now on shows
// the pick, and returns the rest: moving a viewer that is on another session, which asks its machine and may take as
// long as that does.
func (v Viewer) Point(pick Pick) (move func(context.Context)) {
	stay := func(context.Context) {}
	key := pick.Key
	snap := v.snapshot()
	step := Decide(snap, key, pick.Force)
	if step == Ignore {
		return stay
	}
	prof, session, _ := SplitKey(key)
	if step == Show {
		_ = os.Remove(v.path("target.detached"))
	}
	// Trying again names nothing new: the target's age is what tells a second click from a double one.
	if step != Retry {
		v.write("target", key)
	}
	v.Read(prof, session)
	v.View(key, pick.State)
	if step == Retry {
		return func(context.Context) {
			v.write("retry", "")
			v.Release()
		}
	}
	if step == Respawn {
		v.Respawn()
		return stay
	}
	was := snap.Target
	if was == "" {
		return stay // an idle viewer picks the target up by itself
	}
	return func(ctx context.Context) { v.move(ctx, was, key) }
}

// Lock takes the panel's lock of that name (ID.name), which every process of this computer respects, and returns
// how to give it back. A lock that cannot be taken is done without.
func (f Files) Lock(name string) (unlock func()) {
	file, err := os.OpenFile(f.path(name), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return func() {}
	}
	_ = syscall.Flock(int(file.Fd()), syscall.LOCK_EX)
	return func() { _ = file.Close() }
}

// move takes a viewer that is on the session was to the one of key. A machine that does not answer never holds it:
// the machine left behind is asked nothing, and a switch that does not happen is replaced by the viewer attaching.
func (v Viewer) move(ctx context.Context, was, key string) {
	prof, session, _ := SplitKey(key)
	wasProf, _, _ := strings.Cut(was, "/")
	if wasProf != prof {
		v.Release() // the viewer then attaches the new target
		return
	}
	p, err := v.Load(wasProf)
	if err != nil {
		return
	}
	// Same machine: switch the attached client in place; .on tells the viewer its client is on key now. Not one that
	// a later pick overtook.
	if v.read("target") != key {
		return
	}
	// Until the machine says so, what the client is on is not known: a switch may happen and its answer be lost.
	v.write("target.on", "")
	ctx, cancel := context.WithTimeout(ctx, SwitchWithin)
	defer cancel()
	out, _ := v.Runner.Run(ctx, p, scripts.Switch, v.ID, session)
	// A later pick while the machine answered: its own switch says what the client is on.
	if v.read("target") != key {
		return
	}
	if strings.TrimSpace(out) == "switched" {
		v.write("target.on", key)
		return
	}
	// .on was emptied above: naming key since, the viewer is attaching the pick by itself.
	if v.read("target.on") != key {
		v.Release()
	}
}

package layout

import (
	"context"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/victorlazari/iroost/internal/alert"
	"github.com/victorlazari/iroost/internal/collect"
	"github.com/victorlazari/iroost/internal/viewer"
)

// noPanel is _goto's exit code when no panel is open here.
const noPanel = 2

// keysWithin is how long after a click the keyboard may still be moved into the viewer: later, the person may be
// typing somewhere else. It bounds nothing else: a switch has its own limit (viewer.SwitchWithin).
const keysWithin = 3 * time.Second

// goTo is a click on a notification. args: PROFILE SESSION, or none (the panel only comes forward). The terminal
// app comes forward, the viewer is pointed at the session, the highlight follows (ID.follow), and the panel is asked
// to raise its window (ID.goto). The names come from another machine: the session is looked at only when that
// machine's last rows list it. This process was started by the notification, so it sends Ghostty no Apple events: a
// viewer that was closed is the panel's to bring back (raise).
//
// The keyboard goes into the viewer only when its pane cannot show another session, or the person would answer the
// wrong agent: at once when the viewer was closed or is on the session, else once it has got there, if that is soon
// (keysWithin). Until then the panel comes forward with the keyboard in the list, and a slow or sleeping machine
// delays nothing else.
func (b *box) goTo(args []string) int {
	prof, session, key := arg(args, 0), arg(args, 1), ""
	if len(args) == 2 && pathElement(prof) {
		if _, _, ok := viewer.SplitKey(prof + "/" + session); ok {
			key = prof + "/" + session
		}
	}
	id := b.panelFor(key)
	if id == "" {
		return noPanel
	}
	if b.goos == "darwin" {
		if app := appOf(b.mode(id), b.read(id, "term")); app != "" {
			b.front(app)
		}
	}
	files, start := viewer.Files{State: b.e.Paths.State, ID: id}, b.now()
	click := itoa(b.pid) + " " + strconv.FormatInt(start.UnixNano(), 10)
	// ID.click is the last click's: one that came before it asks for nothing more.
	unlock := files.Lock("click")
	b.write(id, "click", click)
	where, wait, move := "", false, func(context.Context) {}
	if key != "" && b.listed(prof, session) {
		// The viewer does nothing when it shows the session already: the mark is cleared here.
		alert.Store{Dir: b.e.Paths.State}.Read(prof, session)
		before, runs := files.Target(), b.viewerRuns(id)
		// ID.target before ID.goto: the panel may start a new viewer as soon as it reads the request.
		move = b.point(id, key, false)
		b.write(id, "follow", key)
		if !runs || before == key && b.read(id, "target.on") == key {
			where = "viewer"
		} else {
			wait = true
		}
	}
	asked := b.ask(id, where)
	unlock()
	if !asked {
		return b.e.Die("cannot ask the panel to come forward")
	}
	if wait {
		move(context.Background())
		b.follow(files, key, click, start)
	}
	return 0
}

// follow waits for the viewer to be on the session of key (ID.target.on: the switch said so, or the viewer is
// attaching it), then asks the panel to put the keyboard there. It gives up when another pick or click came, and
// keysWithin after the click: the keyboard stays in the list.
func (b *box) follow(files viewer.Files, key, click string, start time.Time) {
	id := files.ID
	for b.now().Sub(start) < keysWithin {
		unlock := files.Lock("click")
		mine := b.read(id, "click") == click && files.Target() == key
		there := mine && b.read(id, "target.on") == key
		if there {
			b.ask(id, "viewer")
		}
		unlock()
		if !mine || there {
			return
		}
		b.sleep(100 * time.Millisecond)
	}
}

// ask writes ID.goto, whole or not at all: the panel must never read half of it.
func (b *box) ask(id, where string) bool {
	tmp := b.file(id, "goto."+itoa(b.pid))
	if os.WriteFile(tmp, []byte(where), 0o644) == nil && os.Rename(tmp, b.file(id, "goto")) == nil {
		return true
	}
	_ = os.Remove(tmp)
	return false
}

// viewerRuns reports whether panel ID's viewer pane is there.
func (b *box) viewerRuns(id string) bool {
	pid, err := strconv.Atoi(b.read(id, "vpid"))
	return err == nil && b.alive(pid)
}

// pathElement reports whether name is one element of a path, and so stays in the folder it is joined to.
func pathElement(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.Contains(name, "/")
}

// panelFor is the open panel that takes a click: it runs, has ID.mode, is not a browser's (no ID.remote). The one
// whose ID.target is key wins, else the one whose ID.mode is newest. Empty: none.
func (b *box) panelFor(key string) string {
	best, newest := "", time.Time{}
	for id := range b.openPanels() {
		info, err := os.Stat(b.file(id, "mode"))
		if err != nil || b.exists(id, "remote") {
			continue
		}
		if key != "" && b.read(id, "target") == key {
			return id
		}
		if best == "" || info.ModTime().After(newest) {
			best, newest = id, info.ModTime()
		}
	}
	return best
}

// listed reports whether prof's last rows (raw-PROFILE) hold session. prof must be one path element.
func (b *box) listed(prof, session string) bool {
	if !pathElement(prof) {
		return false
	}
	for _, s := range collect.ParseSessions(readFile(b.state("raw-" + prof))) {
		if s.Name == session {
			return true
		}
	}
	return false
}

// raise is the panel's answer to ID.goto: its window, tab and split to the front. args: ID, then "viewer" when the
// keyboard goes to the viewer (one that was closed comes back first); without it, to the panel.
func (b *box) raise(args []string) int {
	id := arg(args, 0)
	me, tmux := b.read(id, "me"), b.mode(id) == "tmux"
	if b.goos == "darwin" {
		switch {
		case !tmux && me != "":
			_, _ = b.ghostty("activate\nfocus (terminal id \"" + quoted(me) + "\")")
		case tmux && b.read(id, "term") == "Apple_Terminal":
			clients, _ := b.tmux("list-clients", "-t", "iroost-"+id, "-F", "#{client_tty}")
			if tty, _, _ := strings.Cut(clients, "\n"); tty != "" {
				_, _ = b.osascript(raiseTerminalWindow(tty))
			}
		}
	}
	if arg(args, 1) == "viewer" {
		if !b.viewerRuns(id) {
			b.respawn([]string{id})
		}
		return b.focus([]string{id})
	}
	if tmux && me != "" {
		b.toPanel(id)
		_, _ = b.tmux("select-pane", "-t", me)
	}
	return 0
}

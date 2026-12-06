package layout

import (
	"fmt"
	"os"
	"time"

	"github.com/victorlazari/iroost/internal/profile"
	"github.com/victorlazari/iroost/scripts"
)

// The viewer is the pane on the right: a loop that attaches this terminal to the session the panel picked
// (ID.target), and waits when nothing is picked. The panel and the viewer agree through the panel's files:
//
//	ID.target           the session to show; empty: none
//	ID.target.on        the session the viewer's tmux client is on (a pick on the same machine switches it in place)
//	ID.target.detached  the session the person left with Ctrl-b d: it comes back only on enter or a click
//	ID.hold             a session the panel just created: waited for
//	ID.follow           the session the viewer moved to by itself, for the panel's highlight
//	ID.vpid             the viewer's process

const (
	clear = "\x1b[H\x1b[2J\x1b[3J"
	hints = "\n  \x1b[38;5;8m← pick a session in the panel: click it, or use the arrow keys\x1b[39m\n" +
		"  \x1b[38;5;8minside a session, Ctrl-b d leaves it (Ctrl-C goes to Claude)\x1b[39m\n"
)

// viewerFiles are what a viewer leaves nothing of when it ends.
var viewerFiles = []string{"target", "target.want", "target.detached", "target.on", "vpid"}

// viewer is panel ID's viewer, until it is ended.
func (b *box) viewer(args []string) int {
	id := arg(args, 0)
	defer b.remove(id, viewerFiles...)
	b.write(id, "vpid", itoa(b.pid))
	_ = os.Remove(b.file(id, "spawn"))
	fmt.Fprint(b.e.Stdout, "\x1b]2;iroost viewer\a")
	var ended []string
	for b.forever() {
		ended = b.viewerTurn(id, ended)
	}
	return 0
}

func (b *box) there(p profile.Profile, session string) bool {
	_, err := b.run(p, scripts.Has, session)
	return err == nil
}

// awaited: only a session the panel just created gets waited for (up to 30 s), and a click elsewhere ends the wait.
func (b *box) awaited(id, target string) bool {
	info, err := os.Stat(b.file(id, "hold"))
	return err == nil && b.now().Sub(info.ModTime()) < 30*time.Second && b.read(id, "hold") == target
}

// wait waits for a session that is being started. False: the panel picked another row meanwhile.
func (b *box) wait(id, target string, p profile.Profile, session string) bool {
	for n := 0; !b.there(p, session); n++ {
		if b.read(id, "target") != target {
			return false
		}
		if n == 0 {
			fmt.Fprintf(b.e.Stdout, "\n  starting %s ...\n", session)
		}
		if n == 60 {
			fmt.Fprintf(b.e.Stdout, "  %s did not start\n", session)
			b.sleep(2 * time.Second)
			break
		}
		b.sleep(500 * time.Millisecond)
	}
	return true
}

// viewerTurn shows the target until the person leaves it or it ends. ended are the sessions that ended in a row:
// the next one shown is the first in the panel's list that is not one of them.
func (b *box) viewerTurn(id string, ended []string) []string {
	target := b.read(id, "target")
	if target == "" {
		b.toPanel(id) // nothing to show: the panel (narrow: alone; after full: beside the viewer again)
		fmt.Fprint(b.e.Stdout, clear+hints)
		for b.read(id, "target") == "" {
			b.sleep(300 * time.Millisecond)
		}
		return ended
	}
	fmt.Fprint(b.e.Stdout, clear)
	prof, session := splitKey(target)
	gone := false
	if p, err := b.load(prof); err != nil {
		fmt.Fprintln(b.e.Stderr, "iroost:", err)
		b.sleep(3 * time.Second)
	} else {
		if b.awaited(id, target) && !b.wait(id, target, p, session) {
			return ended
		}
		b.write(id, "target.on", target)
		_ = b.tty(p, scripts.ViewerAttach, id, session)
		// Still on the current pick (Ctrl-b d, or it ended, after a switch in place): that is the session left.
		if on := b.read(id, "target.on"); on != "" && on == b.read(id, "target") {
			target = on
			_, session = splitKey(target)
		}
		gone = !b.there(p, session)
	}
	return b.left(id, target, gone, ended)
}

// left is what follows a session the viewer is no longer on.
func (b *box) left(id, target string, gone bool, ended []string) []string {
	if b.read(id, "target") != target {
		return nil // the panel already moved on
	}
	if !gone {
		// Detached (Ctrl-b d): wait for the next pick. The panel's refreshes re-send its highlighted row; .detached
		// keeps them from reattaching it.
		b.write(id, "target.detached", target)
		b.write(id, "target", "")
		return nil
	}
	// The session ended (from the menu, x, "end" typed in it, or anywhere else): show the first one left, and have
	// the panel move the highlight there.
	ended = append(ended, target)
	next := firstKey(readRaw(b.file(id, "cache")), ended)
	if next == "" {
		ended = nil
	} else {
		b.write(id, "follow", next)
		b.remoteLast(id, next)
	}
	b.write(id, "target", next)
	b.toPanel(id) // back to the list
	return ended
}

func readRaw(path string) string {
	text, _ := os.ReadFile(path)
	return string(text)
}

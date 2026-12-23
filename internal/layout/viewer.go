package layout

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/victorlazari/iroost/internal/machine"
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
//	ID.retry            start over: the panel ended what the viewer was running, or the row was clicked again

const (
	clear = "\x1b[H\x1b[2J\x1b[3J"
	hints = "\n  \x1b[38;5;8m← pick a session in the panel: click it, or use the arrow keys\x1b[39m\n" +
		"  \x1b[38;5;8minside a session, Ctrl-b d leaves it (Ctrl-C goes to Claude)\x1b[39m\n"
)

// viewerFiles are what a viewer leaves nothing of when it ends.
var viewerFiles = []string{"target", "target.want", "target.detached", "target.on", "vpid", "retry"}

// viewer is panel ID's viewer, until it is ended.
func (b *box) viewer(args []string) int {
	id := arg(args, 0)
	defer b.remove(id, viewerFiles...)
	b.write(id, "vpid", itoa(b.pid))
	_ = os.Remove(b.file(id, "spawn"))
	fmt.Fprint(b.e.Stdout, "\x1b]2;iroost viewer\a")
	var w watch
	for b.forever() {
		w = b.viewerTurn(id, w)
	}
	return 0
}

// presence is what a machine says about a session.
type presence int

const (
	there  presence = iota
	gone            // tmux answered: there is no such session
	silent          // nothing answered: the session may well be running
)

// probeWithin is how long a machine has to say whether a session is there.
const probeWithin = 8 * time.Second

// exitCode is the code a program ended with; -1 when err has none (a signal, or it never ran).
func exitCode(err error) int {
	var exit interface{ ExitCode() int }
	if errors.As(err, &exit) {
		return exit.ExitCode()
	}
	return -1
}

// present asks the machine about a session, for as long as ctx and probeWithin allow. Only tmux's own "no" (exit 1)
// says the session is gone: ssh's failures, a signal and the limit are silence.
func (b *box) present(ctx context.Context, p profile.Profile, session string) presence {
	ctx, cancel := context.WithTimeout(ctx, probeWithin)
	defer cancel()
	switch _, err := b.run(ctx, p, scripts.Has, session); {
	case err == nil:
		return there
	case exitCode(err) == 1:
		return gone
	}
	return silent
}

// moved reports whether what the viewer is doing for target is no longer wanted: another row was picked, or it is to
// start over.
func (b *box) moved(id, target string) bool {
	return b.read(id, "target") != target || b.exists(id, "retry")
}

// probe is present, ended as soon as it runs when the panel has moved on: a pick that came just before the probe's
// process existed gave the release nothing to end.
func (b *box) probe(ctx context.Context, id, target string, p profile.Profile, session string) presence {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	return b.present(machine.WhenStarted(ctx, func() {
		if b.moved(id, target) {
			cancel()
		}
	}), p, session)
}

// awaited: only a session the panel just created gets waited for (up to 30 s), and a click elsewhere ends the wait.
func (b *box) awaited(id, target string) bool {
	info, err := os.Stat(b.file(id, "hold"))
	return err == nil && b.now().Sub(info.ModTime()) < 30*time.Second && b.read(id, "hold") == target
}

const (
	startWithin  = 30 * time.Second // how long a session being started is waited for
	startProbeAt = 2 * time.Second  // the least a probe near the end of that is given
)

// waited is how waiting for a session being started ended.
type waited int

const (
	ready   waited = iota // attach: it is there, or it is time to say it did not start
	movedOn               // the panel picked another row
	again                 // its row was clicked again: start over
	unheard               // its machine does not answer
)

// wait waits for a session that is being started, for startWithin in all, whatever each question takes.
func (b *box) wait(id, target string, p profile.Profile, session string) waited {
	b.remove(id, "retry")
	end := b.now().Add(startWithin)
	for said := false; ; {
		if b.read(id, "target") != target {
			return movedOn
		}
		if b.exists(id, "retry") {
			return again
		}
		ctx, cancel := context.WithTimeout(context.Background(), max(end.Sub(b.now()), startProbeAt))
		answer := b.probe(ctx, id, target, p, session)
		cancel()
		if b.moved(id, target) {
			continue
		}
		if answer == there {
			return ready
		}
		if !said {
			said = true
			fmt.Fprintf(b.e.Stdout, "\n  starting %s ...\n", session)
		}
		if !b.now().Before(end) {
			if answer == silent {
				return unheard
			}
			fmt.Fprintf(b.e.Stdout, "  %s did not start\n", session)
			b.sleep(2 * time.Second)
			return ready
		}
		for i := 0; i < 5 && !b.moved(id, target); i++ {
			b.sleep(100 * time.Millisecond)
		}
	}
}

// watch is what the viewer carries from one turn to the next.
type watch struct {
	ended  []string // the sessions that ended in a row: the next one shown is the first that is not one of them
	silent int      // how many times in a row the machine did not answer
}

// tidyTerminal puts the terminal back after a command that did not end well: out of the alternate screen, no mouse reports,
// the cursor shown.
const tidyTerminal = "\x1b[?1049l\x1b[?1000l\x1b[?1002l\x1b[?1003l\x1b[?1006l\x1b[?25h"

// viewerTurn shows the target until the person leaves it or it ends.
func (b *box) viewerTurn(id string, w watch) watch {
	target := b.read(id, "target")
	if target == "" {
		b.toPanel(id) // nothing to show: the panel (narrow: alone; after full: beside the viewer again)
		fmt.Fprint(b.e.Stdout, clear+hints)
		for b.read(id, "target") == "" {
			b.sleep(100 * time.Millisecond) // short: a click moves the keyboard once the viewer is there
		}
		return w
	}
	fmt.Fprint(b.e.Stdout, clear)
	prof, session := splitKey(target)
	p, err := b.load(prof)
	if err != nil {
		fmt.Fprintln(b.e.Stderr, "iroost:", err)
		b.sleep(3 * time.Second)
		return watch{ended: b.left(id, target, false, w.ended)}
	}
	if b.awaited(id, target) {
		switch b.wait(id, target, p, session) {
		case movedOn:
			return watch{ended: w.ended}
		case again:
			return w
		case unheard:
			return b.unanswered(id, target, prof, session, w)
		}
	}
	b.write(id, "target.on", target)
	b.remove(id, "retry")
	if b.read(id, "target") != target {
		return watch{}
	}
	if p.Type == profile.SSH {
		fmt.Fprintf(b.e.Stdout, "\n  connecting to %s ...\n", prof)
	}
	// The release finds no child to end for a pick that came after the read above and before the attach's process: that
	// one is ended here. Not one that is on the pick already, by a switch in place.
	cut := false
	err = b.tty(p, func() bool {
		now := b.read(id, "target")
		cut = now != target && (now == "" || b.read(id, "target.on") != now)
		return cut
	}, scripts.ViewerAttach, id, session)
	if err != nil {
		fmt.Fprint(b.e.Stdout, tidyTerminal)
	}
	if cut {
		return watch{}
	}
	// Still on the current pick (Ctrl-b d, or it ended, after a switch in place): that is the session left.
	if on := b.read(id, "target.on"); on != "" && on == b.read(id, "target") {
		target = on
		_, session = splitKey(target)
	}
	// Before any question: the machine being left may not answer.
	if b.moved(id, target) {
		return watch{}
	}
	// ssh's own failure says enough.
	answer := silent
	if p.Type != profile.SSH || exitCode(err) != 255 {
		answer = b.probe(context.Background(), id, target, p, session)
		if b.moved(id, target) {
			return watch{}
		}
	}
	if answer == silent {
		return b.unanswered(id, target, prof, session, w)
	}
	return watch{ended: b.left(id, target, answer == gone, w.ended)}
}

// retryPause is how long a silent machine is left before the next try.
func retryPause(before int) time.Duration {
	if before == 0 {
		return 3 * time.Second
	}
	return 10 * time.Second
}

// short is s cut to at most n runes, for a line of a narrow pane.
func short(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-3]) + "..."
	}
	return s
}

// unanswered stays on a session whose machine does not answer: it says so, and returns when it is time to try again,
// at once when its row is clicked or another is picked. The highlight and the target stay where they are.
func (b *box) unanswered(id, target, prof, session string, w watch) watch {
	b.write(id, "target.on", "")
	pause := retryPause(w.silent)
	fmt.Fprintf(b.e.Stdout, clear+"\n  %s is not answering.\n  %s keeps running there. Trying again in %d s.\n"+
		"  Click its row to try now, or pick another row.\n", short(prof, 40), short(session, 24), int(pause.Seconds()))
	for waited := time.Duration(0); waited < pause; waited += 200 * time.Millisecond {
		b.sleep(200 * time.Millisecond)
		if b.read(id, "target") != target {
			return watch{}
		}
		if b.exists(id, "retry") {
			b.remove(id, "retry")
			break
		}
	}
	return watch{ended: w.ended, silent: w.silent + 1}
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

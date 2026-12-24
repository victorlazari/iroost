package layout

import (
	"context"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/victorlazari/iroost/internal/machine"
	"github.com/victorlazari/iroost/internal/profile"
	"github.com/victorlazari/iroost/scripts"
)

// exitErr is how a program that did not succeed says so: its exit code, -1 when a signal ended it.
type exitErr int

func (e exitErr) Error() string { return "exit status " + strconv.Itoa(int(e)) }
func (e exitErr) ExitCode() int { return int(e) }

// machineOf gives the world a machine: the sessions it has, and what an attach does.
type machineOf struct {
	sessions map[string]bool
	attached []string
	onAttach func(session string)
	asked    int
	silent   bool     // it does not answer: a probe fails as ssh does
	starting func()   // runs before an attach's command does: a pick landing between the viewer's check and its child
	cut      []string // the attaches ended as soon as they started
}

func (w *world) machine() *machineOf {
	m := &machineOf{sessions: map[string]bool{}}
	w.box.run = func(ctx context.Context, p profile.Profile, script string, args ...string) (string, error) {
		machine.Started(ctx)
		if script != scripts.Has {
			w.t.Errorf("ran %q", script)
		}
		m.asked++
		switch {
		case ctx.Err() != nil:
			return "", exitErr(-1)
		case m.silent:
			return "", exitErr(255)
		case m.sessions[args[0]]:
			return "", nil
		}
		return "", exitErr(1)
	}
	w.box.tty = func(p profile.Profile, overtaken func() bool, script string, args ...string) error {
		if script != scripts.ViewerAttach {
			w.t.Errorf("attached with %q", script)
		}
		m.attached = append(m.attached, p.Name+":"+strings.Join(args, ","))
		if m.starting != nil {
			m.starting()
		}
		if overtaken() {
			m.cut = append(m.cut, p.Name+":"+args[1])
			return exitErr(-1)
		}
		if m.silent {
			return exitErr(255)
		}
		if m.onAttach != nil {
			m.onAttach(args[1])
		}
		return nil
	}
	return m
}

func TestAViewerWithNothingToShowSaysHowToPickAndWaits(t *testing.T) {
	w := fake(t)
	w.write("7", "me", "%1")
	w.write("7", "narrow", "")
	sleeps := 0
	w.box.sleep = func(d time.Duration) {
		if d != 100*time.Millisecond {
			t.Errorf("slept %v", d)
		}
		if sleeps++; sleeps == 3 {
			w.write("7", "target", "mac/a")
		}
	}
	w.viewerTurn("7", watch{})
	out := w.out.String()
	if !strings.Contains(out, "← pick a session in the panel: click it, or use the arrow keys") ||
		!strings.Contains(out, "inside a session, Ctrl-b d leaves it (Ctrl-C goes to Claude)") || sleeps != 3 {
		t.Fatalf("%q after %d sleeps", out, sleeps)
	}
	w.mustRun("select-pane -Z -t %1") // the panel, alone in a narrow layout
}

func TestAViewerAttachesToTheTargetAndWaitsAgainAfterCtrlBD(t *testing.T) {
	w := fake(t)
	w.profile("mac", "type=local\n")
	m := w.machine()
	m.sessions["a"] = true
	w.write("7", "target", "mac/a")
	m.onAttach = func(string) {
		if got := w.read("7", "target.on"); got != "mac/a" {
			t.Errorf("while attached, the client is on %q", got)
		}
	}
	ended := w.viewerTurn("7", watch{ended: []string{"mac/old"}})
	if !reflect.DeepEqual(m.attached, []string{"mac:7,a"}) {
		t.Fatalf("attached %q", m.attached)
	}
	// Detached: the panel's refreshes re-send its highlighted row; .detached keeps them from reattaching it.
	if w.read("7", "target.detached") != "mac/a" || w.read("7", "target") != "" || !w.exists("7", "target") || ended.ended != nil {
		t.Fatalf("detached %q, target %q, ended %q", w.read("7", "target.detached"), w.read("7", "target"), ended.ended)
	}
}

func TestAViewerMovesToTheFirstSessionLeftWhenItsOwnEnds(t *testing.T) {
	w := fake(t)
	w.profile("mac", "type=local\n")
	w.write("7", "me", "%1")
	w.write("7", "narrow", "")
	m := w.machine()
	m.sessions["a"] = true
	m.onAttach = func(s string) { delete(m.sessions, s) } // the session ends while shown
	w.write("7", "target", "mac/a")
	w.write("7", "cache", "\x00mac/\t\x00mac/a\t\x00mac/b\t\x00")
	ended := w.viewerTurn("7", watch{})
	if w.read("7", "target") != "mac/b" || w.read("7", "follow") != "mac/b" || !reflect.DeepEqual(ended.ended, []string{"mac/a"}) {
		t.Fatalf("target %q, follow %q, ended %q", w.read("7", "target"), w.read("7", "follow"), ended.ended)
	}
	w.mustRun("select-pane -Z -t %1") // back to the list
	if w.exists("7", "target.detached") {
		t.Error("an ended session is not a detached one")
	}

	// The last one ended too: nothing left to show.
	m.sessions["b"] = true
	ended = w.viewerTurn("7", ended)
	if w.read("7", "target") != "" || ended.ended != nil || w.exists("7", "target.detached") {
		t.Fatalf("target %q, ended %q", w.read("7", "target"), ended.ended)
	}
}

func TestAViewerLeavesThePanelsNewPickAlone(t *testing.T) {
	w := fake(t)
	w.profile("mac", "type=local\n")
	m := w.machine()
	m.sessions["a"] = true
	m.onAttach = func(string) { w.write("7", "target", "srv/x") } // a click on another machine's row detached it
	w.write("7", "target", "mac/a")
	ended := w.viewerTurn("7", watch{ended: []string{"mac/old"}})
	if w.read("7", "target") != "srv/x" || w.exists("7", "target.detached") || ended.ended != nil {
		t.Fatalf("target %q, ended %q", w.read("7", "target"), ended.ended)
	}
}

func TestAViewerSwitchedInPlaceIsOnTheNewSessionWhenItIsLeft(t *testing.T) {
	w := fake(t)
	w.profile("mac", "type=local\n")
	m := w.machine()
	m.sessions["a"], m.sessions["b"] = true, true
	// The panel switched the client to b on the same machine (target and .on both say so), then Ctrl-b d.
	m.onAttach = func(string) { w.write("7", "target", "mac/b"); w.write("7", "target.on", "mac/b") }
	w.write("7", "target", "mac/a")
	w.viewerTurn("7", watch{})
	if got := w.read("7", "target.detached"); got != "mac/b" {
		t.Fatalf("detached from %q", got)
	}
}

func TestAViewerWaitsForASessionThePanelJustCreated(t *testing.T) {
	w := fake(t)
	w.profile("mac", "type=local\n")
	m := w.machine()
	w.write("7", "target", "mac/new")
	w.write("7", "hold", "mac/new")
	sleeps := 0
	w.box.sleep = func(time.Duration) {
		if sleeps++; sleeps == 2 {
			m.sessions["new"] = true
		}
	}
	w.viewerTurn("7", watch{})
	if !reflect.DeepEqual(m.attached, []string{"mac:7,new"}) || strings.Count(w.out.String(), "starting new ...") != 1 {
		t.Fatalf("attached %q, said %q", m.attached, w.out.String())
	}
}

func TestAViewerStopsWaitingWhenThePanelMovesOnOrAfterHalfAMinute(t *testing.T) {
	w := fake(t)
	w.profile("mac", "type=local\n")
	m := w.machine()
	w.write("7", "target", "mac/new")
	w.write("7", "hold", "mac/new")
	w.box.sleep = func(time.Duration) { w.write("7", "target", "mac/other") }
	ended := w.viewerTurn("7", watch{ended: []string{"mac/x"}})
	if len(m.attached) != 0 || !reflect.DeepEqual(ended.ended, []string{"mac/x"}) {
		t.Fatalf("a click elsewhere ends the wait: attached %q, ended %q", m.attached, ended.ended)
	}

	w = fake(t)
	w.profile("mac", "type=local\n")
	m = w.machine()
	w.write("7", "target", "mac/new")
	w.write("7", "hold", "mac/new")
	w.clock()
	w.viewerTurn("7", watch{})
	if !strings.Contains(w.out.String(), "  new did not start") || w.slept != 60*500*time.Millisecond+2*time.Second {
		t.Fatalf("said %q after %v", w.out.String(), w.slept)
	}
}

func TestAViewerDoesNotWaitForAnOldHoldOrAnotherSessions(t *testing.T) {
	for name, setup := range map[string]func(w *world){
		"old":     func(w *world) { w.write("7", "hold", "mac/gone"); old(t, w.file("7", "hold"), 31*time.Second) },
		"another": func(w *world) { w.write("7", "hold", "mac/other") },
		"none":    func(*world) {},
	} {
		w := fake(t)
		w.profile("mac", "type=local\n")
		m := w.machine()
		w.write("7", "target", "mac/gone")
		setup(w)
		w.viewerTurn("7", watch{})
		if w.slept != 0 || strings.Contains(w.out.String(), "starting") {
			t.Errorf("%s: waited %v", name, w.slept)
		}
		if w.read("7", "target") != "" {
			t.Errorf("%s: a session that is not there is an ended one: %q", name, w.read("7", "target"))
		}
		_ = m
	}
}

func TestAViewerWhoseProfileIsGoneWaitsAndLetsGo(t *testing.T) {
	w := fake(t)
	m := w.machine()
	w.write("7", "target", "nope/a")
	w.viewerTurn("7", watch{})
	if w.slept != 3*time.Second || len(m.attached) != 0 || m.asked != 0 {
		t.Fatalf("slept %v, attached %q", w.slept, m.attached)
	}
	if w.read("7", "target.detached") != "nope/a" || w.read("7", "target") != "" {
		t.Fatalf("target %q", w.read("7", "target"))
	}
}

func TestTheViewerNotesItselfRunsUntilEndedAndCleansUp(t *testing.T) {
	w := fake(t)
	os.Mkdir(w.file("7", "spawn"), 0o755)
	turns := 0
	w.box.sleep = func(time.Duration) {
		if turns++; turns == 1 {
			if got := w.read("7", "vpid"); got != "4242" {
				t.Errorf("vpid %q", got)
			}
			if w.exists("7", "spawn") {
				t.Error("the respawn's turn was not given back")
			}
		}
		w.write("7", "target", "nope/a")
	}
	w.box.forever = func() bool { return turns < 2 }
	if code := w.viewer([]string{"7"}); code != 0 {
		t.Fatal(code)
	}
	if !strings.HasPrefix(w.out.String(), "\x1b]2;iroost viewer\a") {
		t.Errorf("title: %q", w.out.String())
	}
	for _, ext := range []string{"target", "target.want", "target.detached", "target.on", "vpid", "retry"} {
		if w.exists("7", ext) {
			t.Errorf("left %s behind", ext)
		}
	}
}

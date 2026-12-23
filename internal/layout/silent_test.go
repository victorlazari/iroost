package layout

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/victorlazari/iroost/internal/machine"
	"github.com/victorlazari/iroost/internal/profile"
	"github.com/victorlazari/iroost/scripts"
)

// clock makes the world's time the time it has slept: nothing is waited for.
func (w *world) clock() (advance func(time.Duration)) {
	start := time.Now()
	var spent time.Duration
	w.box.now = func() time.Time { return start.Add(w.slept + spent) }
	return func(d time.Duration) { spent += d }
}

// remote is a world with an SSH profile and a session picked on it.
func remote(t *testing.T) (*world, *machineOf) {
	w := fake(t)
	w.profile("srv", "type=ssh\nhost=u@h\n")
	m := w.machine()
	m.sessions["a"] = true
	w.write("7", "target", "srv/a")
	return w, m
}

const words = "srv is not answering."

func TestASilentMachineKeepsThePickAndIsTriedAgain(t *testing.T) {
	w, m := remote(t)
	m.silent = true
	got := w.viewerTurn("7", watch{ended: []string{"srv/old"}})
	if m.asked != 0 {
		t.Errorf("ssh itself failed: nothing more to ask, asked %d", m.asked)
	}
	if w.read("7", "target") != "srv/a" || w.exists("7", "follow") || w.read("7", "target.on") != "" ||
		w.exists("7", "target.detached") || !reflect.DeepEqual(got, watch{ended: []string{"srv/old"}, silent: 1}) {
		t.Fatalf("target %q on %q, %+v", w.read("7", "target"), w.read("7", "target.on"), got)
	}
	out := w.out.String()
	for _, want := range []string{"connecting to srv ...", "\x1b[?1049l", words,
		"a keeps running there. Trying again in 3 s.", "Click its row to try now, or pick another row."} {
		if !strings.Contains(out, want) {
			t.Errorf("did not print %q: %q", want, out)
		}
	}
	if w.slept != 3*time.Second {
		t.Errorf("slept %v", w.slept)
	}

	w.slept = 0
	got = w.viewerTurn("7", got)
	if !reflect.DeepEqual(m.attached, []string{"srv:7,a", "srv:7,a"}) || w.slept != 10*time.Second || got.silent != 2 ||
		!strings.Contains(w.out.String(), "Trying again in 10 s.") {
		t.Fatalf("attached %q, slept %v", m.attached, w.slept)
	}

	m.silent = false
	got = w.viewerTurn("7", got)
	if got.silent != 0 {
		t.Errorf("it answered: %+v", got)
	}
}

func TestEveryLineAboutASilentMachineFitsANarrowPane(t *testing.T) {
	w := fake(t)
	name := strings.Repeat("p", 80)
	w.profile(name, "type=ssh\nhost=u@h\n")
	m := w.machine()
	m.silent = true
	w.write("7", "target", name+"/"+strings.Repeat("s", 80))
	w.viewerTurn("7", watch{silent: 1})
	_, said, _ := strings.Cut(w.out.String(), "\x1b[3J\n  p")
	for _, line := range strings.Split("p"+said, "\n") {
		if n := len([]rune(line)); n > 70 {
			t.Errorf("%d columns: %q", n+2, line)
		}
	}
}

// A probe can be the one to say nothing: the attach ended some other way and then the machine does not answer.
func TestAProbeWithNoAnswerIsNotAnEndedSession(t *testing.T) {
	w, m := remote(t)
	m.onAttach = func(string) { m.silent = true }
	w.write("7", "cache", "\x00srv/a\t\x00srv/b\t\x00")
	got := w.viewerTurn("7", watch{})
	if w.read("7", "target") != "srv/a" || w.exists("7", "follow") || got.silent != 1 || !strings.Contains(w.out.String(), words) {
		t.Fatalf("target %q, %+v", w.read("7", "target"), got)
	}
}

func TestAPickEndsThePauseAtOnce(t *testing.T) {
	w, m := remote(t)
	m.silent = true
	w.box.sleep = func(d time.Duration) {
		if d != 200*time.Millisecond {
			t.Errorf("slept %v at once", d)
		}
		w.slept += d
		w.write("7", "target", "mac/b")
	}
	got := w.viewerTurn("7", watch{silent: 1})
	if w.slept != 200*time.Millisecond || !reflect.DeepEqual(got, watch{}) || w.read("7", "target") != "mac/b" {
		t.Fatalf("slept %v, %+v", w.slept, got)
	}
}

func TestAClickOnItsRowEndsThePauseAtOnce(t *testing.T) {
	w, m := remote(t)
	m.silent = true
	w.box.sleep = func(d time.Duration) {
		w.slept += d
		w.write("7", "retry", "")
	}
	got := w.viewerTurn("7", watch{})
	if w.slept != 200*time.Millisecond || w.exists("7", "retry") || got.silent != 1 || w.read("7", "target") != "srv/a" {
		t.Fatalf("slept %v, %+v", w.slept, got)
	}
}

func TestTheMachineLeftBehindIsAskedNothing(t *testing.T) {
	w, m := remote(t)
	m.onAttach = func(string) { w.write("7", "target", "mac/b") }
	got := w.viewerTurn("7", watch{})
	if m.asked != 0 || !reflect.DeepEqual(got, watch{}) || w.read("7", "target") != "mac/b" {
		t.Fatalf("asked %d, %+v", m.asked, got)
	}
}

// What the release ends is not the person leaving: the viewer starts over, even with the same target (a failed switch,
// or a pick away and back before the viewer looked).
func TestAnAttachThatWasReleasedIsStartedAgainNotLeft(t *testing.T) {
	w, m := remote(t)
	m.onAttach = func(string) { w.write("7", "retry", "") }
	w.viewerTurn("7", watch{})
	if w.read("7", "target") != "srv/a" || w.exists("7", "target.detached") || m.asked != 0 {
		t.Fatalf("target %q, asked %d", w.read("7", "target"), m.asked)
	}
	m.onAttach = func(string) {
		if w.exists("7", "retry") {
			t.Error("the next attach starts clean")
		}
	}
	w.viewerTurn("7", watch{})
	if len(m.attached) != 2 || w.read("7", "target.detached") != "srv/a" {
		t.Fatalf("attached %q", m.attached)
	}
}

// The race the release cannot see: a pick after the viewer read the target and before its child exists.
func TestAPickBeforeTheAttachStartedEndsIt(t *testing.T) {
	for name, pick := range map[string]func(w *world){
		"another machine": func(w *world) { w.write("7", "target", "mac/b") },
		"cleared":         func(w *world) { w.write("7", "target", ""); w.write("7", "target.on", "") },
		// A switch in place that found no client yet leaves .on empty.
		"the same machine": func(w *world) { w.write("7", "target", "srv/b"); w.write("7", "target.on", "") },
	} {
		w, m := remote(t)
		m.starting = func() { pick(w) }
		want := func() string { return w.read("7", "target") }
		got := w.viewerTurn("7", watch{})
		if !reflect.DeepEqual(m.cut, []string{"srv:a"}) || m.asked != 0 || !reflect.DeepEqual(got, watch{}) ||
			want() == "srv/a" || w.exists("7", "target.detached") {
			t.Errorf("%s: cut %q, asked %d, target %q", name, m.cut, m.asked, want())
		}
	}
}

func TestAnAttachThatIsOnTheCurrentTargetIsNeverEnded(t *testing.T) {
	for name, start := range map[string]func(w *world){
		"nothing happened": func(*world) {},
		"switched there":   func(w *world) { w.write("7", "target", "srv/b"); w.write("7", "target.on", "srv/b") },
	} {
		w, m := remote(t)
		m.starting = func() { start(w) }
		w.viewerTurn("7", watch{})
		if len(m.cut) != 0 {
			t.Errorf("%s: cut %q", name, m.cut)
		}
	}
}

func TestAProbeThatStartsAfterAPickIsEndedAtOnce(t *testing.T) {
	w, _ := remote(t)
	var cut bool
	w.box.run = func(ctx context.Context, _ profile.Profile, _ string, _ ...string) (string, error) {
		w.write("7", "target", "mac/b") // lands before the probe's process is there to be ended
		machine.Started(ctx)
		cut = ctx.Err() != nil
		return "", exitErr(-1)
	}
	w.box.tty = func(profile.Profile, func() bool, string, ...string) error { return nil }
	w.viewerTurn("7", watch{})
	if !cut || w.read("7", "target") != "mac/b" || strings.Contains(w.out.String(), words) {
		t.Fatalf("cut %v, said %q", cut, w.out.String())
	}
}

// waitingFor is a world whose picked session was just created, on a machine whose probes take what they are given.
func waitingFor(t *testing.T) (*world, *machineOf, *[]time.Duration) {
	w := fake(t)
	advance := w.clock()
	w.profile("srv", "type=ssh\nhost=u@h\n")
	m := w.machine()
	w.write("7", "target", "srv/new")
	w.write("7", "hold", "srv/new")
	probes := &[]time.Duration{}
	w.box.run = func(ctx context.Context, _ profile.Profile, script string, _ ...string) (string, error) {
		if script != scripts.Has {
			t.Errorf("ran %q", script)
		}
		at, ok := ctx.Deadline()
		if !ok {
			t.Fatal("a probe with no limit")
		}
		// The deadline is the real clock's; what it leaves is what the probe was given.
		within := time.Until(at).Round(time.Second)
		*probes = append(*probes, within)
		machine.Started(ctx)
		if ctx.Err() == nil {
			advance(within) // silent: it takes all of it
		}
		return "", exitErr(-1)
	}
	return w, m, probes
}

func TestWaitingForASessionOnASilentMachineIsBoundedByTimeAndSaysSo(t *testing.T) {
	w, m, probes := waitingFor(t)
	start := w.now()
	got := w.viewerTurn("7", watch{})
	// 30 s of waiting, then the 3 s pause of a silent machine.
	if took := w.now().Sub(start) - 3*time.Second; took < 30*time.Second || took > 32*time.Second {
		t.Errorf("waited %v in %v", took, *probes)
	}
	out := w.out.String()
	if len(m.attached) != 0 || got.silent != 1 || !strings.Contains(out, words) || strings.Contains(out, "did not start") ||
		w.read("7", "target") != "srv/new" || w.exists("7", "follow") {
		t.Fatalf("%+v, said %q", got, out)
	}
}

func TestAPickOrAClickEndsTheWaitForASessionAtOnce(t *testing.T) {
	for name, c := range map[string]struct {
		file, text string
	}{"a pick": {"target", "mac/b"}, "a click on its row": {"retry", ""}} {
		w, m, probes := waitingFor(t)
		w.box.sleep = func(d time.Duration) {
			w.slept += d
			if d > 200*time.Millisecond {
				t.Errorf("slept %v at once", d)
			}
			w.write("7", c.file, c.text)
		}
		got := w.viewerTurn("7", watch{ended: []string{"srv/x"}})
		if len(*probes) != 1 || w.slept > 200*time.Millisecond || len(m.attached) != 0 ||
			!reflect.DeepEqual(got, watch{ended: []string{"srv/x"}}) {
			t.Errorf("%s: %d probes, slept %v, %+v", name, len(*probes), w.slept, got)
		}
		if _, err := os.Stat(w.file("7", "target.on")); err == nil {
			t.Errorf("%s: claimed a session", name)
		}
	}
}

func TestAProbeEndedBySignalOrSshIsSilentOnlyExitOneIsGone(t *testing.T) {
	for code, want := range map[int]presence{1: gone, 255: silent, -1: silent, 127: silent} {
		w := fake(t)
		w.box.run = func(context.Context, profile.Profile, string, ...string) (string, error) { return "", exitErr(code) }
		if got := w.present(context.Background(), profile.Profile{}, "a"); got != want {
			t.Errorf("exit %d: %v", code, got)
		}
	}
	if exitCode(os.ErrNotExist) != -1 {
		t.Error("an error with no exit code")
	}
}

// The real tty: a command overtaken is ended as soon as it has started.
func TestTheTerminalCommandOvertakenIsEnded(t *testing.T) {
	w := fake(t)
	b := system(w.e)
	// Short, so that a command left to run fails this soon.
	err := b.tty(profile.Profile{Type: profile.Local}, func() bool { return true }, "exec sleep 2")
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		t.Fatalf("it ran to its end: %v", err)
	}
	if status, ok := exit.Sys().(syscall.WaitStatus); !ok || !status.Signaled() || status.Signal() != syscall.SIGTERM {
		t.Fatalf("not ended by SIGTERM: %v", err)
	}
}

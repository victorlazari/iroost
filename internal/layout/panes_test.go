package layout

import (
	"context"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/victorlazari/iroost/internal/profile"
	"github.com/victorlazari/iroost/scripts"
)

func TestRespawnOpensANewViewerPaneRightOfThePanel(t *testing.T) {
	w := fake(t)
	w.write("7", "me", "%1")
	w.write("7", "mode", "tmux")
	w.write("7", "vterm", "%2")
	w.answers["split-window"] = "%9"
	if code := w.respawn([]string{"7"}); code != 0 {
		t.Fatal(code)
	}
	if got := w.calls[0]; got != "split-window -h -t %1 -P -F #{pane_id} /opt/iroost _viewer 7" {
		t.Errorf("tmux: %s", got)
	}
	if got := w.read("7", "vterm"); got != "%9" {
		t.Errorf("viewer pane: %q", got)
	}
	// One at a time: until the new viewer starts (it gives the turn back), a second ask does nothing.
	w.respawn([]string{"7"})
	if len(w.calls) != 1 {
		t.Errorf("a second pane was opened: %q", w.calls)
	}
	// A turn nobody gave back for ten seconds (the pane never started) is taken.
	old(t, w.file("7", "spawn"), 11*time.Second)
	w.respawn([]string{"7"})
	if len(w.calls) != 2 {
		t.Errorf("a stale turn blocked a new pane: %q", w.calls)
	}
}

func TestRespawnInGhosttySplitsRightOfThePanel(t *testing.T) {
	w := fake(t, "GH_HOST", "x")
	w.write("7", "me", "T1")
	w.write("7", "mode", "ghostty")
	w.osaOut = []string{"T9"}
	w.respawn([]string{"7"})
	if len(w.scripts) != 1 || w.scripts[0] != tell(split("T1", "right", "/opt/iroost _viewer 7", w.e.Getenv)) {
		t.Fatalf("%q", w.scripts)
	}
	if got := w.read("7", "vterm"); got != "T9" {
		t.Errorf("viewer pane: %q", got)
	}
}

func TestRespawnKeepsTheOldPaneWhenTheSplitFailsAndNeedsAPanel(t *testing.T) {
	w := fake(t)
	w.write("7", "me", "%1")
	w.write("7", "mode", "tmux")
	w.write("7", "vterm", "%2")
	w.refuse = []string{"split-window"}
	w.respawn([]string{"7"})
	if got := w.read("7", "vterm"); got != "%2" || w.exists("7", "vterm.new") {
		t.Errorf("viewer pane: %q", got)
	}
	w = fake(t)
	w.respawn([]string{"7"})
	if len(w.calls) != 0 || w.exists("7", "spawn") {
		t.Error("no panel: no pane")
	}
}

func TestTabOpensTheSessionInANewGhosttyTab(t *testing.T) {
	w := fake(t)
	w.write("7", "mode", "ghostty")
	w.tab([]string{"7", "mac/my session"})
	if len(w.scripts) != 1 || w.scripts[0] != tell(newTab("/opt/iroost _attach 'mac/my session'", w.e.Getenv)) {
		t.Fatalf("%q", w.scripts)
	}
	for _, key := range []string{"mac/", "+prs/x", "", "mac"} {
		w = fake(t)
		w.write("7", "mode", "ghostty")
		w.tab([]string{"7", key})
		if len(w.scripts) != 0 {
			t.Errorf("%q is no session", key)
		}
	}
}

func TestTabInATmuxLayoutShowsTheSessionInTheViewerAndFocusesIt(t *testing.T) {
	w := fake(t)
	w.profile("mac", "type=local\n")
	w.write("7", "mode", "tmux")
	w.write("7", "vterm", "%2")
	w.write("7", "vpid", "40")
	w.write("7", "target", "mac/a")
	w.write("7", "target.detached", "mac/b")
	var ran []string
	w.box.run = func(_ context.Context, p profile.Profile, script string, args ...string) (string, error) {
		ran = append(ran, p.Name+" "+strings.Join(args, " "))
		if script != scripts.Switch {
			t.Errorf("ran %q", script)
		}
		return "switched\n", nil
	}
	w.box.alive = func(pid int) bool { return pid == 40 }
	w.tab([]string{"7", "mac/b"})
	if got := w.read("7", "target"); got != "mac/b" {
		t.Errorf("target %q", got)
	}
	if w.exists("7", "target.detached") {
		t.Error("a session asked for by name comes back even after Ctrl-b d")
	}
	if !reflect.DeepEqual(ran, []string{"mac 7 b"}) || w.read("7", "target.on") != "mac/b" {
		t.Errorf("switch: %q, on %q", ran, w.read("7", "target.on"))
	}
	w.mustRun("select-pane -t %2")
}

func TestTabBringsBackAViewerThatWasClosed(t *testing.T) {
	w := fake(t)
	w.profile("mac", "type=local\n")
	w.write("7", "mode", "tmux")
	w.write("7", "me", "%1")
	w.box.alive = func(int) bool { return false }
	w.clock()
	w.answers["split-window"] = "%3"
	w.box.sleep = func(d time.Duration) {
		w.slept += d
		w.mustNotRun("select-pane") // not before the new viewer is there
		w.write("7", "target.on", "mac/b")
	}
	w.tab([]string{"7", "mac/b"})
	w.mustRun("split-window -h -t %1")
	w.mustRun("select-pane -t %3")
}

func TestTabKeepsTheKeyboardWhileTheViewerIsNotOnTheSession(t *testing.T) {
	for name, meanwhile := range map[string]func(w *world){
		"it never gets there": func(*world) {},
		"another pick came":   func(w *world) { w.write("7", "target", "mac/c"); w.write("7", "target.on", "mac/c") },
	} {
		w := fake(t)
		w.profile("mac", "type=local\n")
		w.write("7", "mode", "tmux")
		w.write("7", "vterm", "%2")
		w.write("7", "vpid", "40")
		w.write("7", "target", "mac/a")
		w.box.alive = func(pid int) bool { return pid == 40 }
		w.box.run = func(context.Context, profile.Profile, string, ...string) (string, error) { return "", nil }
		w.clock()
		w.box.sleep = func(d time.Duration) { w.slept += d; meanwhile(w) }
		w.tab([]string{"7", "mac/b"})
		w.mustNotRun("select-pane")
		if w.slept > keysWithin {
			t.Errorf("%s: waited %v", name, w.slept)
		}
	}
}

func TestAttachPutsThisTerminalIntoTheSession(t *testing.T) {
	w := fake(t)
	w.profile("mac", "type=local\n")
	var got []string
	w.box.tty = func(p profile.Profile, _ func() bool, script string, args ...string) error {
		got = append(got, p.Name, script, strings.Join(args, "|"))
		return nil
	}
	if code := w.attach([]string{"mac/s 1"}); code != 0 {
		t.Fatal(code)
	}
	if !reflect.DeepEqual(got, []string{"mac", scripts.Attach, "s 1"}) {
		t.Fatalf("%q", got)
	}
	if !strings.HasSuffix(scripts.Attach, "unset TMUX; exec tmux attach -t \"=$1\"\n") || !strings.HasPrefix(scripts.Attach, scripts.Clip) {
		t.Fatalf("the script: %q", scripts.Attach)
	}
}

func TestAttachSaysWhenThereIsNoSuchProfileAndPassesAFailureOn(t *testing.T) {
	w := fake(t)
	if code := w.attach([]string{"nope/s"}); code != 1 || !strings.Contains(w.errs.String(), "iroost: no profile 'nope'") {
		t.Fatalf("code %d, %q", code, w.errs.String())
	}
	w = fake(t)
	w.profile("mac", "type=local\n")
	w.box.tty = func(profile.Profile, func() bool, string, ...string) error { return os.ErrNotExist }
	if code := w.attach([]string{"mac/s"}); code != 1 {
		t.Fatalf("a failed attach: code %d", code)
	}
}

func TestAPanelInATmuxLayoutNotesItsPaneRunsAndClosesTheLayout(t *testing.T) {
	w := fake(t, "TMUX_PANE", "%4")
	w.write("7", "mode", "tmux")
	ran := ""
	w.box.runPanel = func(id string) int { ran = id + " with pane " + w.read("7", "me"); return 0 }
	if code := w.panel([]string{"7"}); code != 0 {
		t.Fatal(code)
	}
	if ran != "7 with pane %4" {
		t.Errorf("the panel: %q", ran)
	}
	if got := w.out.String(); got != "\x1b]2;iroost\a" {
		t.Errorf("title: %q", got)
	}
	w.mustRun("kill-session -t iroost-7") // q closes the viewer too, so the window closes with the panel
}

func TestAPanelInGhosttyNarrowsItsSplitToThePanelsWidth(t *testing.T) {
	w := fake(t)
	w.write("7", "mode", "ghostty")
	w.write("7", "me", "T1")
	widths := []int{120, 100}
	w.box.columns = func() int {
		c := widths[0]
		if len(widths) > 1 {
			widths = widths[1:]
		}
		return c
	}
	w.box.runPanel = func(string) int { return 3 }
	if code := w.panel([]string{"7"}); code != 3 {
		t.Fatalf("code %d", code)
	}
	// 200 moved the divider 20 columns; 44 more to go: 44*200/20.
	want := []string{tell(`perform action "resize_split:left,200" on (terminal id "T1")`),
		tell(`perform action "resize_split:left,440" on (terminal id "T1")`)}
	if !reflect.DeepEqual(w.scripts, want) {
		t.Fatalf("%q", w.scripts)
	}
}

func TestAPanelInGhosttyLeavesASplitThatIsNarrowAlreadyOrDidNotMove(t *testing.T) {
	for name, widths := range map[string][]int{"narrow already": {60}, "did not move": {120, 120}, "past the width": {120, 50}} {
		w := fake(t)
		w.write("7", "mode", "ghostty")
		w.write("7", "me", "T1")
		w.box.columns = func() int {
			c := widths[0]
			if len(widths) > 1 {
				widths = widths[1:]
			}
			return c
		}
		w.box.runPanel = func(string) int { return 0 }
		w.panel([]string{"7"})
		for _, s := range w.scripts {
			if strings.Contains(s, "resize_split") && !strings.Contains(s, "left,200") {
				t.Errorf("%s: corrected with %q", name, s)
			}
		}
		if name == "narrow already" && len(w.scripts) != 0 {
			t.Errorf("%s: %q", name, w.scripts)
		}
	}
}

func TestAPanelInGhosttyWaitsForItsPaneToBeNamed(t *testing.T) {
	w := fake(t)
	w.write("7", "mode", "ghostty")
	w.box.runPanel = func(string) int { return 0 }
	w.panel([]string{"7"})
	if w.slept != 2*time.Second {
		t.Errorf("waited %v for a pane that never came", w.slept)
	}
	if len(w.scripts) != 0 {
		t.Errorf("no pane: %q", w.scripts)
	}
}

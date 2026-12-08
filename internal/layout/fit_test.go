package layout

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const zoomed = "#{window_zoomed_flag}"

func TestAPaneAloneIsZoomedOnceAndItsStatusLineFollows(t *testing.T) {
	w := fake(t)
	w.write("7", "me", "%1")
	w.answers["display -p -t %2 #{session_name}"] = "iroost-7"
	w.zoomPane("%2")
	w.mustRun("select-pane -Z -t %2")
	w.mustRun("resize-pane -Z -t %2") // it was not zoomed yet
	w.mustRun("set -t =iroost-7: status-position bottom", "status off")

	w = fake(t)
	w.answers["display -p -t %2 "+zoomed] = "1"
	w.zoomPane("%2")
	w.mustNotRun("resize-pane") // a zoomed window stays zoomed, on the pane now

	w = fake(t)
	w.refuse = []string{"select-pane"}
	w.zoomPane("%2")
	if len(w.calls) != 1 {
		t.Fatalf("a pane that is gone: %q", w.calls)
	}
}

func TestTheStatusLineShowsOnlyWhileASessionFillsTheWindow(t *testing.T) {
	line := func(setup func(w *world)) string {
		w := fake(t)
		w.write("7", "me", "%1")
		w.answers["=iroost-7: "+zoomed] = "1"
		w.answers["=iroost-7: #{pane_id}"] = "%2"
		setup(w)
		w.statusSync("iroost-7")
		for _, c := range w.calls {
			if strings.Contains(c, "status-left  ◀ panel · tap here") {
				return c[strings.LastIndex(c, " ")+1:]
			}
		}
		return "nothing"
	}
	if got := line(func(*world) {}); got != "on" {
		t.Errorf("zoomed on the viewer: %s", got)
	}
	if got := line(func(w *world) { w.answers["=iroost-7: #{pane_id}"] = "%1" }); got != "off" {
		t.Errorf("zoomed on the panel itself: %s", got)
	}
	if got := line(func(w *world) { w.answers["=iroost-7: "+zoomed] = "0" }); got != "off" {
		t.Errorf("both panes showing: %s", got)
	}
	if got := line(func(w *world) { w.write("7", "remote", "0a-1") }); got != "off" {
		t.Errorf("a browser has its own back button: %s", got)
	}
	if got := line(func(w *world) { os.Remove(w.file("7", "me")) }); got != "nothing" {
		t.Errorf("no panel: %s", got)
	}
	w := fake(t)
	w.statusSync("work")
	if len(w.calls) != 0 {
		t.Errorf("a session that is no layout: %q", w.calls)
	}
}

func TestBackToThePanel(t *testing.T) {
	w := fake(t)
	w.toPanel("7")
	if len(w.calls) != 0 {
		t.Fatalf("no panel pane: %q", w.calls)
	}
	// Narrow: the panel alone.
	w = fake(t)
	w.write("7", "me", "%1")
	w.write("7", "narrow", "")
	w.toPanel("7")
	w.mustRun("select-pane -Z -t %1")
	// Wide after `full`: beside the viewer again.
	w = fake(t)
	w.write("7", "me", "%1")
	w.answers["=iroost-7: "+zoomed] = "1"
	w.toPanel("7")
	w.mustRun("resize-pane -Z -t %1")
	w.mustRun("select-pane -t %1")
	w.mustRun("status-position")
	// Wide and not zoomed: nothing to do.
	w = fake(t)
	w.write("7", "me", "%1")
	w.toPanel("7")
	w.mustNotRun("resize-pane")
	w.mustNotRun("select-pane")
}

func TestATapOnTheStatusLineGoesBackOnlyInALayout(t *testing.T) {
	w := fake(t)
	w.write("7", "me", "%1")
	w.write("7", "narrow", "")
	if code := w.back([]string{"iroost-7"}); code != 0 || !w.ran("select-pane -Z -t %1") {
		t.Fatalf("code %d, %q", code, w.calls)
	}
	w = fake(t)
	w.write("7", "me", "%1")
	w.write("7", "narrow", "")
	w.back([]string{"other-7"})
	w.back(nil)
	if len(w.calls) != 0 {
		t.Fatalf("%q", w.calls)
	}
}

func TestFitShowsOnePaneAtATimeUnderTheNarrowWidth(t *testing.T) {
	w := fake(t)
	w.write("7", "me", "%1")
	w.answers["#{window_width} "+zoomed] = "60 0"
	if code := w.fit([]string{"7"}); code != 0 {
		t.Fatal(code)
	}
	if !w.exists("7", "narrow") {
		t.Error("the layout is not marked narrow")
	}
	w.mustRun("select-pane -Z -t %1")
	w.mustNotRun("set-titles")
	if w.exists("7", "fit") {
		t.Error("the turn was not given back")
	}

	// Already zoomed (the panel, or the viewer showing a session): kept.
	w = fake(t)
	w.write("7", "me", "%1")
	w.answers["#{window_width} "+zoomed] = "60 1"
	w.fit([]string{"7"})
	w.mustNotRun("select-pane -Z")
	w.mustRun("status-position")
}

func TestFitNamesWhatABrowserShowsInItsTitle(t *testing.T) {
	w := fake(t)
	w.write("7", "me", "%1")
	w.write("7", "remote", "0a-1")
	w.answers["#{window_width} "+zoomed] = "60 0"
	w.fit([]string{"7"})
	w.mustRun("set -t iroost-7 @iroost_me %1 ; set -t iroost-7 set-titles on ; set -t iroost-7 set-titles-string " + narrowTitle("7"))

	w = fake(t)
	w.write("7", "me", "%1")
	w.write("7", "remote", "0a-1")
	w.answers["#{window_width} "+zoomed] = "200 0"
	w.fit([]string{"7"})
	w.mustRun("set -t iroost-7 @iroost_me %1 ; set -t iroost-7 set-titles on ; set -t iroost-7 set-titles-string " + wideTitle("7"))
}

func TestFitPutsThePanelBesideTheViewerWhenWide(t *testing.T) {
	w := fake(t)
	w.write("7", "me", "%1")
	w.write("7", "narrow", "")
	w.answers["#{window_width} "+zoomed] = "200 1"
	w.fit([]string{"7"})
	if w.exists("7", "narrow") {
		t.Error("still marked narrow")
	}
	w.mustRun("set -t iroost-7 set-titles off")
	w.mustRun("resize-pane -Z -t %1")
	w.mustRun("set -t iroost-7 status off ; resize-pane -t %1 -x 56")

	// Never unzoom what fit did not zoom (`full` in a wide layout).
	w = fake(t)
	w.write("7", "me", "%1")
	w.answers["#{window_width} "+zoomed] = "200 1"
	w.fit([]string{"7"})
	w.mustNotRun("resize-pane")

	// Wide and not zoomed: the panel's width is set again.
	w = fake(t)
	w.write("7", "me", "%1")
	w.answers["#{window_width} "+zoomed] = "200 0"
	w.fit([]string{"7"})
	w.mustNotRun("resize-pane -Z")
	w.mustRun("resize-pane -t %1 -x 56")
}

func TestFitNeverGoesNarrowWhenNarrowIsZeroAndLeavesWithoutAPanelOrALayout(t *testing.T) {
	w := fake(t)
	w.sizes.narrow = 0
	w.write("7", "me", "%1")
	w.answers["#{window_width} "+zoomed] = "20 0"
	w.fit([]string{"7"})
	if w.exists("7", "narrow") {
		t.Error("narrow, with IROOST_NARROW=0")
	}

	w = fake(t)
	if w.fit([]string{"7"}); len(w.calls) != 0 {
		t.Errorf("no panel: %q", w.calls)
	}
	w = fake(t)
	w.write("7", "me", "%1")
	w.refuse = []string{"display"}
	if w.fit([]string{"7"}); len(w.calls) != 1 || w.exists("7", "fit") {
		t.Errorf("no layout: %q", w.calls)
	}
}

func TestFitWaitsItsTurnAndThenGoesAnyway(t *testing.T) {
	w := fake(t)
	w.write("7", "me", "%1")
	os.Mkdir(w.file("7", "fit"), 0o755) // another fit holds the turn and never gives it back
	w.answers["#{window_width} "+zoomed] = "200 0"
	w.fit([]string{"7"})
	if w.slept != 40*50*time.Millisecond {
		t.Errorf("waited %v", w.slept)
	}
	w.mustRun("resize-pane -t %1 -x 56")
}

func TestFullShowsTheViewerAloneInATmuxLayoutOnly(t *testing.T) {
	w := fake(t)
	w.write("7", "vterm", "%2")
	w.write("7", "mode", "tmux")
	w.full([]string{"7"})
	w.mustRun("select-pane -Z -t %2")
	w = fake(t)
	w.write("7", "vterm", "T2")
	w.write("7", "mode", "ghostty")
	w.full([]string{"7"})
	w.full(nil)
	if len(w.calls)+len(w.scripts) != 0 {
		t.Errorf("%q %q", w.calls, w.scripts)
	}
}

func TestFocusMovesTheKeyboardToTheViewer(t *testing.T) {
	w := fake(t)
	w.write("7", "vterm", "%2")
	w.write("7", "mode", "tmux")
	w.focus([]string{"7"})
	if len(w.calls) != 1 || w.calls[0] != "select-pane -t %2" {
		t.Errorf("wide: %q", w.calls)
	}
	w = fake(t)
	w.write("7", "vterm", "%2")
	w.write("7", "mode", "tmux")
	w.write("7", "narrow", "")
	w.focus([]string{"7"})
	w.mustRun("select-pane -Z -t %2")

	w = fake(t)
	w.write("7", "vterm", "T2")
	w.write("7", "mode", "ghostty")
	w.focus([]string{"7"})
	if len(w.scripts) != 1 || w.scripts[0] != tell(`focus (terminal id "T2")`) {
		t.Errorf("ghostty: %q", w.scripts)
	}
	w = fake(t)
	w.focus([]string{"7"})
	w.focus(nil)
	if len(w.calls)+len(w.scripts) != 0 {
		t.Error("no viewer: nothing to focus")
	}
}

func TestABrowsersLayoutKeepsItsPickAndNamesItWithItsState(t *testing.T) {
	w := fake(t)
	w.write("7", "remote", "0a-1")
	os.MkdirAll(w.state("remote"), 0o755)
	os.WriteFile(w.state("raw-mac"), []byte("other\x1fidle\ns1\x1fwait\x1fx\n"), 0o644)
	w.answers["list-clients"] = "c1\nc2"
	w.remoteLast("7", "mac/s1")
	if got := readFile(w.state("remote/0a-1.last")); got != "mac/s1" {
		t.Errorf("last: %q", got)
	}
	w.mustRun("set -t =iroost-7: @iroost_view mac/s1|wait")
	w.mustRun("refresh-client -t c2")

	// Not a browser's: nothing. A remote that was turned off: the title only.
	w = fake(t)
	w.remoteLast("7", "mac/s1")
	if len(w.calls) != 0 {
		t.Errorf("%q", w.calls)
	}
	w = fake(t)
	w.write("7", "remote", "0a-1")
	w.remoteLast("7", "mac/s1")
	if exists(w.state("remote/0a-1.last")) {
		t.Error("the remote's folder is gone: nothing to keep")
	}
	w.mustRun("@iroost_view mac/s1|")
	w = fake(t)
	w.write("7", "remote", "../../x")
	os.MkdirAll(w.state("remote"), 0o755)
	w.remoteLast("7", "mac/s1")
	if exists(filepath.Join(w.e.Home, "x.last")) {
		t.Error("a remote's mark is a UUID, never a path")
	}
}

package panel

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/victorlazari/iroost/internal/collect"
	"github.com/victorlazari/iroost/internal/profile"
	"github.com/victorlazari/iroost/internal/prs"
	"github.com/victorlazari/iroost/internal/viewer"
)

func three(w *fakeWorld) {
	w.raw["fx"] = session("api", "work") + session("web", "idle") + session("docs", "idle")
}

func TestItShowsWhatEachMachineAnswers(t *testing.T) {
	w := newWorld(t)
	w.seeds["fx"] = session("old", "idle")
	w.raw["fx"] = session("api", "work")
	h := start(t, w, nil)
	if !strings.Contains(h.screen(), "api") || strings.Contains(h.screen(), " old ") {
		t.Fatalf("after the first refresh the machine's answer shows:\n%s", h.screen())
	}
	if len(w.scans) != 1 || len(w.kept) != 1 {
		t.Fatalf("one scan, kept for the zsh verbs: scans %v kept %v", w.scans, w.kept)
	}
}

func TestTheLastRowsShowBeforeAnyMachineAnswers(t *testing.T) {
	w := newWorld(t)
	w.seeds["fx"] = session("old", "idle")
	m := New(w, Options{ID: "7", After: func(time.Duration, tea.Msg) tea.Cmd { return nil }})
	var model tea.Model = m
	model, _ = model.Update(tea.WindowSizeMsg{Width: 56, Height: 24})
	model, _ = model.Update(seedCmd(w)()) // the first command's result, before any scan
	if !strings.Contains(model.View().Content, "old") {
		t.Fatalf("%s", model.View().Content)
	}
}

func TestTheFirstSessionGoesToTheViewerAndHoldsTheHighlight(t *testing.T) {
	w := newWorld(t)
	three(w)
	h := start(t, w, nil)
	if len(w.selects) != 1 || w.selects[0] != (viewer.Pick{Key: "fx/api", State: collect.Work}) {
		t.Fatalf("%+v", w.selects)
	}
	if !strings.Contains(h.highlighted(), "api") {
		t.Fatalf("highlight on %q", h.highlighted())
	}
}

func TestAReconnectingBrowserComesBackToTheSessionItShowed(t *testing.T) {
	w := newWorld(t)
	three(w)
	w.last = "fx/docs"
	h := start(t, w, nil)
	if len(w.selects) != 1 || w.selects[0].Key != "fx/docs" || !strings.Contains(h.highlighted(), "docs") {
		t.Fatalf("%+v, highlight %q", w.selects, h.highlighted())
	}
}

func TestNoProfilesShowsHowToAddOne(t *testing.T) {
	w := newWorld(t)
	w.names = nil
	h := start(t, w, nil)
	h.settle()
	if !strings.Contains(h.screen(), "no profiles yet") || !strings.Contains(h.screen(), "run: iroost profile add") {
		t.Fatalf("%s", h.screen())
	}
	if len(w.selects) != 0 {
		t.Fatal("nothing to show in the viewer")
	}
}

func TestAMachineThatStopsAnsweringKeepsItsRowsStale(t *testing.T) {
	w := newWorld(t)
	w.names = []string{"fx", "srv", "srv-never"}
	three(w)
	w.raw["srv"] = session("remote", "idle")
	w.fail["srv-never"] = true
	h := start(t, w, nil)
	h.settle()
	if !strings.Contains(h.screen(), "srv ssh · online · 1") || strings.Contains(h.screen(), "srv-never") {
		t.Fatalf("%s", h.screen())
	}
	w.fail["srv"] = true
	h.key("r")
	h.settle()
	if !strings.Contains(h.screen(), "srv ssh · stale · 1") || !strings.Contains(h.screen(), "remote") {
		t.Fatalf("its last rows stay, stale:\n%s", h.screen())
	}
	// A down machine is asked again only once a minute.
	before := len(w.scans)
	h.key("r")
	h.settle()
	if got := w.scans[before:]; len(got) != 1 || got[0] != "fx" {
		t.Fatalf("asked %v, want only fx", got)
	}
	w.now = w.now.Add(61 * time.Second)
	w.fail["srv"] = false
	h.key("r")
	h.settle()
	if !strings.Contains(h.screen(), "srv ssh · online · 1") {
		t.Fatalf("%s", h.screen())
	}
}

func TestArrowKeysMoveTheHighlightAndTheViewerFollowsOnceTheyRest(t *testing.T) {
	w := newWorld(t)
	three(w)
	h := start(t, w, nil)
	n := len(w.selects)
	h.key("down")
	h.key("down")
	if !strings.Contains(h.highlighted(), "docs") {
		t.Fatalf("highlight on %q", h.highlighted())
	}
	if len(w.selects) != n {
		t.Fatal("the viewer does not chase every key")
	}
	if h.fire(pickMsg{}) != 2 {
		t.Fatal("each move arms the wait")
	}
	if got := w.selects[n:]; len(got) != 1 || got[0] != (viewer.Pick{Key: "fx/docs", State: collect.Idle}) {
		t.Fatalf("only the row it rests on is shown, unforced: %+v", got)
	}
	h.key("up")
	h.key("up")
	h.key("up")
	h.key("up")
	if !strings.Contains(h.highlighted(), "fx local") {
		t.Fatalf("it stops at the first row, a heading: %q", h.highlighted())
	}
	h.fire(pickMsg{})
	if len(w.selects) != n+1 {
		t.Fatal("a heading shows nothing in the viewer")
	}
}

func TestEnterShowsTheSessionAndMovesTheKeyboardToTheViewer(t *testing.T) {
	w := newWorld(t)
	three(w)
	h := start(t, w, nil)
	h.key("down")
	h.key("enter")
	last := w.selects[len(w.selects)-1]
	if last != (viewer.Pick{Key: "fx/web", State: collect.Idle, Force: true}) {
		t.Fatalf("%+v", last)
	}
	if len(w.quiet) != 1 || w.quiet[0] != "_focus 7" {
		t.Fatalf("%v", w.quiet)
	}
}

func TestAClickOnASessionIsEnterOnThatRow(t *testing.T) {
	w := newWorld(t)
	three(w)
	h := start(t, w, nil)
	h.click("task of docs", tea.MouseLeft) // the card's second line
	if !strings.Contains(h.highlighted(), "docs") {
		t.Fatalf("highlight on %q", h.highlighted())
	}
	last := w.selects[len(w.selects)-1]
	if last.Key != "fx/docs" || !last.Force || len(w.quiet) != 1 || w.quiet[0] != "_focus 7" {
		t.Fatalf("%+v %v", last, w.quiet)
	}
}

func TestAClickOnAHeadingOnlyTakesTheHighlight(t *testing.T) {
	w := newWorld(t)
	three(w)
	h := start(t, w, nil)
	n := len(w.selects)
	h.click("fx local", tea.MouseLeft)
	h.fire(pickMsg{})
	if !strings.Contains(h.highlighted(), "fx local") || len(w.selects) != n || len(w.execs) != 0 {
		t.Fatalf("highlight %q selects %v execs %v", h.highlighted(), w.selects[n:], w.execs)
	}
	// A second click right away is a double-click: the heading's menu.
	h.click("fx local", tea.MouseLeft)
	if len(w.execs) != 1 || w.execs[0] != "_menu 7 fx/" {
		t.Fatalf("%v", w.execs)
	}
}

func TestAClickOutsideAnyRowDoesNothing(t *testing.T) {
	w := newWorld(t)
	three(w)
	h := start(t, w, nil)
	before, n := h.highlighted(), len(w.selects)
	h.send(tea.MouseClickMsg{X: 3, Y: 0, Button: tea.MouseLeft})
	h.send(tea.MouseClickMsg{X: 3, Y: 20, Button: tea.MouseLeft})
	h.send(tea.MouseClickMsg{X: 3, Y: 99, Button: tea.MouseLeft})
	if h.highlighted() != before || len(w.selects) != n || len(w.execs) != 0 {
		t.Fatal("something happened")
	}
}

func TestRightClickOpensTheRowsMenuWithTheTerminal(t *testing.T) {
	w := newWorld(t)
	three(w)
	h := start(t, w, nil)
	h.click("task of web", tea.MouseRight)
	if len(w.execs) != 1 || w.execs[0] != "_menu 7 fx/web" || !strings.Contains(h.highlighted(), "web") {
		t.Fatalf("%v, highlight %q", w.execs, h.highlighted())
	}
}

func TestWithTheMenuOnTheLeftButtonAClickOpensIt(t *testing.T) {
	w := newWorld(t)
	three(w)
	h := start(t, w, func(o *Options) { o.MenuLeft = true })
	n := len(w.selects)
	h.click("task of web", tea.MouseLeft)
	if len(w.execs) != 1 || w.execs[0] != "_menu 7 fx/web" {
		t.Fatalf("%v", w.execs)
	}
	for _, p := range w.selects[n:] {
		if p.Force {
			t.Fatal("the click only opens the menu")
		}
	}
	h.click("task of docs", tea.MouseRight)
	if len(w.execs) != 1 {
		t.Fatal("the right button does nothing then")
	}
}

func many(n int) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		b.WriteString(session("s"+string(rune('a'+i)), "idle"))
	}
	return b.String()
}

func TestAWheelFlickScrollsTheListOnceAndLeavesTheViewerAlone(t *testing.T) {
	w := newWorld(t)
	w.raw["fx"] = many(20) // 61 lines in a window that shows 20
	h := start(t, w, nil)
	n, before := len(w.selects), h.highlighted()
	for i := 0; i < 30; i++ {
		h.send(tea.MouseWheelMsg{X: 5, Y: 5, Button: tea.MouseWheelDown})
	}
	if h.waiting(wheelMsg{}) != 1 {
		t.Fatalf("30 events arm one redraw, got %d", h.waiting(wheelMsg{}))
	}
	if !strings.Contains(h.lines()[2], "fx local") {
		t.Fatal("nothing moves until the events are in")
	}
	h.fire(wheelMsg{})
	if !strings.Contains(h.lines()[2], "main · sj") {
		t.Fatalf("30 lines down, the 10th card's last line is on top:\n%s", h.screen())
	}
	if len(w.selects) != n || len(w.quiet) != 0 || h.waiting(pickMsg{}) != 0 {
		t.Fatal("scrolling never switches the viewer")
	}
	for i := 0; i < 500; i++ {
		h.send(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	}
	h.fire(wheelMsg{})
	if !strings.Contains(h.lines()[21], "main · st") {
		t.Fatalf("it stops at the end of the list:\n%s", h.screen())
	}
	for i := 0; i < 5; i++ {
		h.send(tea.MouseWheelMsg{Button: tea.MouseWheelUp})
		h.send(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	}
	h.send(tea.MouseWheelMsg{Button: tea.MouseWheelUp})
	h.fire(wheelMsg{})
	if !strings.Contains(h.lines()[21], "task of st") {
		t.Fatalf("up and down cancel out: one line up in all:\n%s", h.screen())
	}
	_ = before
	h.key("down") // the highlight was left behind, off screen: a key brings the view back to it
	if !strings.Contains(h.highlighted(), "sb") {
		t.Fatalf("highlight %q", h.highlighted())
	}
}

func TestAResizeRedrawsAtTheNewSizeAndKeepsTheHighlightInTheList(t *testing.T) {
	w := newWorld(t)
	w.raw["fx"] = many(20)
	h := start(t, w, nil)
	h.key("end")
	h.send(tea.WindowSizeMsg{Width: 80, Height: 10})
	lines := h.lines()
	if len(lines) != 10 {
		t.Fatalf("%d lines", len(lines))
	}
	if got := len([]rune(lines[1])); got != 80 {
		t.Fatalf("the header's rule is %d cells", got)
	}
	if !strings.Contains(h.screen(), "▌") {
		t.Fatalf("the highlighted row left the screen:\n%s", h.screen())
	}
	h.send(tea.WindowSizeMsg{Width: 56, Height: 200})
	if !strings.Contains(h.lines()[2], "fx local") {
		t.Fatal("a list that fits again starts at its top")
	}
}

func TestRefreshSpinsThenSaysRefreshed(t *testing.T) {
	w := newWorld(t)
	three(w)
	h := start(t, w, nil)
	h.settle()
	if !strings.Contains(h.lines()[23], "[↻]") {
		t.Fatalf("%q", h.lines()[23])
	}
	h.key("r")
	if !strings.Contains(h.lines()[23], "refreshing…") {
		t.Fatalf("%q", h.lines()[23])
	}
	frames := 0
	for h.fire(spinMsg{}) > 0 {
		frames++
	}
	if frames < 8 || !strings.Contains(h.lines()[23], "✓ refreshed") {
		t.Fatalf("at least 8 frames, then the tick: %d frames, %q", frames, h.lines()[23])
	}
	h.fire(settleMsg{})
	if !strings.Contains(h.lines()[23], "[↻]") {
		t.Fatalf("%q", h.lines()[23])
	}
}

func TestOneRefreshAtATimeAndAnAskMeanwhileRunsOnceAfter(t *testing.T) {
	w := newWorld(t)
	three(w)
	m := New(w, Options{ID: "7", After: func(time.Duration, tea.Msg) tea.Cmd { return nil }})
	var model tea.Model = m
	step := func(msg tea.Msg) []tea.Cmd {
		var cmd tea.Cmd
		model, cmd = model.Update(msg)
		if cmd == nil {
			return nil
		}
		if b, ok := cmd().(tea.BatchMsg); ok {
			return b
		}
		return []tea.Cmd{cmd}
	}
	step(tea.WindowSizeMsg{Width: 56, Height: 24})
	if len(step(refreshMsg{loud})) == 0 {
		t.Fatal("the first ask starts a refresh")
	}
	// It runs from the ask on, before the profiles are even read.
	if len(step(refreshMsg{loud})) != 0 {
		t.Fatal("a second refresh must not start while the first reads the profiles")
	}
	step(loadedMsg{Loaded: w.Load()}) // its scans are out
	if len(step(refreshMsg{loud})) != 0 || len(step(refreshMsg{loud})) != 0 {
		t.Fatal("a second refresh must not start while one runs")
	}
	step(scanMsg{name: "fx", kind: profile.Local, raw: w.raw["fx"]})
	cmds := step(trackedMsg{ok: true})
	if len(cmds) == 0 {
		t.Fatal("the ask made meanwhile runs once the first is done")
	}
	if len(step(trackedMsg{ok: true})) != 0 {
		t.Fatal("and only once")
	}
}

func TestEvery15SecondsItRefreshesQuietly(t *testing.T) {
	w := newWorld(t)
	three(w)
	h := start(t, w, nil)
	h.settle()
	scans, asks := len(w.scans), len(w.prAsks)
	for i := 0; i < 14; i++ {
		h.fire(tickMsg{})
	}
	if len(w.scans) != scans {
		t.Fatal("not before 15 s")
	}
	h.fire(tickMsg{})
	if len(w.scans) != scans+1 || strings.Contains(h.lines()[23], "refreshing") {
		t.Fatalf("one quiet scan, no spinner: %d scans, %q", len(w.scans)-scans, h.lines()[23])
	}
	if got := w.prAsks[asks:]; len(got) != 1 || got[0] {
		t.Fatalf("the pull requests are asked for, not forced: %v", got)
	}
}

func TestRForcesNewPullRequests(t *testing.T) {
	w := newWorld(t)
	three(w)
	h := start(t, w, nil)
	h.settle()
	n := len(w.prAsks)
	h.key("r")
	if got := w.prAsks[n:]; len(got) != 1 || !got[0] {
		t.Fatalf("%v", got)
	}
}

func TestPullRequestsShowUnderTheSessionsAndEnterOpensOne(t *testing.T) {
	w := newWorld(t)
	three(w)
	w.prs = &prs.List{Login: "me", Source: "gh", PRs: []prs.PR{{Repo: "o/api", Number: "9", Title: "a change", URL: "https://github.com/o/api/pull/9", Checks: "SUCCESS"}}}
	h := start(t, w, nil)
	if !strings.Contains(h.screen(), "pull requests me · gh · 1") || !strings.Contains(h.screen(), "#9 a change") {
		t.Fatalf("%s", h.screen())
	}
	h.key("alt+p")
	if !strings.Contains(h.highlighted(), "pull requests") {
		t.Fatalf("alt-p goes to the section: %q", h.highlighted())
	}
	h.key("down")
	h.key("enter")
	if len(w.quiet) != 1 || w.quiet[0] != "_open_url +pr/https://github.com/o/api/pull/9" {
		t.Fatalf("%v", w.quiet)
	}
	h.key("o")
	if len(w.quiet) != 2 {
		t.Fatal("o opens it too")
	}
	h.key("alt+s")
	if !strings.Contains(h.highlighted(), "fx local") {
		t.Fatalf("alt-s goes back to the top: %q", h.highlighted())
	}
}

func TestWithPullRequestsOffGitHubIsNeverAsked(t *testing.T) {
	w := newWorld(t)
	three(w)
	w.prs = &prs.List{Login: "me", Source: "gh", PRs: []prs.PR{{Number: "9"}}}
	h := start(t, w, func(o *Options) { o.PRs = false })
	h.key("r")
	if len(w.prAsks) != 0 || strings.Contains(h.screen(), "pull requests") {
		t.Fatal("IROOST_PRS=0")
	}
}

func TestAFinishedReplyAlertsOnceAndMarksTheRowUntilItIsLookedAt(t *testing.T) {
	w := newWorld(t)
	w.raw["fx"] = session("api", "idle") + session("web", "work")
	h := start(t, w, nil) // the first refresh only records; api is in the viewer
	h.settle()
	w.raw["fx"] = session("api", "idle") + session("web", "idle")
	w.now = w.now.Add(15 * time.Second)
	h.key("r")
	h.settle()
	if len(w.notified) != 1 || w.notified[0].Session != "web" {
		t.Fatalf("%+v", w.notified)
	}
	if !strings.Contains(h.screen(), "✓   ✱ web") || !strings.Contains(h.lines()[0], "1✱") {
		t.Fatalf("answered and unread:\n%s", h.screen())
	}
	w.now = w.now.Add(15 * time.Second)
	h.key("r")
	h.settle()
	if len(w.notified) != 1 {
		t.Fatal("it alerted twice")
	}
	h.click("task of web", tea.MouseLeft)
	if strings.Contains(h.screen(), "✱") {
		t.Fatalf("looking at it clears the mark:\n%s", h.screen())
	}
}

func TestKeysThatNeedTheTerminalHandItOverThenRefresh(t *testing.T) {
	cases := map[string]string{"m": "_menu 7 fx/api", "l": "_lmenu 7 fx/api", "p": "_pokemon 7 fx/api", "n": "_new opus 7 fx/api",
		"s": "_new sonnet 7 fx/api", "a": "_new agy 7 fx/api", "c": "_new opencode 7 fx/api", "x": "_kill fx/api 7", "w": "_web 7", "?": "_keyhelp"}
	for key, want := range cases {
		w := newWorld(t)
		three(w)
		h := start(t, w, nil)
		h.settle()
		scans := len(w.scans)
		h.key(key)
		if len(w.execs) != 1 || w.execs[0] != want {
			t.Errorf("%s: got %v want %q", key, w.execs, want)
		}
		if len(w.scans) != scans+1 {
			t.Errorf("%s: the list refreshes when the terminal comes back", key)
		}
		if h.waiting(refreshMsg{}) != 1 {
			t.Errorf("%s: and once more a moment later, for what the verb left running", key)
		}
	}
}

func TestKeysThatNeedNoTerminalRunInTheBackground(t *testing.T) {
	for key, want := range map[string]string{"t": "_tab 7 fx/api", "o": "_open_url fx/api", "f": "_full 7"} {
		w := newWorld(t)
		three(w)
		h := start(t, w, nil)
		h.key(key)
		if len(w.quiet) != 1 || w.quiet[0] != want || len(w.execs) != 0 {
			t.Errorf("%s: quiet %v execs %v", key, w.quiet, w.execs)
		}
	}
}

func TestEnterOnAHeadingOpensItsMenu(t *testing.T) {
	w := newWorld(t)
	three(w)
	h := start(t, w, nil)
	h.key("home")
	h.key("enter")
	if len(w.execs) != 1 || w.execs[0] != "_menu 7 fx/" {
		t.Fatalf("%v", w.execs)
	}
}

func TestAfterAVerbTheHighlightFollowsTheViewer(t *testing.T) {
	w := newWorld(t)
	three(w)
	h := start(t, w, nil)
	h.settle()
	// The menu started a session: zsh's _new pointed the viewer at it, and the next scan lists it.
	w.raw["fx"] += session("fresh", "work")
	w.target = "fx/fresh"
	h.key("n")
	if !strings.Contains(h.highlighted(), "fresh") {
		t.Fatalf("highlight on %q", h.highlighted())
	}
}

func TestTheHighlightWaitsForARowThatIsNotListedYet(t *testing.T) {
	w := newWorld(t)
	three(w)
	h := start(t, w, nil)
	h.settle()
	w.target = "fx/slow" // started, but the machine does not list it yet
	h.key("n")
	if !strings.Contains(h.highlighted(), "api") {
		t.Fatalf("highlight on %q", h.highlighted())
	}
	w.raw["fx"] += session("slow", "work")
	h.fire(refreshMsg{})
	if !strings.Contains(h.highlighted(), "slow") {
		t.Fatalf("highlight on %q", h.highlighted())
	}
}

func TestWhenTheViewerMovesOnByItselfTheHighlightFollows(t *testing.T) {
	w := newWorld(t)
	three(w)
	h := start(t, w, nil)
	h.settle()
	scans := len(w.scans)
	w.follow = "fx/docs" // the session in the viewer ended: _viewer went to the next one
	h.fire(tickMsg{})
	if !strings.Contains(h.highlighted(), "docs") || len(w.scans) != scans+1 {
		t.Fatalf("highlight on %q, scans %d", h.highlighted(), len(w.scans)-scans)
	}
}

func TestTheFooterIsTwoButtons(t *testing.T) {
	w := newWorld(t)
	three(w)
	h := start(t, w, nil)
	h.settle()
	scans := len(w.scans)
	h.send(tea.MouseClickMsg{X: 13, Y: 23, Button: tea.MouseLeft})
	if len(w.scans) != scans+1 || !strings.Contains(h.lines()[23], "refreshing") {
		t.Fatal("[↻] refreshes")
	}
	h.settle()
	h.send(tea.MouseClickMsg{X: 5, Y: 23, Button: tea.MouseLeft})
	if len(w.execs) != 1 || w.execs[0] != "_fmenu 7 fx/api" {
		t.Fatalf("[≡ menu] opens the menu: %v", w.execs)
	}
}

func TestALockedKeyboardLeavesOnlyTheMouse(t *testing.T) {
	w := newWorld(t)
	three(w)
	w.locked = true
	h := start(t, w, nil)
	if !strings.Contains(h.lines()[1], "🔒 keys locked") {
		t.Fatalf("%q", h.lines()[1])
	}
	before := h.highlighted()
	for _, k := range []string{"down", "n", "x", "q", "esc", "enter", "r"} {
		h.key(k)
	}
	if h.highlighted() != before || len(w.execs) != 0 || h.quit {
		t.Fatal("a locked key did something")
	}
	h.click("task of web", tea.MouseLeft)
	if !strings.Contains(h.highlighted(), "web") {
		t.Fatal("the mouse still works")
	}
	// The footer menu unlocks: the flag is read again when the terminal comes back.
	w.locked = false
	h.send(tea.MouseClickMsg{X: 5, Y: 23, Button: tea.MouseLeft})
	h.key("down")
	if !strings.Contains(h.highlighted(), "docs") || strings.Contains(h.lines()[1], "locked") {
		t.Fatalf("unlocked: highlight %q", h.highlighted())
	}
}

func TestQEscAndCtrlCClose(t *testing.T) {
	for _, k := range []string{"q", "esc", "ctrl+c"} {
		w := newWorld(t)
		h := start(t, w, nil)
		h.key(k)
		if !h.quit {
			t.Errorf("%s did not quit", k)
		}
	}
	w := newWorld(t)
	w.locked = true
	h := start(t, w, nil)
	h.key("ctrl+c")
	if !h.quit {
		t.Fatal("ctrl+c closes a locked panel too")
	}
}

func TestLayoutKeysMoveProfilesAndSaveTheLayout(t *testing.T) {
	w := newWorld(t)
	w.names = []string{"fx", "srv"}
	three(w)
	w.raw["srv"] = session("remote", "idle")
	h := start(t, w, nil)
	h.settle()
	h.key("alt+down") // the highlight is on fx/api: its profile moves
	if h.lineOf("srv ssh") > h.lineOf("fx local") {
		t.Fatalf("srv is first now:\n%s", h.screen())
	}
	if len(w.saved) != 1 || strings.Join(w.saved[0].Order, ",") != "srv,fx" {
		t.Fatalf("%+v", w.saved)
	}
	if !strings.Contains(h.highlighted(), "api") {
		t.Fatal("the highlight stays on its row")
	}
	h.key("shift+up")
	if h.lineOf("srv ssh") < h.lineOf("fx local") || len(w.saved) != 2 {
		t.Fatal("and back")
	}
	h.key("shift+up")
	if len(w.saved) != 2 {
		t.Fatal("the first profile cannot go further up: nothing to save")
	}
	h.key("+")
	h.key("=")
	if w.saved[len(w.saved)-1].Gaps["fx"] != 2 || !strings.Contains(h.screen(), "↕2L") {
		t.Fatalf("two blank lines above fx: %+v", w.saved[len(w.saved)-1])
	}
	h.key("-")
	if w.saved[len(w.saved)-1].Gaps["fx"] != 1 {
		t.Fatal("one less")
	}
}

func fivePRs() *prs.List {
	l := &prs.List{Login: "me", Source: "gh"}
	for _, n := range []string{"1", "2", "3", "4", "5"} {
		l.PRs = append(l.PRs, prs.PR{Repo: "o/r", Number: n, Title: "pr " + n, URL: "https://x/" + n})
	}
	return l
}

func TestLayoutKeysOnThePullRequestsSection(t *testing.T) {
	w := newWorld(t)
	three(w)
	w.prs = fivePRs()
	w.layout.PRMax = 2
	h := start(t, w, func(o *Options) {})
	h.send(tea.WindowSizeMsg{Width: 56, Height: 40})
	h.key("alt+p")
	if !strings.Contains(h.screen(), "1-2/5") {
		t.Fatalf("%s", h.screen())
	}
	h.key("]")
	h.key("]")
	if !strings.Contains(h.screen(), "3-4/5") || !strings.Contains(h.screen(), "2 earlier pull requests") {
		t.Fatalf("%s", h.screen())
	}
	h.key("[")
	if !strings.Contains(h.screen(), "2-3/5") {
		t.Fatalf("%s", h.screen())
	}
	for i := 0; i < 9; i++ {
		h.key("]")
	}
	if !strings.Contains(h.screen(), "4-5/5") {
		t.Fatalf("it stops at the end:\n%s", h.screen())
	}
	h.key("[")
	if !strings.Contains(h.screen(), "3-4/5") {
		t.Fatalf("and comes back from there at once:\n%s", h.screen())
	}
	h.key("+")
	if w.saved[len(w.saved)-1].PRMax != 3 {
		t.Fatal("+ shows one more")
	}
	h.key("-")
	h.key("alt+up")
	last := w.saved[len(w.saved)-1]
	if last.PRMax != 3 || last.PRGap != 2 {
		t.Fatalf("alt-up moves the section up: %+v", last)
	}
	h.key("alt+down")
	if last = w.saved[len(w.saved)-1]; last.PRGap != 3 || last.PRMax != 2 {
		t.Fatalf("%+v", last)
	}
}

func TestScrollRowsScrollTheirSectionOnClickAndEnter(t *testing.T) {
	w := newWorld(t)
	w.raw["fx"] = many(6)
	w.layout.SessMax = 2
	w.prs = fivePRs()
	w.layout.PRMax = 2
	h := start(t, w, nil)
	h.send(tea.WindowSizeMsg{Width: 56, Height: 40})
	h.click("more sessions", tea.MouseLeft)
	if !strings.Contains(h.screen(), "1 earlier session ") || !strings.Contains(h.screen(), " sb ") || strings.Contains(h.screen(), " sa ") {
		t.Fatalf("%s", h.screen())
	}
	h.key("]") // on a sessions row with a cap: ] scrolls the sessions
	if !strings.Contains(h.screen(), "2 earlier sessions") {
		t.Fatalf("%s", h.screen())
	}
	h.click("earlier sessions", tea.MouseLeft)
	h.click("earlier session ", tea.MouseLeft)
	if strings.Contains(h.screen(), "earlier session") {
		t.Fatalf("back at the top:\n%s", h.screen())
	}
	h.click("more pull requests", tea.MouseLeft)
	if !strings.Contains(h.screen(), "2-3/5") {
		t.Fatalf("%s", h.screen())
	}
	h.key("enter") // the highlight is on that row: enter scrolls again
	if !strings.Contains(h.screen(), "3-4/5") {
		t.Fatalf("%s", h.screen())
	}
	h.click("earlier pull requests", tea.MouseLeft)
	if !strings.Contains(h.screen(), "2-3/5") {
		t.Fatalf("%s", h.screen())
	}
}

func TestTheMenusOwnScrollingComesBackWithTheTerminal(t *testing.T) {
	w := newWorld(t)
	three(w)
	w.prs = fivePRs()
	w.layout.PRMax = 2
	h := start(t, w, nil)
	h.send(tea.WindowSizeMsg{Width: 56, Height: 40})
	h.key("alt+p")
	h.key("]")
	w.scrollBack = &[2]int{0, 3}
	h.key("m")
	if w.scrollOut != [2]int{0, 1} {
		t.Fatalf("the menu starts from the panel's positions: %v", w.scrollOut)
	}
	if !strings.Contains(h.screen(), "4-5/5") {
		t.Fatalf("and the panel takes back what the menu left:\n%s", h.screen())
	}
}

func TestGlyphsMoveOnlyWhileASessionWorksOrAsks(t *testing.T) {
	w := newWorld(t)
	three(w) // api works
	h := start(t, w, nil)
	if h.waiting(animMsg{}) != 1 {
		t.Fatalf("one animation clock, got %d", h.waiting(animMsg{}))
	}
	if !strings.Contains(h.screen(), "▸▹▹ api") {
		t.Fatalf("%s", h.screen())
	}
	h.fire(animMsg{})
	if !strings.Contains(h.screen(), "▹▸▹ api") || h.waiting(animMsg{}) != 1 {
		t.Fatalf("one step on, one clock still:\n%s", h.screen())
	}
	w.raw["fx"] = session("api", "idle")
	h.key("r")
	h.fire(animMsg{})
	if h.waiting(animMsg{}) != 0 {
		t.Fatal("nothing moves: the clock stops")
	}
	w.raw["fx"] = session("api", "work")
	h.key("r")
	if h.waiting(animMsg{}) != 1 {
		t.Fatal("and starts again with the next working session")
	}
}

func TestWithMotionOffNothingTicks(t *testing.T) {
	w := newWorld(t)
	three(w)
	h := start(t, w, func(o *Options) { o.Motion = false })
	if h.waiting(animMsg{}) != 0 || !strings.Contains(h.screen(), "▸▹▹ api") {
		t.Fatal("IROOST_MOTION=off holds the glyphs still")
	}
}

func TestTheListedKeysAreKeptForTheZshVerbsAndWrittenOnlyWhenTheyChange(t *testing.T) {
	w := newWorld(t)
	three(w)
	h := start(t, w, nil)
	if got := strings.Join(w.listed[len(w.listed)-1], " "); got != "fx/ fx/api fx/web fx/docs" {
		t.Fatalf("%q", got)
	}
	n := len(w.listed)
	h.fire(animMsg{})
	h.key("down")
	h.key("r")
	if len(w.listed) != n {
		t.Fatalf("the same rows were written %d more times", len(w.listed)-n)
	}
}

func TestPageKeysMoveByAScreen(t *testing.T) {
	w := newWorld(t)
	w.raw["fx"] = many(20)
	h := start(t, w, nil)
	h.key("pgdown")
	if strings.Contains(h.highlighted(), " sa ") {
		t.Fatalf("highlight on %q", h.highlighted())
	}
	h.key("end")
	if !strings.Contains(h.highlighted(), "st") {
		t.Fatalf("highlight on %q", h.highlighted())
	}
	h.key("pgup")
	if strings.Contains(h.highlighted(), "st") {
		t.Fatalf("highlight on %q", h.highlighted())
	}
	h.key("home")
	if !strings.Contains(h.highlighted(), "fx local") {
		t.Fatalf("highlight on %q", h.highlighted())
	}
}

func TestTheViewAsksForTheAlternateScreenAndTheMouse(t *testing.T) {
	h := start(t, newWorld(t), nil)
	v := h.m.View()
	if !v.AltScreen || v.MouseMode != tea.MouseModeCellMotion || v.WindowTitle != "iroost" {
		t.Fatalf("%+v", v)
	}
}

func TestCtrlLRedrawsTheWholeScreen(t *testing.T) {
	w := newWorld(t)
	w.locked = true // it works with the keys locked too: a garbled screen must always be fixable
	h := start(t, w, nil)
	h.key("ctrl+l")
	if h.clears != 1 {
		t.Fatalf("clears = %d, want one full redraw", h.clears)
	}
}

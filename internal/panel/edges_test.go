package panel

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/victorlazari/iroost/internal/prs"
)

// The tests here pin the edges mutation testing found unguarded: boundaries, exact delays, and what must not happen.

func TestAfterAMenuChangedSomethingTheSecondRefreshComesAMomentLater(t *testing.T) {
	w := newWorld(t)
	three(w)
	h := start(t, w, nil)
	h.settle()
	scans := len(w.scans)
	h.key("home")
	h.key("m")
	h.choose("reload")
	if len(w.scans) != scans+1 {
		t.Fatalf("it refreshes at once: %d scans", len(w.scans)-scans)
	}
	if got := h.delays(refreshMsg{}); len(got) != 1 || got[0] != 1200*time.Millisecond {
		t.Fatalf("refresh timers = %v, want one at 1.2s", got)
	}
}

func TestDownOnTheLastRowStaysThere(t *testing.T) {
	w := newWorld(t)
	three(w)
	h := start(t, w, nil)
	h.key("end")
	h.key("down")
	h.key("down")
	if !strings.Contains(h.highlighted(), "docs") {
		t.Fatalf("highlight on %q", h.highlighted())
	}
	h.key("home")
	h.key("up")
	if !strings.Contains(h.highlighted(), "fx local") {
		t.Fatalf("highlight on %q", h.highlighted())
	}
}

func TestAListOfOneRowStillTakesAKey(t *testing.T) {
	w := newWorld(t)
	w.raw["fx"] = ""
	h := start(t, w, nil)
	h.key("down")
	if h.waiting(pickMsg{}) != 1 || !strings.Contains(h.highlighted(), "fx local") {
		t.Fatalf("pick timers %d, highlight %q", h.waiting(pickMsg{}), h.highlighted())
	}
}

func TestOnlyTheLastHighlightMoveReachesTheViewer(t *testing.T) {
	w := newWorld(t)
	three(w)
	h := start(t, w, nil)
	n := len(w.selects)
	h.key("down") // web
	first := h.timers[len(h.timers)-1]
	h.key("down") // docs
	h.send(first.msg)
	if len(w.selects) != n {
		t.Fatalf("the highlight moved on: the first wait is void, got %v", w.selects[n:])
	}
	h.fire(pickMsg{})
	if got := w.selects[n:]; len(got) != 1 || got[0].Key != "fx/docs" || got[0].Force {
		t.Fatalf("selects = %+v", got)
	}
}

func TestPageKeysLandOnTheRowAScreenAway(t *testing.T) {
	w := newWorld(t)
	w.raw["fx"] = many(20) // the heading on line 0, then a card every 3 lines; the window shows 20
	h := start(t, w, nil)
	steps := []struct{ key, want string }{
		{"pgdown", " sh "}, // from sa on line 1: the first card starting 20 lines down or more, line 22
		{"pgdown", " so "}, // line 43
		{"pgdown", " st "}, // the list ends first
		{"pgdown", " st "},
		{"pgup", " sm "}, // from line 58: the first card starting 20 lines up or more, line 37
		{"pgup", " sf "}, // line 16
		{"pgup", "fx local"},
		{"pgup", "fx local"},
		{"pgdown", " sh "}, // from the heading on line 0: sg starts on line 19, short of a screen; sh on 22
	}
	for i, s := range steps {
		h.key(s.key)
		if !strings.Contains(h.highlighted()+" ", s.want) {
			t.Fatalf("step %d (%s): highlight on %q, want %q", i, s.key, h.highlighted(), s.want)
		}
	}
}

func TestSpaceKeysDoNothingOnARowThatBelongsToNoProfile(t *testing.T) {
	w := newWorld(t)
	w.names = nil
	h := start(t, w, nil)
	if !strings.Contains(h.screen(), "run: iroost profile add") {
		t.Fatalf("fixture:\n%s", h.screen())
	}
	for _, k := range []string{"+", "-", "alt+up", "alt+down"} {
		h.key(k)
	}
	if len(w.saved) != 0 {
		t.Fatalf("saved %v", w.saved)
	}
}

func threePRs() *prs.List {
	l := &prs.List{Login: "me", Source: "gh"}
	for _, n := range []string{"1", "2", "3"} {
		l.PRs = append(l.PRs, prs.PR{Repo: "o/api", Number: n, Title: "change " + n, URL: "https://github.com/o/api/pull/" + n})
	}
	return l
}

func TestBracketsScrollThePullRequestsWhenTheSessionsHaveNoCap(t *testing.T) {
	w := newWorld(t)
	three(w)
	w.prs = threePRs()
	w.layout.PRMax, w.layout.SessMax = 1, 0
	h := start(t, w, nil)
	if !strings.Contains(h.highlighted(), "api") || !strings.Contains(h.screen(), "1-1/3") {
		t.Fatalf("fixture: highlight %q\n%s", h.highlighted(), h.screen())
	}
	h.key("]")
	if !strings.Contains(h.screen(), "2-2/3") {
		t.Fatalf("] on a session scrolls the pull requests:\n%s", h.screen())
	}
	h.key("[")
	h.key("[")
	if !strings.Contains(h.screen(), "1-1/3") {
		t.Fatalf("[ stops at the first:\n%s", h.screen())
	}
	h.key("]")
	if !strings.Contains(h.screen(), "2-2/3") {
		t.Fatalf("one ] after two [ at the top is one step, not minus one:\n%s", h.screen())
	}
}

func TestBracketsScrollTheSessionsWhenTheyHaveACap(t *testing.T) {
	w := newWorld(t)
	three(w)
	w.prs = threePRs()
	w.layout.PRMax, w.layout.SessMax = 1, 1
	h := start(t, w, nil)
	h.key("]")
	if !strings.Contains(h.screen(), "1-1/3") || !strings.Contains(h.screen(), " web ") {
		t.Fatalf("] on a session scrolls the sessions, not the pull requests:\n%s", h.screen())
	}
}

func TestADoubleClickIsTwoClicksOnOneRowWithin400ms(t *testing.T) {
	w := newWorld(t)
	w.names = []string{"fx", "gx"}
	three(w)
	w.raw["gx"] = session("other", "idle")
	h := start(t, w, nil)
	h.click("fx local", tea.MouseLeft)
	h.click("gx local", tea.MouseLeft)
	if h.title() != "" {
		t.Fatalf("two rows, one click each: %q", h.title())
	}
	w.now = w.now.Add(400 * time.Millisecond)
	h.click("gx local", tea.MouseLeft)
	if h.title() != "" {
		t.Fatalf("400 ms apart is two clicks: %q", h.title())
	}
	w.now = w.now.Add(399 * time.Millisecond)
	h.click("gx local", tea.MouseLeft)
	if !strings.HasPrefix(h.title(), "gx · space above") {
		t.Fatalf("399 ms apart is a double-click: %q", h.title())
	}
}

func TestTheWheelStopsAtTheTop(t *testing.T) {
	w := newWorld(t)
	w.raw["fx"] = many(20)
	h := start(t, w, nil)
	top := h.lines()[2]
	for i := 0; i < 5; i++ {
		h.send(tea.MouseWheelMsg{X: 5, Y: 5, Button: tea.MouseWheelUp})
	}
	h.fire(wheelMsg{})
	if h.lines()[2] != top {
		t.Fatalf("first line %q, want %q", h.lines()[2], top)
	}
	h.send(tea.MouseWheelMsg{X: 5, Y: 5, Button: tea.MouseWheelDown})
	h.fire(wheelMsg{})
	if !strings.Contains(h.lines()[2], " sa ") {
		t.Fatalf("one line down from the top shows the first card first: %q", h.lines()[2])
	}
}

func TestWithNoSessionsTheHighlightIsOnTheFirstHeading(t *testing.T) {
	w := newWorld(t)
	w.names = []string{"fx", "gx"}
	h := start(t, w, nil)
	if !strings.Contains(h.highlighted(), "fx local") {
		t.Fatalf("highlight on %q", h.highlighted())
	}
}

func TestWhenTheHighlightedRowGoesTheHighlightStaysInPlace(t *testing.T) {
	w := newWorld(t)
	three(w)
	h := start(t, w, nil)
	h.settle()
	h.key("end") // docs, the last row
	w.raw["fx"] = session("api", "work") + session("web", "idle")
	h.key("r")
	h.settle()
	if !strings.Contains(h.highlighted(), "web") {
		t.Fatalf("the last row went: the highlight is on the new last row, got %q", h.highlighted())
	}
	h.key("up") // api
	w.raw["fx"] = session("web", "idle")
	h.key("r")
	h.settle()
	if !strings.Contains(h.highlighted(), "web") {
		t.Fatalf("a row in the middle went: the highlight is on the row that took its place, got %q", h.highlighted())
	}
}

func TestHomeShowsTheBlankLineAboveTheFirstProfile(t *testing.T) {
	w := newWorld(t)
	w.raw["fx"] = many(20)
	w.layout.Gaps = map[string]int{"fx": 1}
	h := start(t, w, nil)
	if h.lines()[2] != "" || !strings.Contains(h.lines()[3], "fx local") {
		t.Fatalf("fixture: %q %q", h.lines()[2], h.lines()[3])
	}
	h.key("end")
	h.key("home")
	if h.lines()[2] != "" || !strings.Contains(h.lines()[3], "fx local") {
		t.Fatalf("home goes to the very top: %q %q", h.lines()[2], h.lines()[3])
	}
}

func TestASessionThatExitedDoesNotKeepTheGlyphsClockRunning(t *testing.T) {
	w := newWorld(t)
	w.raw["fx"] = rec("gone", "wait", "0", "60", "", "opus", "/r/gone", "", "main", "0", "Claude exited · Enter resumes", "")
	h := start(t, w, nil)
	if !strings.Contains(h.screen(), "✕") {
		t.Fatalf("fixture: an exited session shows ✕:\n%s", h.screen())
	}
	if h.waiting(animMsg{}) != 0 {
		t.Fatal("nothing moves: no clock")
	}
}

func TestBeforeTheFirstRefreshAnEmptyPanelDoesNotSayThereAreNoProfiles(t *testing.T) {
	w := newWorld(t)
	w.names = nil
	var m tea.Model = New(w, Options{ID: "7"})
	m, _ = m.Update(tea.WindowSizeMsg{Width: 56, Height: 24})
	m, _ = m.Update(seedCmd(w)())
	if strings.Contains(m.View().Content, "no profiles yet") {
		t.Fatal("the cached rows are only a first paint: the refresh's own read decides")
	}
	m, _ = m.Update(loadedMsg{Loaded: w.Load()})
	if !strings.Contains(m.View().Content, "no profiles yet") {
		t.Fatal("after the refresh read the profiles, it says so")
	}
}

func TestTheSpinnerStartsOnItsFirstFrameAndRunsEightFrames(t *testing.T) {
	w := newWorld(t)
	three(w)
	h := start(t, w, nil)
	h.settle()
	h.key("r")
	if !strings.Contains(h.lines()[23], "[⠋ refreshing…]") {
		t.Fatalf("%q", h.lines()[23])
	}
	for i := 1; i < 8; i++ {
		if h.fire(spinMsg{}) != 1 || !strings.Contains(h.lines()[23], "refreshing…") {
			t.Fatalf("frame %d: %q", i, h.lines()[23])
		}
	}
	if h.fire(spinMsg{}) != 1 || !strings.Contains(h.lines()[23], "[✓ refreshed]") {
		t.Fatalf("the eighth tick ends it: %q", h.lines()[23])
	}
	if got := h.delays(settleMsg{}); len(got) != 1 || got[0] != 600*time.Millisecond {
		t.Fatalf("settle timers = %v", got)
	}
}

func TestAScanIsKeptWithWhetherItFailed(t *testing.T) {
	w := newWorld(t)
	w.names = []string{"fx", "srv"}
	three(w)
	w.fail["srv"] = true
	start(t, w, nil)
	got := map[string]bool{}
	for i, n := range w.kept {
		got[n] = w.keptFailed[i]
	}
	if len(got) != 2 || got["fx"] || !got["srv"] {
		t.Fatalf("kept = %v %v", w.kept, w.keptFailed)
	}
}

func TestAStrayAnswerDoesNotBlockTheNextRefresh(t *testing.T) {
	w := newWorld(t)
	three(w)
	h := start(t, w, nil)
	h.settle()
	h.send(scanMsg{name: "fx", raw: w.raw["fx"]}) // an answer no refresh waits for
	w.raw["fx"] = session("api", "idle")
	h.key("r")
	h.settle()
	if len(w.notified) != 1 {
		t.Fatalf("the refresh after it must finish and alert (api stopped working): %v", w.notified)
	}
}

func TestNothingIsNotifiedWhenNothingChanged(t *testing.T) {
	w := newWorld(t)
	three(w)
	h := start(t, w, nil)
	h.settle()
	h.key("r")
	h.settle()
	if w.notifies != 0 {
		t.Fatalf("Notify ran %d times with nothing to say", w.notifies)
	}
}

func TestTheWheelMovesAtLeastOneLinePerEvent(t *testing.T) {
	w := newWorld(t)
	w.raw["fx"] = many(20)
	h := start(t, w, func(o *Options) { o.WheelLines = 0 })
	h.send(tea.MouseWheelMsg{X: 5, Y: 5, Button: tea.MouseWheelDown})
	h.fire(wheelMsg{})
	if !strings.Contains(h.lines()[2], " sa ") {
		t.Fatalf("%q", h.lines()[2])
	}
}

func TestAPageStopsOnTheRowExactlyAScreenAway(t *testing.T) {
	w := newWorld(t)
	w.raw["fx"] = many(20)
	h := start(t, w, nil)
	h.send(tea.WindowSizeMsg{Width: 56, Height: 25}) // the list shows 21 lines; sa starts on line 1, sh on line 22
	h.key("pgdown")
	if !strings.Contains(h.highlighted(), " sh ") {
		t.Fatalf("down from line 1: the card on line 22, got %q", h.highlighted())
	}
	h.key("pgup")
	if !strings.Contains(h.highlighted(), " sa ") {
		t.Fatalf("up from line 22: the card on line 1, got %q", h.highlighted())
	}
}

func TestAListOfOneRowTakesPageKeysAndItsMenu(t *testing.T) {
	w := newWorld(t)
	w.raw["fx"] = ""
	h := start(t, w, nil)
	h.key("pgdown")
	h.key("pgup")
	if h.waiting(pickMsg{}) != 2 {
		t.Fatalf("pick timers = %d: each key is a move, even with nowhere to go", h.waiting(pickMsg{}))
	}
	h.key("m")
	if !strings.HasPrefix(h.title(), "fx · space above") {
		t.Fatalf("the only row is the highlighted one: %q", h.title())
	}
}

func TestPageKeysOnAnEmptyListDoNothing(t *testing.T) {
	var m tea.Model = New(newWorld(t), Options{ID: "7"})
	for _, k := range []string{"pgdown", "pgup", "down", "end"} {
		var cmd tea.Cmd
		if m, cmd = m.Update(keys[k]); cmd != nil {
			t.Fatalf("%s on a panel with no rows yet returned a command", k)
		}
	}
}

func TestPullRequestsThatArriveAreListedForTheVerbs(t *testing.T) {
	w := newWorld(t)
	three(w)
	h := start(t, w, nil)
	n := len(w.listed)
	h.send(prsMsg{list: threePRs()})
	if len(w.listed) != n+1 || !strings.Contains(strings.Join(w.listed[n], " "), "+pr/https://github.com/o/api/pull/1") {
		t.Fatalf("listed = %v", w.listed[n:])
	}
}

func TestTheOnlyRowIsHighlightedWithoutAnyKey(t *testing.T) {
	w := newWorld(t)
	w.raw["fx"] = ""
	h := start(t, w, nil)
	h.key("m")
	if !strings.HasPrefix(h.title(), "fx · space above") {
		t.Fatalf("the menu is the only row's: %q", h.title())
	}
}

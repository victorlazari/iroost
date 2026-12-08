package panel

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/victorlazari/iroost/internal/collect"
	"github.com/victorlazari/iroost/internal/mascots"
	"github.com/victorlazari/iroost/internal/prs"
)

// A session that works, then answers: the one event every panel can see.
func working(w *fakeWorld) {
	w.raw["fx"] = rec("api", "work", "0", "2", "", "opus", "/r/api", "task of api", "feat", "0", "", "")
}

func answered(w *fakeWorld) {
	w.raw["fx"] = rec("api", "idle", "0", "5", "", "opus", "/r/api", "task of api", "feat", "0", "", "")
}

func (h *harness) refresh(w *fakeWorld) {
	h.t.Helper()
	w.now = w.now.Add(20 * time.Second)
	h.key("r")
	h.settle()
}

// finishedAt makes the session's reply end five seconds before the refresh that sees it.
func (w *fakeWorld) tasks(name string) int { return w.mascots.StatsOf("fx", name).Tasks }

func TestAFinishedTaskCountsOnceAndTheMascotCelebrates(t *testing.T) {
	h, w := open(t, mascotWorld("ocean", "sprite", working))
	if w.tasks("api") != 0 {
		t.Fatal("nothing finished yet")
	}
	answered(w)
	h.refresh(w)
	if w.tasks("api") != 1 {
		t.Fatalf("the reply ended: %d tasks", w.tasks("api"))
	}
	if !h.shows(w.grid(t, "api", mascots.RenderOpts{State: mascots.StateCelebrate})) {
		t.Fatalf("it celebrates:\n%s", h.m.View().Content)
	}
	if !strings.Contains(h.screen(), mascots.ReactionMark("ocean", mascots.StateCelebrate)) {
		t.Fatalf("and says so on the card:\n%s", h.screen())
	}
	for i := 0; i < 3; i++ { // later polls see the same answer
		h.refresh(w)
	}
	if w.tasks("api") != 1 {
		t.Fatalf("polls counted it again: %d", w.tasks("api"))
	}
}

// Two panels (or one that restarts mid-refresh) can each see the same reply end: the marker kept with the counts
// makes it one task.
func TestTheSameFinishedTaskSeenByAnotherPanelIsNotCountedTwice(t *testing.T) {
	h, w := open(t, mascotWorld("ocean", "text", working))
	w2 := newWorld(t) // a second panel: its own alert files, the same mascot files
	rich(w2)
	mascotWorld("ocean", "text", working)(w2)
	w2.mascots, w2.now = w.mascots, w.now
	h2 := start(t, w2, nil)
	h2.send(tea.WindowSizeMsg{Width: 56, Height: 30})
	h2.settle()
	answered(w)
	answered(w2)
	h.refresh(w)
	w2.now = w.now
	h2.key("r")
	h2.settle()
	if len(w.notified) != 1 || len(w2.notified) != 1 {
		t.Fatalf("both panels saw the alert: %d %d", len(w.notified), len(w2.notified))
	}
	if w.tasks("api") != 1 {
		t.Fatalf("one task, counted %d times", w.tasks("api"))
	}
	if h2.waiting(reactEndMsg{}) != 0 {
		t.Fatal("the second panel was told it was not new: it does not celebrate it a second time")
	}
}

func TestTwoTasksFinishedMinutesApartAreTwo(t *testing.T) {
	h, w := open(t, mascotWorld("ocean", "text", working))
	for i := 1; i <= 3; i++ {
		answered(w)
		h.refresh(w)
		working(w)
		w.now = w.now.Add(2 * time.Minute)
		h.refresh(w)
		if w.tasks("api") != i {
			t.Fatalf("round %d: %d tasks", i, w.tasks("api"))
		}
	}
}

func TestTheTenthAndTheTwentyFifthTaskEarnAStarAndAGem(t *testing.T) {
	for _, c := range []struct {
		before int
		want   mascots.Milestone
	}{{9, mascots.MilestoneStar}, {24, mascots.MilestoneGem}} {
		h, w := open(t, mascotWorld("ocean", "sprite", working))
		for i := 0; i < c.before; i++ {
			w.mascots.CountTask("fx", "api", time.Unix(int64(1000*(i+1)), 0))
		}
		if h.shows(w.grid(t, "api", mascots.RenderOpts{State: mascots.StateWork, Milestone: c.want})) {
			t.Fatalf("%d tasks: not yet", c.before)
		}
		answered(w)
		h.refresh(w)
		w.now = w.now.Add(reactFor)
		h.fire(reactEndMsg{})
		if w.tasks("api") != c.before+1 || !h.shows(w.grid(t, "api", mascots.RenderOpts{State: mascots.StatePerk, Milestone: c.want})) {
			t.Fatalf("%d tasks: the %v is not on its picture:\n%s", w.tasks("api"), c.want, h.m.View().Content)
		}
	}
}

func TestTheFiftiethFinishedTaskCrownsTheMascotInEveryTheme(t *testing.T) {
	for _, mode := range []string{"sprite", "text"} {
		h, w := open(t, mascotWorld("birds", mode, working))
		for i := 0; i < 49; i++ {
			w.mascots.CountTask("fx", "api", time.Unix(int64(1000*(i+1)), 0))
		}
		if strings.Contains(h.screen(), "♛") {
			t.Fatal("not yet")
		}
		answered(w)
		h.refresh(w)
		if w.tasks("api") != 50 {
			t.Fatalf("%d", w.tasks("api"))
		}
		w.now = w.now.Add(reactFor)
		h.fire(reactEndMsg{})
		if mode == "text" && !strings.Contains(h.screen(), mascots.MilestoneMark(mascots.MilestoneCrown)) {
			t.Fatalf("the crown is on the card:\n%s", h.screen())
		}
		if mode == "sprite" && !h.shows(w.grid(t, "api", mascots.RenderOpts{State: mascots.StatePerk, Milestone: mascots.MilestoneCrown})) {
			t.Fatalf("the crown is on its picture:\n%s", h.m.View().Content)
		}
	}
}

func TestAPokemonWearsItsBadgeInTheMoodSlot(t *testing.T) {
	h, w := open(t, mascotWorld("ocean", "text", func(w *fakeWorld) {
		working(w)
		w.pets.Of = map[string]int{"fx/api": 25}
		w.mascots.Set("fx", "api", "pokemon", 25)
	}))
	for i := 0; i < 49; i++ {
		w.mascots.CountTask("fx", "api", time.Unix(int64(1000*(i+1)), 0))
	}
	answered(w)
	h.refresh(w)
	w.now = w.now.Add(reactFor)
	h.fire(reactEndMsg{})
	if !strings.Contains(h.screen(), "♛") || !strings.Contains(h.screen(), "#025 pikachu") {
		t.Fatalf("%s", h.screen())
	}
}

// ---- pull requests: merged and failed checks

func prList(checks string, numbers ...string) *prs.List {
	l := &prs.List{Login: "me", Source: "gh"}
	for _, n := range numbers {
		l.PRs = append(l.PRs, prs.PR{Repo: "o/api", Number: n, Title: "a change", URL: "https://github.com/o/api/pull/" + n,
			Branch: "feat", Checks: checks})
	}
	return l
}

func prWorld(list *prs.List) func(*fakeWorld) {
	return func(w *fakeWorld) {
		mascotWorld("ocean", "sprite", working)(w)
		w.prs = list
	}
}

func TestACheckThatFailsMakesItsSessionsMascotSadOnce(t *testing.T) {
	h, w := open(t, prWorld(prList("PENDING", "9")))
	if h.waiting(reactEndMsg{}) != 0 {
		t.Fatal("a PR the panel meets for the first time is only noted")
	}
	w.prs = prList("FAILURE", "9")
	h.refresh(w)
	if !h.shows(w.grid(t, "api", mascots.RenderOpts{State: mascots.StateSad})) {
		t.Fatalf("api's branch has the failing PR: sad\n%s", h.m.View().Content)
	}
	h.fire(reactEndMsg{})
	w.now = w.now.Add(reactFor)
	h.fire(reactEndMsg{})
	before := h.waiting(reactEndMsg{})
	for i := 0; i < 3; i++ {
		h.refresh(w) // it keeps failing: the same event, not a new one
	}
	if h.waiting(reactEndMsg{}) != before {
		t.Fatal("repeated polls reacted again")
	}
	// A restart of the panel does not replay it either.
	again := start(t, w, nil)
	again.send(tea.WindowSizeMsg{Width: 56, Height: 30})
	again.settle()
	again.refresh(w)
	if again.waiting(reactEndMsg{}) != 0 {
		t.Fatal("a new panel replayed an event the last one saw")
	}
	// It is fixed, then fails again: a new event.
	w.prs = prList("SUCCESS", "9")
	h.refresh(w)
	w.prs = prList("FAILURE", "9")
	h.refresh(w)
	if !h.shows(w.grid(t, "api", mascots.RenderOpts{State: mascots.StateSad})) {
		t.Fatal("failing again is news again")
	}
}

func TestAMergedPullRequestMakesItsSessionsMascotCelebrate(t *testing.T) {
	h, w := open(t, prWorld(prList("SUCCESS", "9", "10")))
	w.prStates = map[string]string{"https://github.com/o/api/pull/9": "MERGED"}
	w.prs = prList("SUCCESS", "10") // 9 is gone from the open list
	h.refresh(w)
	if !h.shows(w.grid(t, "api", mascots.RenderOpts{State: mascots.StateCelebrate})) {
		t.Fatalf("merged:\n%s", h.m.View().Content)
	}
	if got := w.prAsked; len(got) != 1 || !strings.HasSuffix(got[0], "/pull/9") {
		t.Fatalf("only the one that vanished is asked after: %v", got)
	}
	h.refresh(w)
	if len(w.prAsked) != 1 {
		t.Fatalf("and only once: %v", w.prAsked)
	}
}

func TestAPullRequestThatWasClosedNotMergedIsNoCelebration(t *testing.T) {
	h, w := open(t, prWorld(prList("SUCCESS", "9")))
	w.prStates = map[string]string{"https://github.com/o/api/pull/9": "CLOSED"}
	w.prs = prList("SUCCESS")
	h.refresh(w)
	if h.waiting(reactEndMsg{}) != 0 {
		t.Fatal("closed, not merged")
	}
}

func TestAPullRequestThatGitHubWillNotAnswerForIsAskedAgainThenGivenUp(t *testing.T) {
	h, w := open(t, prWorld(prList("SUCCESS", "9")))
	w.prs = prList("SUCCESS") // gone, and the state is unknown (offline)
	for i := 0; i < 6; i++ {
		h.refresh(w)
	}
	if n := len(w.prAsked); n < 2 || n > 4 {
		t.Fatalf("asked %d times: a few, not for ever", n)
	}
	w.prStates = map[string]string{"https://github.com/o/api/pull/9": "MERGED"}
	h.refresh(w)
	if h.waiting(reactEndMsg{}) != 0 {
		t.Fatal("it was given up on")
	}
}

func TestAPullRequestOfNoSessionReactsToNobody(t *testing.T) {
	h, w := open(t, prWorld(prList("SUCCESS", "9")))
	l := prList("SUCCESS", "9")
	l.PRs[0].Branch, l.PRs[0].Checks = "someone-elses", "FAILURE"
	w.prs = l
	h.refresh(w)
	if h.waiting(reactEndMsg{}) != 0 {
		t.Fatal("no session is on that branch")
	}
}

func TestEventsNeedNoPullRequestsToBeListed(t *testing.T) {
	_ = collect.Work
	h, w := open(t, func(w *fakeWorld) { mascotWorld("ocean", "sprite", working)(w); w.prs = nil })
	answered(w)
	h.refresh(w)
	if w.tasks("api") != 1 {
		t.Fatal("tasks have nothing to do with GitHub")
	}
}

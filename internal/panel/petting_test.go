package panel

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/victorlazari/iroost/internal/mascots"
)

// nothingSpawned: petting is the panel and one small file, never a process.
func (w *fakeWorld) nothingSpawned(t *testing.T) {
	t.Helper()
	if len(w.execs)+len(w.iroosts)+len(w.outputs)+len(w.quiet)+len(w.runs) != 0 {
		t.Fatalf("a process was started: execs %v iroosts %v outputs %v quiet %v runs %v", w.execs, w.iroosts, w.outputs, w.quiet, w.runs)
	}
}

func (w *fakeWorld) pets_(name string) int { return w.mascots.StatsOf("fx", name).Pets }

func TestClickingTheMascotPetsItWithoutMovingTheKeyboard(t *testing.T) {
	h, w := open(t, mascotWorld("ocean", "sprite", threeStates))
	y := h.lineOf("which one?")
	h.send(tea.MouseClickMsg{X: 5, Y: y, Button: tea.MouseLeft}) // on web's picture
	if w.pets_("web") != 1 || w.pets_("api") != 0 {
		t.Fatalf("pets: web %d api %d", w.pets_("web"), w.pets_("api"))
	}
	if !h.shows(w.grid(t, "web", mascots.RenderOpts{State: mascots.StateReact})) {
		t.Fatalf("web reacts:\n%s", h.m.View().Content)
	}
	if !strings.Contains(h.screen(), mascots.ReactionMark("ocean", mascots.StateReact)) {
		t.Fatalf("and its card says so in text:\n%s", h.screen())
	}
	if h.highlighted() == "" || !strings.Contains(h.highlighted(), "web") {
		t.Fatalf("the highlight goes to the pet one: %q", h.highlighted())
	}
	w.nothingSpawned(t)
	if len(w.selects) > 1 {
		t.Fatalf("petting is not choosing: the viewer was pointed %d times", len(w.selects))
	}
}

func TestAClickBesideTheMascotIsStillAClickOnTheRow(t *testing.T) {
	h, w := open(t, mascotWorld("ocean", "sprite", threeStates))
	h.send(tea.MouseClickMsg{X: 30, Y: h.lineOf("which one?"), Button: tea.MouseLeft})
	if w.pets_("web") != 0 || len(w.quiet) != 1 || !strings.HasPrefix(w.quiet[0], "_focus") {
		t.Fatalf("pets %d, quiet %v: the keyboard goes to the viewer", w.pets_("web"), w.quiet)
	}
}

func TestPPetsTheHighlightedSessionsMascotAndNavigationStaysResponsive(t *testing.T) {
	h, w := open(t, mascotWorld("ocean", "text", threeStates))
	if h.highlighted() == "" || !strings.Contains(h.highlighted(), "api") {
		t.Fatal(h.highlighted())
	}
	h.key("h")
	if w.pets_("api") != 1 || !strings.Contains(h.screen(), mascots.ReactionMark("ocean", mascots.StateReact)) {
		t.Fatalf("pets %d\n%s", w.pets_("api"), h.screen())
	}
	h.key("down")
	if !strings.Contains(h.highlighted(), "web") || h.waiting(pickMsg{}) == 0 {
		t.Fatalf("a pet does not hold the arrows up: %q", h.highlighted())
	}
	h.key("h")
	h.key("h")
	if w.pets_("web") != 2 || w.pets_("api") != 1 {
		t.Fatalf("web %d api %d", w.pets_("web"), w.pets_("api"))
	}
	w.nothingSpawned(t)
}

func TestAPettingEndsAndTheMascotGoesBackToWhatItsSessionDoes(t *testing.T) {
	h, w := open(t, mascotWorld("ocean", "sprite", threeStates))
	h.key("h") // api works
	if h.waiting(reactEndMsg{}) != 1 {
		t.Fatal("it ends by itself")
	}
	w.now = w.now.Add(reactFor)
	h.fire(reactEndMsg{})
	if !h.shows(w.grid(t, "api", mascots.RenderOpts{State: mascots.StateWork})) || strings.Contains(h.screen(), mascots.ReactionMark("ocean", mascots.StateReact)) {
		t.Fatalf("working again:\n%s", h.m.View().Content)
	}
	if h.waiting(animMsg{}) == 0 {
		t.Fatal("the session still works: the clock goes on")
	}
}

func TestAnEarlierPettingsTimerDoesNotEndALaterOne(t *testing.T) {
	h, _ := open(t, mascotWorld("ocean", "sprite", threeStates))
	h.key("h")
	h.key("h")
	var ends []reactEndMsg
	for _, tm := range h.timers {
		if e, ok := tm.msg.(reactEndMsg); ok {
			ends = append(ends, e)
		}
	}
	if len(ends) != 2 || ends[0].seq >= ends[1].seq {
		t.Fatalf("%+v", ends)
	}
	h.send(ends[0]) // the first petting's timer: the second started later and is still going
	if !strings.Contains(h.screen(), mascots.ReactionMark("ocean", mascots.StateReact)) {
		t.Fatal("the second petting was cut short by the first one's timer")
	}
}

func TestEveryPacksMascotReactsInItsOwnWayThroughThePanel(t *testing.T) {
	seen := map[string]string{}
	for _, id := range mascots.Default().IDs() {
		h, w := open(t, mascotWorld(id, "sprite", threeStates))
		h.key("h")
		if !h.shows(w.grid(t, "api", mascots.RenderOpts{State: mascots.StateReact})) {
			t.Errorf("%s: not drawn as petted", id)
		}
		mark := mascots.ReactionMark(id, mascots.StateReact)
		if !strings.Contains(h.screen(), mark) {
			t.Errorf("%s: the mark %q is not on the card", id, mark)
		}
		if other, dup := seen[mark]; dup {
			t.Errorf("%s and %s react alike", id, other)
		}
		seen[mark] = id
	}
}

func TestAPokemonReactsToo(t *testing.T) {
	h, w := open(t, mascotWorld("ocean", "text", func(w *fakeWorld) {
		threeStates(w)
		w.pets.Of = map[string]int{"fx/api": 25}
		w.mascots.Set("fx", "api", "pokemon", 25)
	}))
	h.key("h")
	if !strings.Contains(h.screen(), mascots.ReactionMark("pokemon", mascots.StateReact)) || w.pets_("api") != 1 {
		t.Fatalf("pets %d\n%s", w.pets_("api"), h.screen())
	}
	if mascots.ReactionMark("pokemon", mascots.StateReact) == mascots.ReactionMark("cats", mascots.StateReact) {
		t.Fatal("a Pokémon reacts as itself, not as a cat")
	}
}

func TestPettingNeedsASessionAndATheme(t *testing.T) {
	h, w := open(t, mascotWorld("ocean", "text", threeStates))
	h.key("home") // fx's heading
	h.key("h")
	if w.pets_("api")+w.pets_("web")+w.pets_("docs") != 0 || h.waiting(reactEndMsg{}) != 0 {
		t.Fatal("a heading has no mascot")
	}
	off, w2 := open(t, mascotWorld("ocean", "off", threeStates))
	off.key("h")
	if w2.pets_("api") != 0 {
		t.Fatal("with the theme off there is nothing to pet")
	}
}

func TestPettingNeedsTheKeyboardUnlockedButNotTheMouse(t *testing.T) {
	h, w := open(t, mascotWorld("ocean", "text", threeStates))
	w.locked = true
	h.key("r")
	h.settle()
	h.key("h")
	if w.pets_("api") != 0 {
		t.Fatal("keys are locked")
	}
}

func TestTenPetsEarnAStarOnTheCard(t *testing.T) {
	h, w := open(t, mascotWorld("ocean", "sprite", threeStates))
	for i := 0; i < 9; i++ {
		h.key("h")
	}
	if h.shows(w.grid(t, "api", mascots.RenderOpts{State: mascots.StateReact, Milestone: mascots.MilestoneStar})) {
		t.Fatal("nine is not enough")
	}
	h.key("h")
	w.now = w.now.Add(reactFor)
	h.fire(reactEndMsg{})
	if !h.shows(w.grid(t, "api", mascots.RenderOpts{State: mascots.StateWork, Milestone: mascots.MilestoneStar})) {
		t.Fatalf("the tenth pet earns the star, and it stays after the reaction:\n%s", h.m.View().Content)
	}
	text, w3 := open(t, mascotWorld("ocean", "text", threeStates))
	for i := 0; i < 10; i++ {
		text.key("h")
	}
	if !strings.Contains(text.screen(), mascots.MilestoneMark(mascots.MilestoneStar)) || w3.pets_("api") != 10 {
		t.Fatalf("in text the badge is on the card:\n%s", text.screen())
	}
}

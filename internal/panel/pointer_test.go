package panel

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/victorlazari/iroost/internal/mascots"
)

// pointerPanel is a panel that asks the terminal for the pointer's every move (IROOST_POINTER=on).
func pointerPanel(t *testing.T) (*harness, *fakeWorld) {
	w := newWorld(t)
	rich(w)
	mascotWorld("ocean", "sprite", threeStates)(w)
	h := start(t, w, func(o *Options) { o.Pointer = true })
	h.send(tea.WindowSizeMsg{Width: 56, Height: 30})
	h.settle()
	return h, w
}

func TestWhereThePointerIsReportedAMascotPerksUpUnderIt(t *testing.T) {
	h, w := pointerPanel(t)
	if h.m.View().MouseMode != tea.MouseModeAllMotion {
		t.Fatal("the panel asks the terminal for every move")
	}
	y := h.lineOf("task of api")
	perked := func(name string, o mascots.RenderOpts) bool {
		o.Perk = true
		return h.shows(w.grid(t, name, o))
	}
	h.send(tea.MouseMotionMsg{X: 5, Y: y})
	if !perked("api", mascots.RenderOpts{State: mascots.StateWork}) {
		t.Fatalf("api perks up:\n%s", h.m.View().Content)
	}
	if perked("web", mascots.RenderOpts{State: mascots.StateWait, WaitLevel: 3}) {
		t.Fatal("only the one under it")
	}
	h.send(tea.MouseMotionMsg{X: 40, Y: y}) // off the picture, on the same row
	if perked("api", mascots.RenderOpts{State: mascots.StateWork}) {
		t.Fatal("it settles when the pointer leaves")
	}
	h.send(tea.MouseMotionMsg{X: 5, Y: y})
	h.key("m") // a menu over the list: motion over it moves nothing under it
	h.send(tea.MouseMotionMsg{X: 5, Y: y + 3})
	w.nothingSpawned(t)
}

func TestWithoutPointerTrackingThePanelAsksOnlyForTheMouseItNeeds(t *testing.T) {
	h, _ := open(t, mascotWorld("ocean", "sprite", threeStates))
	if h.m.View().MouseMode != tea.MouseModeCellMotion {
		t.Fatal("IROOST_POINTER is off by default")
	}
}

func TestAMotionOverTheSameMascotDoesNothing(t *testing.T) {
	h, _ := pointerPanel(t)
	y := h.lineOf("task of api")
	h.send(tea.MouseMotionMsg{X: 5, Y: y})
	m := h.m.(Model)
	if _, cmd := m.Update(tea.MouseMotionMsg{X: 6, Y: y + 1}); cmd != nil && cmd() != nil {
		t.Fatal("still over api's picture: nothing changes, nothing is done")
	}
}

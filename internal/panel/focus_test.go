package panel

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

// switching is a panel whose picks do not get the viewer there until the test says so: the pane still shows the
// session before.
func switching(t *testing.T) (*harness, *fakeWorld) {
	w := newWorld(t)
	three(w)
	h := start(t, w, nil)
	h.settle()
	h.timers, w.slowSwitch = nil, true
	return h, w
}

func focused(w *fakeWorld) int { return strings.Count(strings.Join(w.quiet, ","), "_focus") }

func TestAClickMovesTheKeyboardAtOnceWhenTheViewerIsThere(t *testing.T) {
	h, w := switching(t)
	w.slowSwitch = false
	h.click("task of docs", tea.MouseLeft)
	if focused(w) != 1 || h.waiting(focusMsg{}) != 0 {
		t.Fatalf("%v, waiting %d", w.quiet, h.waiting(focusMsg{}))
	}
}

// A viewer that was idle, is new, or is attaching another machine's session says so a moment later.
func TestTheKeyboardFollowsAsSoonAsTheViewerIsThere(t *testing.T) {
	h, w := switching(t)
	h.click("task of docs", tea.MouseLeft)
	if focused(w) != 0 || h.delays(focusMsg{})[0] != 50*time.Millisecond {
		t.Fatalf("%v, %v", w.quiet, h.delays(focusMsg{}))
	}
	w.now = w.now.Add(100 * time.Millisecond)
	w.on = "fx/docs"
	h.fire(focusMsg{})
	if focused(w) != 1 || h.waiting(focusMsg{}) != 0 {
		t.Fatalf("%v, waiting %d", w.quiet, h.waiting(focusMsg{}))
	}
}

func TestADoubleClickDuringASlowSwitchKeepsTheKeyboardUntilTheViewerIsThere(t *testing.T) {
	h, w := switching(t)
	h.click("task of docs", tea.MouseLeft)
	h.click("task of docs", tea.MouseLeft)
	h.fire(focusMsg{})
	if focused(w) != 0 {
		t.Fatalf("the pane still shows another session: %v", w.quiet)
	}
	w.on = "fx/docs"
	h.fire(focusMsg{})
	if focused(w) == 0 {
		t.Fatal("never focused")
	}
}

func TestAClickOnAnotherRowGivesUpTheFirstOnesKeyboard(t *testing.T) {
	h, w := switching(t)
	h.click("task of web", tea.MouseLeft)
	h.click("task of docs", tea.MouseLeft)
	w.on = "fx/web" // the first switch arrives, the second is still on its way
	h.fire(focusMsg{})
	if focused(w) != 0 {
		t.Fatalf("%v", w.quiet)
	}
	w.on = "fx/docs"
	h.fire(focusMsg{})
	if focused(w) != 1 {
		t.Fatalf("%v", w.quiet)
	}
}

func TestAPickThatDidNotComeFromThePanelGivesTheKeyboardUp(t *testing.T) {
	h, w := switching(t)
	h.click("task of docs", tea.MouseLeft)
	w.target, w.on = "fx/web", "fx/docs" // a click on a notification
	h.fire(focusMsg{})
	if focused(w) != 0 || h.waiting(focusMsg{}) != 0 {
		t.Fatalf("%v", w.quiet)
	}
}

// Later than this the person may be typing somewhere else.
func TestTheKeyboardIsNotMovedAfterThreeSeconds(t *testing.T) {
	h, w := switching(t)
	h.click("task of docs", tea.MouseLeft)
	w.now = w.now.Add(2999 * time.Millisecond)
	h.fire(focusMsg{})
	if h.waiting(focusMsg{}) != 1 {
		t.Fatal("given up early")
	}
	w.now = w.now.Add(time.Millisecond)
	w.on = "fx/docs"
	h.fire(focusMsg{})
	if focused(w) != 0 || h.waiting(focusMsg{}) != 0 {
		t.Fatalf("%v, waiting %d", w.quiet, h.waiting(focusMsg{}))
	}
}

// The second pick's command has not run yet, so the files still name the first: the panel knows it was overtaken.
func TestAPickStillOnItsWayAlreadyGivesUpTheEarlierKeyboard(t *testing.T) {
	h, w := switching(t)
	h.click("task of web", tea.MouseLeft)
	h.m, _ = h.m.Update(tea.MouseClickMsg{X: 8, Y: h.lineOf("task of docs"), Button: tea.MouseLeft})
	w.on = "fx/web"
	h.fire(focusMsg{})
	if focused(w) != 0 || w.target != "fx/web" {
		t.Fatalf("%v, target %q", w.quiet, w.target)
	}
}

// closeOverlay shuts what is open without a key or a click, so that only the input that opened it is tested.
func closeOverlay(h *harness) {
	h.send(doMsg(func(m *Model) tea.Cmd { m.ov = nil; return nil }))
}

// The person went on to something else: the keyboard stays where they are.
func TestAKeyOrAClickElsewhereGivesThePendingKeyboardUp(t *testing.T) {
	for name, act := range map[string]func(h *harness){
		"x":            func(h *harness) { h.key("x") },
		"m":            func(h *harness) { h.key("m") },
		"Down":         func(h *harness) { h.key("down") },
		"a heading":    func(h *harness) { h.click("fx local", tea.MouseLeft) },
		"the menu":     func(h *harness) { h.click("≡ menu", tea.MouseLeft) },
		"a row's menu": func(h *harness) { h.click("task of web", tea.MouseRight) },
		"the refresh":  func(h *harness) { h.click("[↻]", tea.MouseLeft) },
	} {
		h, w := switching(t)
		h.click("task of docs", tea.MouseLeft)
		act(h)
		closeOverlay(h)
		w.on = "fx/docs"
		h.fire(focusMsg{})
		if focused(w) != 0 || h.waiting(focusMsg{}) != 0 {
			t.Errorf("%s: %v", name, w.quiet)
		}
	}
}

// An overlay that no key or click opened: the answer of something that took a while.
func TestTheKeyboardIsNotMovedUnderAnOpenOverlay(t *testing.T) {
	h, w := switching(t)
	h.click("task of docs", tea.MouseLeft)
	h.send(doMsg(func(m *Model) tea.Cmd { m.note("something came back"); return nil }))
	w.on = "fx/docs"
	h.fire(focusMsg{})
	if focused(w) != 0 || h.waiting(focusMsg{}) != 0 {
		t.Fatalf("%v", w.quiet)
	}
}

func TestEnterAndTheMenusViewAndTypeStillMoveTheKeyboard(t *testing.T) {
	for name, ask := range map[string]func(h *harness){
		"enter":             func(h *harness) { h.key("enter") },
		"the menu's choice": func(h *harness) { h.key("m"); h.choose("focus") },
	} {
		h, w := switching(t)
		h.click("task of docs", tea.MouseLeft)
		w.now = w.now.Add(time.Second) // no double click
		ask(h)
		w.on = "fx/docs"
		h.fire(focusMsg{})
		if focused(w) == 0 {
			t.Errorf("%s: never focused (%q)", name, h.title())
		}
	}
}

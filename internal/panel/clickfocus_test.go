package panel

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

func TestWithClickFocusOffAClickShowsTheSessionAndKeepsTheKeyboard(t *testing.T) {
	w := newWorld(t)
	three(w)
	w.clickFocus = Toggle{On: false}
	h := start(t, w, nil)
	h.click("task of docs", tea.MouseLeft)
	last := w.selects[len(w.selects)-1]
	if last.Key != "fx/docs" || !last.Force || len(w.quiet) != 0 {
		t.Fatalf("shown, the keyboard stays in the panel: %+v %v", last, w.quiet)
	}
	h.click("task of docs", tea.MouseLeft) // the second click of a double-click
	if strings.Join(w.quiet, ",") != "_focus 7" {
		t.Fatalf("a double-click still moves the keyboard: %v", w.quiet)
	}
	w.now = w.now.Add(time.Second)
	h.key("enter")
	if strings.Join(w.quiet, ",") != "_focus 7,_focus 7" {
		t.Fatalf("enter still moves the keyboard: %v", w.quiet)
	}
}

func TestTheMenuTurnsClickFocusOffAndOnForGood(t *testing.T) {
	h, w := open(t, nil)
	h.click("≡ menu", tea.MouseLeft)
	if !strings.Contains(h.screen(), "⌨ click moves keyboard: on") {
		t.Fatalf("%s", h.screen())
	}
	h.choose("clickfocus")
	if strings.Join(w.clickSets, ",") != "false" || h.m.(Model).clickFocus {
		t.Fatalf("saved %v, now %v", w.clickSets, h.m.(Model).clickFocus)
	}
	h.click("≡ menu", tea.MouseLeft)
	if !strings.Contains(h.screen(), "⌨ click moves keyboard: off") {
		t.Fatalf("%s", h.screen())
	}
	h.choose("clickfocus")
	if strings.Join(w.clickSets, ",") != "false,true" || !h.m.(Model).clickFocus {
		t.Fatalf("saved %v", w.clickSets)
	}
}

func TestTheShellsClickFocusWinsOverTheMenu(t *testing.T) {
	h, w := open(t, func(w *fakeWorld) { w.clickFocus = Toggle{On: true, Forced: "on"} })
	h.click("≡ menu", tea.MouseLeft)
	if !strings.Contains(h.screen(), "(IROOST_CLICK_FOCUS wins)") {
		t.Fatalf("%s", h.screen())
	}
	h.choose("clickfocus")
	if strings.Join(w.clickSets, ",") != "false" || !h.m.(Model).clickFocus {
		t.Fatalf("kept for later, the shell's stays: %v %v", w.clickSets, h.m.(Model).clickFocus)
	}
}

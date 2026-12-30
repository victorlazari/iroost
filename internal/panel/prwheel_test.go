package panel

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestTheWheelOverThePullRequestsScrollsOnlyThem(t *testing.T) {
	h, _ := open(t, nil)
	h.send(tea.WindowSizeMsg{Width: 56, Height: 22}) // too short for the three
	above := func() string { return h.screen()[:strings.Index(h.screen(), "↕ pull requests")] }
	before, y := above(), h.lineOf("#9 - a change")
	h.send(tea.MouseWheelMsg{X: 5, Y: y, Button: tea.MouseWheelDown})
	h.fire(wheelMsg{})
	if !strings.Contains(h.screen(), "2-2/3") || above() != before {
		t.Fatalf("one notch, one pull request, nothing else moves:\n%s", h.screen())
	}
	h.send(tea.MouseWheelMsg{X: 5, Y: y, Button: tea.MouseWheelUp})
	h.fire(wheelMsg{})
	if !strings.Contains(h.screen(), "1-1/3") || above() != before {
		t.Fatalf("and back:\n%s", h.screen())
	}
}

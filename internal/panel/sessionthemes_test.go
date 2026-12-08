package panel

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/victorlazari/iroost/internal/theme"
)

// paints are the pane-theme runs so far.
func (w *fakeWorld) paints() []string {
	var out []string
	for _, r := range w.runs {
		if strings.Contains(r, " panetheme ") {
			out = append(out, r)
		}
	}
	return out
}

func paintOf(t theme.Theme, sessions string) string {
	style, palette := t.Pane()
	return "fx panetheme " + style + " " + palette + " " + sessions
}

func TestTheSessionsGetThePanelsThemeOnceEach(t *testing.T) {
	tn, _ := theme.Named("tokyo-night")
	h, w := open(t, func(w *fakeWorld) { w.colors = Colors{Name: "tokyo-night"} })
	if got := strings.Join(w.paints(), "\n"); got != paintOf(tn, "api web oc sh") {
		t.Fatalf("every session of the machine, in one run:\n%s", got)
	}
	h.key("r")
	h.settle()
	if len(w.paints()) != 1 {
		t.Fatalf("a session already colored is left alone: %v", w.paints())
	}
	w.raw["fx"] += session("new", "idle")
	h.key("r")
	h.settle()
	if got := w.paints(); len(got) != 2 || got[1] != paintOf(tn, "new") {
		t.Fatalf("a new session gets it too: %v", got)
	}
}

func TestTheTerminalsOwnColorsTouchNoSessionUntilPicked(t *testing.T) {
	h, w := open(t, nil)
	if len(w.paints()) != 0 {
		t.Fatalf("a panel that never had a theme touches no session: %v", w.paints())
	}
	h.click("≡ menu", tea.MouseLeft)
	h.choose("colors")
	h.choose("terminal")
	if got := strings.Join(w.paints(), "\n"); got != "fx panetheme - - api web oc sh" {
		t.Fatalf("picked, it gives every session its own colors back: %s", got)
	}
}

func TestPickingAThemeColorsTheSessionsAndPreviewingDoesNot(t *testing.T) {
	h, w := open(t, nil)
	before := 0
	h.click("≡ menu", tea.MouseLeft)
	h.choose("colors")
	h.key("down")
	h.key("down")
	if len(w.paints()) != before {
		t.Fatal("a preview leaves the sessions as they are")
	}
	h.key("esc")
	h.click("≡ menu", tea.MouseLeft)
	h.choose("colors")
	h.choose("monokai-light")
	ml, _ := theme.Named("monokai-light")
	if got := w.paints(); len(got) != before+1 || got[before] != paintOf(ml, "api web oc sh") {
		t.Fatalf("%v", got)
	}
}

func TestASessionThatCouldNotBeColoredIsTriedAgain(t *testing.T) {
	h, w := open(t, func(w *fakeWorld) { w.colors = Colors{Name: "nord"}; w.runFail["panetheme"] = true })
	if len(w.paints()) != 1 {
		t.Fatalf("%v", w.paints())
	}
	w.runFail["panetheme"] = false
	h.key("r")
	h.settle()
	if len(w.paints()) != 2 {
		t.Fatalf("the next refresh tries again: %v", w.paints())
	}
	h.key("r")
	h.settle()
	if len(w.paints()) != 2 {
		t.Fatalf("and then no more: %v", w.paints())
	}
}

func TestTheColorsMenuTellsClaudeCodeHowToFollow(t *testing.T) {
	h, _ := open(t, nil)
	h.click("≡ menu", tea.MouseLeft)
	h.choose("colors")
	if !strings.Contains(h.screen(), "Claude: /theme → ANSI colors only") {
		t.Fatalf("%s", h.screen())
	}
}

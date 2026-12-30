package panel

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestANewSessionAsksItsNameThenShowsInTheViewer(t *testing.T) {
	h, w := open(t, func(w *fakeWorld) { w.runOut["repos"] = "billing\nmobile-billing\nsite\n" })
	h.key("n")
	golden(t, "prompt-new.txt", h)
	if strings.Join(w.runs, ",") != "fx repos " || strings.Join(h.choices(), " ") != "billing mobile-billing site" {
		t.Fatalf("its repositories are listed to click: ran %v, lists %v", w.runs, h.choices())
	}
	h.typed("Bil")
	if strings.Join(h.choices(), " ") != "billing mobile-billing" {
		t.Fatalf("typing narrows the list, whatever the case: %v", h.choices())
	}
	h.key("backspace")
	h.key("backspace")
	h.key("backspace")
	h.key("backspace") // nothing left to erase
	h.typed("fresh")
	h.key("enter")
	if len(w.starts) != 1 || w.starts[0].Name != "fresh" || w.starts[0].Model != "opus" || w.starts[0].Profile.Name != "fx" || w.starts[0].Dir != "" {
		t.Fatalf("%+v", w.starts)
	}
	last := w.selects[len(w.selects)-1]
	if last.Key != "fx/fresh" || !last.Force || len(w.quiet) != 0 {
		t.Fatalf("the viewer shows it, and the keyboard stays: %+v %v", last, w.quiet)
	}
	if h.title() != "" || !strings.Contains(h.highlighted(), "fresh") {
		t.Fatalf("back on the list, on its row: %q, highlight %q", h.title(), h.highlighted())
	}
	if h.waiting(refreshMsg{}) != 1 {
		t.Fatal("and the list is asked for once more a moment later")
	}
}

func TestEnterWithNothingTypedTakesTheHighlightedRepository(t *testing.T) {
	h, w := open(t, func(w *fakeWorld) { w.runOut["repos"] = "billing\nsite\n" })
	h.key("s")
	h.key("down")
	h.key("enter")
	if len(w.starts) != 1 || w.starts[0].Name != "site" || w.starts[0].Model != "sonnet" {
		t.Fatalf("%+v", w.starts)
	}
}

func TestAClickOnARepositoryTakesIt(t *testing.T) {
	h, w := open(t, func(w *fakeWorld) { w.runOut["repos"] = "billing\nsite\n" })
	h.key("a")
	h.typed("zzz")
	h.key("ctrl+u")
	h.choose("site")
	if len(w.starts) != 1 || w.starts[0].Name != "site" || w.starts[0].Model != "agy" {
		t.Fatalf("%+v", w.starts)
	}
}

func TestTabCopiesTheHighlightedRepositoryToEdit(t *testing.T) {
	h, w := open(t, func(w *fakeWorld) { w.runOut["repos"] = "billing\nsite\n" })
	h.key("c")
	h.key("tab")
	h.typed("-2")
	h.key("tab") // nothing listed now: nothing to copy
	h.key("enter")
	if len(w.starts) != 1 || w.starts[0].Name != "billing-2" || w.starts[0].Model != "opencode" {
		t.Fatalf("%+v", w.starts)
	}
}

func TestEnterWithNothingTypedAndNothingListedStartsNothing(t *testing.T) {
	h, w := open(t, nil)
	h.key("n")
	h.key("enter")
	if len(w.starts) != 0 || h.title() != "" {
		t.Fatalf("%+v %q", w.starts, h.title())
	}
	h.key("n")
	h.key("esc")
	if len(w.starts) != 0 || h.title() != "" {
		t.Fatal("esc cancels")
	}
}

func TestANameTmuxCannotTakeIsRefused(t *testing.T) {
	for _, bad := range []string{"a.b", "a:b", "a/b", "a|b"} {
		h, w := open(t, nil)
		h.key("n")
		h.typed(bad)
		h.key("enter")
		if len(w.starts) != 0 || h.title() != `session names cannot contain ".", ":", "/" or "|"` {
			t.Fatalf("%s: %+v %q", bad, w.starts, h.title())
		}
	}
}

func TestASessionThatDoesNotStartSaysWhy(t *testing.T) {
	h, w := open(t, func(w *fakeWorld) {
		w.startErr, w.startLog = errors.New("no"), "starting: x on fx\nclaude exited right after start\n"
	})
	n := len(w.selects)
	h.key("n")
	h.typed("x")
	h.key("enter")
	if !strings.Contains(h.screen(), "could not start x:") || !strings.Contains(h.screen(), "claude exited right after start") {
		t.Fatalf("%s", h.screen())
	}
	if len(w.selects) != n {
		t.Fatal("the viewer stays where it was")
	}
}

func TestWithSeveralMachinesANewSessionAsksWhichOne(t *testing.T) {
	two := func(w *fakeWorld) {
		w.names = []string{"fx", "gx", "hx"}
		w.raw["gx"] = session("other", "idle")
		w.fail["hx"] = true
	}
	h, w := open(t, two)
	h.send(tea.WindowSizeMsg{Width: 56, Height: 44})
	h.click("other", tea.MouseLeft)
	h.key("n")
	golden(t, "prompt-machine.txt", h)
	if h.title() != "new opus on › " || strings.Join(h.choices(), " ") != "gx fx" {
		t.Fatalf("the highlighted row's machine first, and only those that answer: %q %v", h.title(), h.choices())
	}
	h.typed("f")
	h.key("enter")
	if h.title() != "new opus on fx › " {
		t.Fatalf("%q", h.title())
	}
	h.typed("made")
	h.key("enter")
	if len(w.starts) != 1 || w.starts[0].Profile.Name != "fx" || w.starts[0].Name != "made" {
		t.Fatalf("%+v", w.starts)
	}
	// From the pull requests, no row names a machine: the first one is offered first.
	h, w = open(t, two)
	h.send(tea.WindowSizeMsg{Width: 56, Height: 44})
	h.click("#9 - a change", tea.MouseRight)
	h.choose("session")
	if h.title() != "new opus on › " || strings.Join(h.choices(), " ") != "fx gx" {
		t.Fatalf("%q %v", h.title(), h.choices())
	}
	h.choose("gx")
	if len(w.starts) != 1 || w.starts[0].Profile.Name != "gx" || w.starts[0].Name != "api" {
		t.Fatalf("the name was given: no second question. %+v", w.starts)
	}
}

func TestWithNoProfileANewSessionSaysHowToAddOne(t *testing.T) {
	w := newWorld(t)
	w.names = nil
	h := start(t, w, nil)
	h.key("n")
	if h.title() != "no profiles yet: iroost profile add" {
		t.Fatalf("%q", h.title())
	}
}

func TestBeforeAnyMachineAnsweredEveryProfileIsOffered(t *testing.T) {
	w := newWorld(t)
	w.names = []string{"fx", "gx"}
	w.fail["fx"], w.fail["gx"] = true, true
	h := start(t, w, nil)
	h.key("n")
	if strings.Join(h.choices(), " ") != "fx gx" {
		t.Fatalf("%v", h.choices())
	}
}

func TestEndingASessionAsksFirstAndMovesTheViewerOn(t *testing.T) {
	h, w := open(t, nil)
	h.key("x")
	golden(t, "ask-end.txt", h)
	for _, k := range []string{"n", "enter", "esc"} {
		h.key(k)
		if len(w.ended) != 0 || h.title() != "" {
			t.Fatalf("%s: anything but y ends nothing", k)
		}
		h.key("x")
	}
	h.send(tea.MouseClickMsg{X: 3, Y: 3, Button: tea.MouseLeft})
	h.send(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	if h.title() == "" {
		t.Fatal("the mouse does not answer a question")
	}
	scans := len(w.scans)
	h.key("y")
	if strings.Join(w.ended, ",") != "fx/api" {
		t.Fatalf("%v", w.ended)
	}
	last := w.selects[len(w.selects)-1]
	if last.Key != "fx/web" || !last.Force || !strings.Contains(h.highlighted(), "web") {
		t.Fatalf("the viewer and the highlight go to the first session left: %+v, %q", last, h.highlighted())
	}
	if len(w.scans) != scans+1 {
		t.Fatal("then the machine says what it really has")
	}
}

func TestEndingASessionTakesItsRowAwayAtOnce(t *testing.T) {
	w := newWorld(t)
	three(w)
	h := start(t, w, nil)
	h.settle()
	m := h.m.(Model)
	m.endSession("fx/api")
	h.m = m
	// The answer, without running what it starts: the machine has not been told yet.
	next, _ := h.m.Update(tea.KeyPressMsg{Code: 'y', Text: "y"})
	h.m = next
	if strings.Contains(h.screen(), "api") || !strings.Contains(h.screen(), "fx local · online · 2") {
		t.Fatalf("%s", h.screen())
	}
}

func TestEndingTheOnlySessionLeavesTheViewerAlone(t *testing.T) {
	w := newWorld(t)
	w.raw["fx"] = session("api", "idle")
	h := start(t, w, nil)
	n := len(w.selects)
	h.key("x")
	h.key("y")
	if strings.Join(w.ended, ",") != "fx/api" || len(w.selects) != n {
		t.Fatalf("ended %v selects %v", w.ended, w.selects[n:])
	}
}

func TestXOnARowThatIsNoSessionAsksNothing(t *testing.T) {
	h, _ := open(t, nil)
	h.key("home")
	h.key("x")
	h.key("p")
	if h.title() != "" {
		t.Fatalf("%q", h.title())
	}
}

func TestRenamingASession(t *testing.T) {
	h, w := open(t, nil)
	h.key("m")
	h.choose("rename")
	golden(t, "prompt-rename.txt", h)
	h.typed("api2")
	w.raw["fx"] = strings.Replace(w.raw["fx"], "api\x1f", "api2\x1f", 1)
	h.key("enter")
	if strings.Join(w.runs, ",") != "fx rename api api2" || len(w.renamed) != 1 || w.renamed[0] != [2]string{"fx/api", "fx/api2"} {
		t.Fatalf("ran %v, files %v", w.runs, w.renamed)
	}
	if !strings.Contains(h.highlighted(), "api2") {
		t.Fatalf("the highlight follows the session: %q", h.highlighted())
	}
}

func TestRenamingKeepsTheHighlightWhereItIsWhenItIsOnAnotherRow(t *testing.T) {
	h, w := open(t, nil)
	h.click("task of web", tea.MouseLeft)
	m := h.m.(Model)
	m.rename("fx/api", m.profiles["fx"], "api")
	h.m = m
	h.typed("zeta")
	w.raw["fx"] = strings.Replace(w.raw["fx"], "api\x1f", "zeta\x1f", 1)
	h.key("enter")
	if !strings.Contains(h.highlighted(), "web") {
		t.Fatalf("%q", h.highlighted())
	}
}

func TestARenameThatChangesNothingOrCannotBeDoneRunsNothing(t *testing.T) {
	for typed, says := range map[string]string{"api": "", "": "", "a.b": `names cannot contain ".", ":", "/" or "|"`, "a|b": `names cannot contain ".", ":", "/" or "|"`} {
		h, w := open(t, nil)
		h.key("m")
		h.choose("rename")
		h.typed(typed)
		h.key("enter")
		if len(w.runs) != 0 || h.title() != says {
			t.Errorf("%q: ran %v, says %q", typed, w.runs, h.title())
		}
	}
	h, w := open(t, func(w *fakeWorld) { w.runFail["rename"] = true })
	h.key("m")
	h.choose("rename")
	h.typed("taken")
	h.key("enter")
	if h.title() != "could not rename api to taken" || len(w.renamed) != 0 {
		t.Fatalf("%q %v", h.title(), w.renamed)
	}
}

// A row the highlight was waiting for (a session just renamed or started) is scrolled into view when it lands.
func TestARenamedSessionBelowTheScreenIsScrolledIntoView(t *testing.T) {
	h, w := open(t, func(w *fakeWorld) {
		w.prs = nil
		w.raw["fx"] = ""
		for _, n := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k"} {
			w.raw["fx"] += session(n, "idle")
		}
	})
	h.key("down") // on b; the list is 34 lines in a window that shows 26
	h.key("m")
	h.choose("rename")
	h.typed("zz")
	w.raw["fx"] = strings.Replace(w.raw["fx"], session("b", "idle"), "", 1) + session("zz", "idle") // it lists last now
	h.key("enter")
	h.settle()
	if !strings.Contains(h.highlighted(), "zz") {
		t.Fatalf("the highlight is on %q, and on screen:\n%s", h.highlighted(), h.screen())
	}
}

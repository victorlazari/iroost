package panel

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/victorlazari/iroost/internal/render"
)

// Rules that mutation testing found unpinned.

func TestTheHighlightPassingByNeitherForcesTheViewerNorMovesTheKeyboard(t *testing.T) {
	h, w := open(t, nil)
	h.key("down")
	h.fire(pickMsg{})
	last := w.selects[len(w.selects)-1]
	if last.Key != "fx/web" || last.Force || len(w.quiet) != 0 {
		t.Fatalf("pick %+v, quiet %v", last, w.quiet)
	}
}

func TestRemovingAProfileOrEndingASessionLeavesTheKeyboardInThePanel(t *testing.T) {
	h, w := open(t, func(w *fakeWorld) { w.names = []string{"fx", "gx"}; w.raw["gx"] = session("other", "idle") })
	h.key("x")
	h.key("y")
	h.click("fx local", tea.MouseRight)
	h.choose("remove")
	h.key("y")
	if len(w.quiet) != 0 {
		t.Fatalf("the viewer moved on, the keyboard did not: %v", w.quiet)
	}
}

func TestTheThemeMenuSetsTheModeOfTheLineChosen(t *testing.T) {
	h, w := open(t, nil)
	h.send(tea.MouseClickMsg{X: 5, Y: 29, Button: tea.MouseLeft})
	h.choose("theme")
	h.choose("text")
	if strings.Join(w.themes, ",") != "text" {
		t.Fatalf("%v", w.themes)
	}
	if last := w.petAsks[len(w.petAsks)-1]; last {
		t.Fatal("a new theme draws the cards again; it is not a refresh, so nothing is cut or published")
	}
}

func TestALayoutLineThatIsNoStepChangesNothing(t *testing.T) {
	h, w := open(t, nil)
	h.key("l")
	m := h.m.(Model)
	saves := len(w.saved)
	h.run(m.layoutAct("nothing"))
	if len(w.saved) != saves || m.ov == nil {
		t.Fatalf("saved %d times; the menu stays open", len(w.saved)-saves)
	}
}

func TestTheLayoutMenuCallsAnyCapByItsRows(t *testing.T) {
	h, _ := open(t, func(w *fakeWorld) { w.layout.SessMax = 1 })
	h.key("l")
	if !strings.Contains(h.title(), "sessions:1 rows") {
		t.Fatalf("%q", h.title())
	}
}

func TestACopySaysSoInTheFooterForTwiceAsLongAsARefresh(t *testing.T) {
	h, _ := open(t, func(w *fakeWorld) { w.remote = Remote{On: true, URL: "https://m.ts.net/u/"} })
	h.key("w")
	h.choose("url")
	if d := h.delays(settleMsg{}); len(d) != 1 || d[0] != 2*doneFor {
		t.Fatalf("%v", d)
	}
}

func TestTheFirstRowIsFoundAndAKeyThatIsNoRowsIsNot(t *testing.T) {
	h, _ := open(t, nil)
	m := h.m.(Model)
	if i, ok := m.find(m.list.Items[0].Key); !ok || i != 0 {
		t.Fatalf("the first row: %d %v", i, ok)
	}
	if _, ok := m.find("fx/gone"); ok {
		t.Fatal("no such row")
	}
	if _, ok := m.find(""); ok {
		t.Fatal("no key, no row")
	}
}

func TestSpotifyIsAskedEveryOtherTurnOfTheClock(t *testing.T) {
	w := newWorld(t)
	rich(w)
	h := start(t, w, func(o *Options) { o.Music = true })
	for range 6 {
		h.fire(tickMsg{})
	}
	if w.musicAsks != 3 {
		t.Fatalf("six turns: asked %d times", w.musicAsks)
	}
}

func TestAnAnswerForAnEarlierWaitIsDropped(t *testing.T) {
	h, _ := open(t, nil)
	m := h.m.(Model)
	first := m.busy("first…", func() func(*Model) tea.Cmd {
		return func(m *Model) tea.Cmd { m.note("first arrived"); return nil }
	})
	m.ov = nil // esc
	m.busy("second…", func() func(*Model) tea.Cmd { return nil })
	h.m = m
	h.run(first)
	if !strings.Contains(h.screen(), "second…") {
		t.Fatalf("the second wait is still what shows:\n%s", h.screen())
	}
}

func TestAPickerNarrowedToNothingKeepsItsLastPreview(t *testing.T) {
	h, _ := open(t, themed("text"))
	h.key("p")
	h.choose("pokemon")
	h.typed("zzzz")
	if len(h.choices()) != 0 || !strings.Contains(h.screen(), "Pokémon for api › zzzz") {
		t.Fatalf("%v\n%s", h.choices(), h.screen())
	}
	h.key("tab") // nothing highlighted to copy
	h.key("enter")
	if h.title() != "" {
		t.Fatal("enter on nothing closes the picker")
	}
}

func TestAMessageScrollsBetweenItsFirstAndLastLine(t *testing.T) {
	h, _ := open(t, nil)
	m := h.m.(Model)
	body := make([]string, 60)
	for i := range body {
		body[i] = "line"
	}
	m.note(body...)
	h.m = m
	scroll := func() int { return h.m.(Model).ov.Scroll }
	h.key("up")
	h.send(tea.MouseWheelMsg{Button: tea.MouseWheelUp})
	if scroll() != 0 {
		t.Fatalf("it starts at the top and stays there: %d", scroll())
	}
	h.send(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	h.key("down")
	if scroll() != 2 {
		t.Fatalf("the wheel and the arrow move a line each: %d", scroll())
	}
	h.send(tea.MouseWheelMsg{Button: tea.MouseWheelUp})
	if scroll() != 1 {
		t.Fatalf("and back: %d", scroll())
	}
}

func TestAPastedLineBreakIsNotTyped(t *testing.T) {
	h, _ := open(t, nil)
	h.key("n")
	h.typed("ab")
	h.send(tea.KeyPressMsg{Code: 'x', Text: "c\nd"})
	h.send(tea.KeyPressMsg{Code: tea.KeyF5})
	if q := h.m.(Model).ov.Query; q != "ab" {
		t.Fatalf("%q", q)
	}
}

func TestAPictureIsNamedOnlyOnceItIsSentAndWhileTheThemeDrawsPictures(t *testing.T) {
	m := Model{pets: Pets{Pictures: map[int][]byte{25: []byte("png")}}}
	if m.has(25) {
		t.Fatal("not sent yet")
	}
	m.sent = map[int]time.Time{25: {}, 7: {}}
	if !m.has(25) {
		t.Fatal("sent, and the theme has it")
	}
	if m.has(7) {
		t.Fatal("sent once, but the theme no longer draws it")
	}
}

func TestAPictureIsSentAgainTenMinutesLaterToTheSecond(t *testing.T) {
	h, w := open(t, func(w *fakeWorld) {
		themed("sprite")(w)
		w.pets.Pictures = map[int][]byte{25: []byte("a")}
	})
	h.raw = nil
	w.now = w.now.Add(resendAfter)
	h.key("r")
	h.settle()
	if len(h.raw) != 1 {
		t.Fatalf("%d writes", len(h.raw))
	}
}

func TestThePickerNamesBulbasaurAsTheOneASessionHas(t *testing.T) {
	h, _ := open(t, func(w *fakeWorld) {
		themed("text")(w)
		w.pets.Of["fx/api"] = 1
	})
	h.key("p")
	h.choose("pokemon")
	if !strings.Contains(h.screen(), "now #001 bulbasaur") {
		t.Fatalf("%s", h.screen())
	}
}

func TestTheListsRoomIsTheWindowWithoutTheMusic(t *testing.T) {
	m := Model{width: 56, height: 30, music: &render.Music{Name: "Song", Dur: 1}}
	if m.room() != 27 {
		t.Fatalf("three lines of music in thirty: %d", m.room())
	}
}

func TestASessionsPullRequestIsTheOneOfItsBranchInItsRepository(t *testing.T) {
	h, _ := open(t, func(w *fakeWorld) {
		w.raw["fx"] += rec("lib", "idle", "0", "60", "", "opus", "/r/lib", "task", "feat", "0", "", "")
	})
	h.send(tea.WindowSizeMsg{Width: 56, Height: 44})
	h.click(" lib ", tea.MouseRight)
	for _, id := range h.choices() {
		if id == "pr" {
			t.Fatalf("o/api has a pull request from a branch named feat; lib has none: %v", h.choices())
		}
	}
}

func TestANewSessionFromARowsMenuIsOnThatRowsMachine(t *testing.T) {
	h, w := open(t, func(w *fakeWorld) { w.names = []string{"fx", "gx"}; w.raw["gx"] = session("other", "idle") })
	h.send(tea.WindowSizeMsg{Width: 56, Height: 44})
	h.click("other", tea.MouseRight)
	h.choose("opus")
	if h.title() != "new opus on gx › " {
		t.Fatalf("the row said which machine: %q", h.title())
	}
	_ = w
}

func TestAProfileThatCannotMoveFurtherSavesNothing(t *testing.T) {
	h, w := open(t, func(w *fakeWorld) { w.names = []string{"fx", "gx"}; w.raw["gx"] = session("other", "idle") })
	h.key("l")
	m := h.m.(Model)
	saves := len(w.saved)
	h.run(m.layoutAct("pup:fx")) // the menu has no such line for the first profile: a stale one
	if len(w.saved) != saves || strings.Join(m.names, ",") != "fx,gx" {
		t.Fatalf("fx is the first already: saved %d times, names %v", len(w.saved)-saves, m.names)
	}
}

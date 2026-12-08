package panel

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/victorlazari/iroost/internal/mascots"
	"github.com/victorlazari/iroost/internal/pokemon"
)

// mascotWorld is a panel whose sessions have a mascot of theme, drawn as mode (sprite or text): the mascot files are
// real, in a temporary folder, as the bridge's are.
func mascotWorld(theme, mode string, rows func(*fakeWorld)) func(*fakeWorld) {
	return func(w *fakeWorld) {
		w.theme.Mode = mode
		w.pets = Pets{Mode: mode, SleepAfter: 180}
		w.mascots = &mascots.Store{ConfigDir: w.t.TempDir(), StateDir: w.t.TempDir()}
		w.theme_ = theme
		if rows != nil {
			rows(w)
		}
	}
}

// asking, working and sleeping: three sessions in three states.
func threeStates(w *fakeWorld) {
	w.raw["fx"] = session("api", "work") +
		rec("web", "wait", "0", "130", "", "opus", "/r/web", "task of web", "main", "0", "which one?", "") +
		rec("docs", "idle", "0", "600", "", "opus", "/r/docs", "task of docs", "main", "0", "", "")
}

// seat is the mascot the session has.
func (w *fakeWorld) seat(t *testing.T, name string) mascots.Seat {
	t.Helper()
	seat, ok := w.mascots.Seat(mascots.Default(), w.theme_, "fx", name)
	if !ok {
		t.Fatalf("%s has no mascot", name)
	}
	return seat
}

func (w *fakeWorld) grid(t *testing.T, name string, o mascots.RenderOpts) mascots.Grid {
	seat := w.seat(t, name)
	return mascots.Render(seat.Pack, seat.Char, o)
}

// shows reports whether the panel's frame holds all three lines of the half blocks drawn for grid.
func (h *harness) shows(g mascots.Grid) bool {
	view := h.m.View().Content
	for _, l := range mascots.Blocks(g) {
		if !strings.Contains(view, l) {
			return false
		}
	}
	return true
}

func TestAMascotIsDrawnForWhatItsSessionDoes(t *testing.T) {
	h, w := open(t, mascotWorld("ocean", "sprite", threeStates))
	for name, want := range map[string]mascots.RenderOpts{
		"api":  {State: mascots.StateWork},
		"web":  {State: mascots.StateWait, WaitLevel: 3}, // asking for two minutes: the third cue
		"docs": {State: mascots.StateIdle},               // idle for ten: asleep
	} {
		if !h.shows(w.grid(t, name, want)) {
			t.Errorf("%s is not drawn as %+v:\n%s", name, want, h.m.View().Content)
		}
	}
	if h.shows(w.grid(t, "api", mascots.RenderOpts{State: mascots.StateIdle})) {
		t.Error("and a working one is not asleep")
	}
	if !strings.Contains(h.screen(), "api") || strings.Contains(h.screen(), "#0") {
		t.Fatalf("sprites, not text tags:\n%s", h.screen())
	}
}

func TestTheTextThemeTagsTheCardWithTheMascot(t *testing.T) {
	h, w := open(t, mascotWorld("ocean", "text", threeStates))
	if tag := w.seat(t, "web").Char.Tag(); !strings.Contains(h.screen(), tag) {
		t.Fatalf("%q is not on the card:\n%s", tag, h.screen())
	}
}

func TestAWorkingMascotMovesAndAWaitingOneAsksHarderAsTheMinutesPass(t *testing.T) {
	h, w := open(t, mascotWorld("ocean", "sprite", threeStates))
	if h.waiting(animMsg{}) != 1 {
		t.Fatal("a session works: the clock runs")
	}
	h.fire(animMsg{})
	h.fire(animMsg{})
	if !h.shows(w.grid(t, "api", mascots.RenderOpts{State: mascots.StateWork, Frame: 1})) {
		t.Fatal("after two steps the working mascot is in its second frame")
	}
	if !h.shows(w.grid(t, "web", mascots.RenderOpts{State: mascots.StateWait, WaitLevel: 3, Frame: 1})) {
		t.Fatal("and the waiting one too, at the same strength")
	}
	// The question stays unanswered: it asks no harder than the third level, however long it goes on.
	w.raw["fx"] = session("api", "work") +
		rec("web", "wait", "0", "86400", "", "opus", "/r/web", "task of web", "main", "0", "which one?", "") + session("docs", "idle")
	w.now = w.now.Add(time.Minute)
	h.key("r")
	h.settle()
	if !h.shows(w.grid(t, "web", mascots.RenderOpts{State: mascots.StateWait, WaitLevel: 3, Frame: h.frame()})) {
		t.Fatal("a day later it is still the third cue")
	}
}

// frame is the mascot frame the animation clock is on.
func (h *harness) frame() int { return (h.m.(Model).tick / 2) & 1 }

func TestWithMotionOffTheMascotsStandStill(t *testing.T) {
	w := newWorld(t)
	rich(w)
	mascotWorld("ocean", "sprite", threeStates)(w)
	h := start(t, w, func(o *Options) { o.Motion = false })
	h.settle()
	if h.waiting(animMsg{}) != 0 {
		t.Fatal("IROOST_MOTION=off: no clock")
	}
	h.fire(animMsg{})
	if !h.shows(w.grid(t, "api", mascots.RenderOpts{State: mascots.StateWork})) || h.shows(w.grid(t, "api", mascots.RenderOpts{State: mascots.StateWork, Frame: 1})) {
		t.Fatal("the first frame stays")
	}
}

func TestAMachineThatStopsAnsweringPutsItsMascotsToSleep(t *testing.T) {
	h, w := open(t, mascotWorld("ocean", "sprite", threeStates))
	if h.shows(w.grid(t, "api", mascots.RenderOpts{State: mascots.StateIdle})) {
		t.Fatal("it is online and working")
	}
	w.fail["fx"] = true
	w.now = w.now.Add(2 * time.Minute)
	h.key("r")
	h.settle()
	for _, name := range []string{"api", "web", "docs"} {
		if !h.shows(w.grid(t, name, mascots.RenderOpts{State: mascots.StateIdle})) {
			t.Errorf("%s: its machine is offline and these are the last rows it sent: asleep", name)
		}
	}
}

// Kitty: each mascot picture goes to the terminal once, under an id above 255 of its own, and only then do the
// cards name it.
func TestMascotPicturesAreSentOnceEachUnderTheirOwnIDs(t *testing.T) {
	h, w := open(t, mascotWorld("ocean", "sprite", func(w *fakeWorld) {
		threeStates(w)
		w.pets.Pictures = map[int][]byte{}
	}))
	sent := strings.Join(h.raw, "")
	view := h.m.View().Content
	for name, o := range map[string]mascots.RenderOpts{"api": {State: mascots.StateWork}, "web": {State: mascots.StateWait, WaitLevel: 3},
		"docs": {State: mascots.StateIdle}} {
		seat := w.seat(t, name)
		id := mascots.ImageID(seat.Theme, seat.ID, o.Slot())
		if id <= 255 {
			t.Fatal(id)
		}
		send := pokemon.Transmit(id, mascots.PNG(w.grid(t, name, o)))
		if strings.Count(sent, send) != 1 {
			t.Errorf("%s: its picture was sent %d times, want once", name, strings.Count(sent, send))
		}
		if !strings.Contains(view, pokemon.Placeholder(id)[0]) {
			t.Errorf("%s's card does not hold its picture", name)
		}
	}
	before := len(h.raw)
	w.now = w.now.Add(time.Minute)
	h.key("r")
	h.settle()
	if len(h.raw) != before {
		t.Fatalf("the same pictures were sent again: %d writes after %d", len(h.raw), before)
	}
	// Its question is answered: a new look, so a new picture; nothing else is sent.
	w.raw["fx"] = session("api", "idle") + session("web", "idle") + session("docs", "idle")
	w.now = w.now.Add(time.Minute)
	h.key("r")
	h.settle()
	if len(h.raw) == before {
		t.Fatal("a mascot that changed state needs its new picture")
	}
	if !strings.Contains(h.m.View().Content, pokemon.Placeholder(mascots.ImageID(w.seat(t, "web").Theme, w.seat(t, "web").ID,
		mascots.RenderOpts{State: mascots.StatePerk}.Slot()))[0]) {
		t.Fatal("web rests: its card holds that picture")
	}
}

func TestWithoutPicturesMascotsAreHalfBlocksAndNothingIsSent(t *testing.T) {
	h, _ := open(t, mascotWorld("space", "sprite", threeStates))
	if len(h.raw) != 0 {
		t.Fatalf("%q", h.raw)
	}
}

// previewShows reports whether the open picker draws the character's look (all six lines, at native resolution) and
// its caption.
func (h *harness) previewShows(g mascots.Grid, caption string) bool {
	view := h.m.View().Content
	for _, l := range mascots.BlocksFull(g) {
		if !strings.Contains(view, l) {
			return false
		}
	}
	return strings.Contains(h.screen(), caption)
}

// themes opens p on fx/api and picks the pack.
func (h *harness) pack(id string) {
	h.t.Helper()
	h.key("p")
	h.choose(id)
}

func TestThePickerAnimatesAMascotThroughEveryStateItHas(t *testing.T) {
	h, _ := open(t, mascotWorld("ocean", "text", threeStates))
	h.pack("cats")
	if h.title() != "Cats › " {
		t.Fatalf("%q", h.title())
	}
	h.key("down") // Shuffle, then Coral Tabby
	cats := mascots.Default().Pack("cats")
	tour := mascots.Tour()
	for step, look := range tour {
		caption := mascots.Caption(look)
		if !h.previewShows(mascots.Render(cats, cats.Characters[0], look), caption) {
			t.Fatalf("step %d, %+v: the preview is not that look:\n%s", step, look, h.screen())
		}
		if look.State == mascots.StateReact && !strings.Contains(h.screen(), "Coral Tabby purrs") {
			t.Fatalf("the reaction is named in the pack's own words:\n%s", h.screen())
		}
		if h.fire(previewMsg{}) != 1 {
			t.Fatalf("step %d: the preview does not go on", step)
		}
	}
	if !h.previewShows(mascots.Render(cats, cats.Characters[0], tour[0]), "working") {
		t.Fatal("after the last look it starts again")
	}
	h.key("esc")
	if h.fire(previewMsg{}) != 1 || h.waiting(previewMsg{}) != 0 {
		t.Fatal("closing the picker ends its clock")
	}
}

func TestWithMotionOffThePickersPreviewHoldsItsFirstLook(t *testing.T) {
	w := newWorld(t)
	rich(w)
	mascotWorld("ocean", "text", threeStates)(w)
	h := start(t, w, func(o *Options) { o.Motion = false })
	h.send(tea.WindowSizeMsg{Width: 56, Height: 30})
	h.settle()
	h.pack("cats")
	h.key("down")
	if h.waiting(previewMsg{}) != 0 {
		t.Fatal("no clock")
	}
	cats := mascots.Default().Pack("cats")
	if !h.previewShows(mascots.Render(cats, cats.Characters[0], mascots.Tour()[0]), "working") {
		t.Fatal(h.screen())
	}
}

func TestAPreviewThatDoesNotFitIsDroppedWholeNotHalfDrawn(t *testing.T) {
	h, _ := open(t, mascotWorld("ocean", "text", threeStates))
	h.pack("cats")
	h.key("down")
	h.send(tea.WindowSizeMsg{Width: 56, Height: 11})
	for _, l := range mascots.BlocksFull(mascots.Render(mascots.Default().Pack("cats"), mascots.Default().Pack("cats").Characters[0], mascots.Tour()[0])) {
		if strings.Contains(h.m.View().Content, l) {
			t.Fatalf("a line of the preview is drawn in a window too short for all of it:\n%s", h.screen())
		}
	}
	if strings.Contains(h.screen(), "working") {
		t.Fatal("nor its caption")
	}
}

func TestShuffleGivesAnotherMascotOfThePackAndTheSessionKeepsIt(t *testing.T) {
	h, w := open(t, mascotWorld("ocean", "text", threeStates))
	h.pack("cats")
	h.choose("5")
	if got := w.seat(t, "api"); got.Pack.ID != "cats" || got.ID != 5 {
		t.Fatalf("%+v", got.Choice)
	}
	if !strings.Contains(h.screen(), w.seat(t, "api").Char.Tag()) {
		t.Fatalf("the card shows it at once:\n%s", h.screen())
	}
	for i := 0; i < 25; i++ {
		before := w.seat(t, "api").ID
		h.pack("cats") // it opens on the one it has: Shuffle is the first line
		h.key("home")
		h.key("enter")
		after := w.seat(t, "api")
		if after.Pack.ID != "cats" || after.ID < 1 || after.ID > 50 || after.ID == before {
			t.Fatalf("shuffle %d: %d then %+v", i, before, after.Choice)
		}
	}
	if !strings.Contains(h.screen(), w.seat(t, "api").Char.Tag()) {
		t.Fatalf("the card shows the last shuffle:\n%s", h.screen())
	}
}

func TestThePickerOpensOnTheMascotTheSessionHas(t *testing.T) {
	h, w := open(t, mascotWorld("cats", "text", threeStates))
	has := w.seat(t, "api")
	h.pack("cats")
	if !strings.Contains(h.screen(), "now "+has.Char.Tag()) || !strings.Contains(h.highlighted(), has.Char.Name) {
		t.Fatalf("%s\n%s", has.Char.Tag(), h.screen())
	}
}

func TestAChosenMascotSurvivesARestartOfThePanel(t *testing.T) {
	h, w := open(t, mascotWorld("ocean", "text", threeStates))
	h.pack("monsters")
	h.choose("7")
	h.key("q")
	again := start(t, w, nil) // a new panel, the same files
	again.send(tea.WindowSizeMsg{Width: 56, Height: 30})
	again.settle()
	if tag := w.seat(t, "api").Char.Tag(); !strings.Contains(again.screen(), tag) || !strings.Contains(tag, "#07") {
		t.Fatalf("%q\n%s", tag, again.screen())
	}
}

func TestSwitchingBackToPokemonThroughThePicker(t *testing.T) {
	h, w := open(t, mascotWorld("ocean", "text", func(w *fakeWorld) {
		threeStates(w)
		w.pets.Of = map[string]int{"fx/api": 25}
	}))
	if strings.Contains(h.screen(), "#025 pikachu") {
		t.Fatal("its mascot is an ocean one")
	}
	h.pack("pokemon")
	h.typed("pika")
	h.key("enter")
	if !strings.Contains(h.screen(), "#025 pikachu") {
		t.Fatalf("the card shows the Pokémon at once:\n%s", h.screen())
	}
	if _, ok := w.mascots.Seat(mascots.Default(), "ocean", "fx", "api"); ok {
		t.Fatal("the saved choice is a Pokémon now: no mascot seat")
	}
	again := start(t, w, nil)
	again.send(tea.WindowSizeMsg{Width: 56, Height: 30})
	again.settle()
	if !strings.Contains(again.screen(), "#025 pikachu") {
		t.Fatalf("and a restart keeps it:\n%s", again.screen())
	}
}

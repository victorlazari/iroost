package panel

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/victorlazari/iroost/internal/pokemon"
	"github.com/victorlazari/iroost/internal/render"
)

func themed(mode string) func(*fakeWorld) {
	return func(w *fakeWorld) {
		w.theme.Mode = mode
		w.pets = Pets{Mode: mode, SleepAfter: 180, Of: map[string]int{"fx/api": 25, "fx/web": 143},
			Blocks: map[int]Sprite{25: {Awake: []string{"PIKAPIKAPI", "KAPIKAPIKA", "PIKAPIKAPI"}}}}
	}
}

func TestEverySessionsCardNamesItsPokemon(t *testing.T) {
	h, w := open(t, themed("text"))
	golden(t, "pets-text.txt", h)
	if !strings.Contains(h.screen(), "#025 pikachu") || !strings.Contains(h.screen(), "#143 snorlax") {
		t.Fatal(h.screen())
	}
	if len(w.petAsks) != 2 || w.petAsks[0] || !w.petAsks[1] {
		t.Fatalf("asked for the last run's rows, then for the refresh's: %v", w.petAsks)
	}
}

func TestSpritesStandBesideTheCards(t *testing.T) {
	h, _ := open(t, themed("sprite"))
	golden(t, "pets-sprite.txt", h)
	if !strings.Contains(h.screen(), "PIKAPIKAPI  ▸▹▹ api") {
		t.Fatal(h.screen())
	}
	if !strings.Contains(h.screen(), "▀████▀") {
		t.Fatal("a Pokémon with no art yet is a ball")
	}
}

func TestWithTheThemeOffTheCardsAreAsBefore(t *testing.T) {
	h, _ := open(t, nil)
	if strings.Contains(h.screen(), "#0") || strings.Contains(h.screen(), "zZz") {
		t.Fatal(h.screen())
	}
}

func TestTheThemeMenuChangesTheCardsAtOnce(t *testing.T) {
	h, w := open(t, themed("text"))
	h.send(tea.MouseClickMsg{X: 4, Y: 29, Button: tea.MouseLeft})
	h.choose("theme")
	asks := len(w.petAsks)
	w.pets.Mode = "off"
	h.choose("off")
	if strings.Join(w.themes, ",") != "off" || len(w.petAsks) != asks+1 || strings.Contains(h.screen(), "pikachu") {
		t.Fatalf("themes %v, asks %d→%d\n%s", w.themes, asks, len(w.petAsks), h.screen())
	}
}

func TestPChoosesASessionsPokemon(t *testing.T) {
	h, w := open(t, func(w *fakeWorld) {
		themed("text")(w)
		w.sprites = map[int][]string{25: {"PIKAPIKAPI", "KAPIKAPIKA", "PIKAPIKAPI"}}
	})
	h.key("p") // on fx/api: the theme first
	h.choose("pokemon")
	if h.title() != "Pokémon for api › " || len(h.choices()) != pokemon.Count {
		t.Fatalf("%q, %d choices", h.title(), len(h.choices()))
	}
	golden(t, "prompt-pokemon.txt", h)
	if !strings.Contains(h.screen(), "now #025 pikachu") || !strings.Contains(h.highlighted(), "025 pikachu") {
		t.Fatalf("it opens on the one it has:\n%s", h.screen())
	}
	if !strings.Contains(h.screen(), "KAPIKAPIKA") {
		t.Fatalf("and shows its sprite:\n%s", h.screen())
	}
	h.typed("snor")
	if got := h.choices(); len(got) != 1 || got[0] != "143" {
		t.Fatalf("%v", got)
	}
	if !strings.Contains(h.screen(), "▀████▀") || !strings.Contains(h.screen(), "its sprite is cut when it is chosen") {
		t.Fatalf("no sprite cut yet: the ball\n%s", h.screen())
	}
	h.key("enter")
	if strings.Join(w.chosen, ",") != "fx/api=143" {
		t.Fatalf("%v", w.chosen)
	}
	if h.title() != "" || strings.Count(h.screen(), "#143 snorlax") != 2 {
		t.Fatalf("the card shows it at once:\n%s", h.screen())
	}
}

func TestPOnAHeadingOrAPullRequestChoosesNothing(t *testing.T) {
	h, _ := open(t, themed("text"))
	h.key("home") // fx's heading
	h.key("p")
	if h.title() != "" {
		t.Fatalf("%q", h.title())
	}
}

func TestEscLeavesThePokemonAsItWas(t *testing.T) {
	h, w := open(t, themed("text"))
	h.key("p")
	h.key("esc")
	if len(w.chosen) != 0 || h.title() != "" {
		t.Fatalf("%v %q", w.chosen, h.title())
	}
}

// Kitty graphics: a picture is sent to the terminal once, past the renderer, and only then do the card's cells
// name it. Until then the card shows the half blocks.
func TestPicturesAreSentOnceThenTheCardsHoldTheirPlaceholders(t *testing.T) {
	h, w := open(t, func(w *fakeWorld) {
		themed("sprite")(w)
		w.pets.Pictures = map[int][]byte{25: []byte("png-25"), 343: []byte("png-sleep")}
	})
	want := pokemon.Transmit(25, []byte("png-25")) + pokemon.Transmit(343, []byte("png-sleep"))
	if len(h.raw) != 1 || h.raw[0] != want {
		t.Fatalf("one write holds every picture, in order of their ids: %d writes", len(h.raw))
	}
	view := h.m.View().Content
	if !strings.Contains(view, pokemon.Placeholder(25)[0]) || !strings.Contains(view, pokemon.Placeholder(25)[2]) {
		t.Fatal("api's card holds pikachu's picture")
	}
	if strings.Contains(view, pokemon.Placeholder(343)[1]) {
		t.Fatal("web has been idle for a minute only: it is awake, and its awake picture is not cut yet")
	}
	if !strings.Contains(h.screen(), "▀████▀") {
		t.Fatal("so its card holds the ball")
	}
	_ = w
}

func TestASleepingPokemonShowsItsSleepingPicture(t *testing.T) {
	h, w := open(t, func(w *fakeWorld) {
		themed("sprite")(w)
		w.raw["fx"] = rec("api", "idle", "0", "600", "", "opus", "/r/api", "task", "feat", "2", "", "") + session("web", "idle")
		w.pets.Pictures = map[int][]byte{25: []byte("a"), 225: []byte("z"), 143: []byte("s")}
	})
	view := h.m.View().Content
	if !strings.Contains(view, pokemon.Placeholder(225)[0]) || strings.Contains(view, pokemon.Placeholder(25)[0]) {
		t.Fatal("api has been idle for ten minutes: the sleeping picture")
	}
	if !strings.Contains(view, pokemon.Placeholder(143)[0]) {
		t.Fatal("web is awake")
	}
	// The next refreshes send nothing again, until ten minutes have passed (the terminal may have been reset).
	h.raw = nil
	h.key("r")
	h.settle()
	if len(h.raw) != 0 {
		t.Fatalf("sent again: %d", len(h.raw))
	}
	w.now = w.now.Add(10*time.Minute + time.Second)
	h.key("r")
	h.settle()
	if len(h.raw) != 1 {
		t.Fatalf("after ten minutes: %d writes", len(h.raw))
	}
}

func TestWithoutPicturesNothingIsWrittenPastTheRenderer(t *testing.T) {
	h, _ := open(t, themed("sprite"))
	if len(h.raw) != 0 {
		t.Fatalf("%q", h.raw)
	}
}

func TestMusicShowsAboveTheMenuLineAndItsButtonsWork(t *testing.T) {
	w := newWorld(t)
	rich(w)
	w.music = &render.Music{Playing: true, Name: "Song", Artist: "Band", Album: "Record", Pos: 30, Dur: 200, Volume: 50}
	h := start(t, w, func(o *Options) { o.Music = true })
	h.send(tea.WindowSizeMsg{Width: 56, Height: 30})
	h.settle()
	if strings.Contains(h.screen(), "♪") {
		t.Fatal("nothing is asked before the clock's first turn")
	}
	h.fire(tickMsg{})
	h.fire(tickMsg{})
	golden(t, "music.txt", h)
	y := h.lineOf("⏮")
	x := strings.Index(h.lines()[y], "⏭")
	h.send(tea.MouseClickMsg{X: len([]rune(h.lines()[y][:x])), Y: y, Button: tea.MouseLeft})
	if strings.Join(w.played, ",") != "next 0" {
		t.Fatalf("%v", w.played)
	}
	w.music.Name = "Next song"
	if h.fire(musicMsg{}) != 0 || h.fire(askMusicMsg{}) != 1 || !strings.Contains(h.screen(), "Next song") {
		t.Fatalf("a moment later the block is asked for again:\n%s", h.screen())
	}
	bar := h.lineOf("0:30")
	h.send(tea.MouseClickMsg{X: 3 + 4 + 1 + 20, Y: bar, Button: tea.MouseLeft})
	if w.played[len(w.played)-1] != "seek 100" {
		t.Fatalf("the bar is 40 cells for 200 s: %v", w.played)
	}
	// The last screenful of the list ends above the block.
	h.key("end")
	if !strings.Contains(h.highlighted(), "1 more pull request") {
		t.Fatalf("the last row shows:\n%s", h.screen())
	}
	w.music = nil
	h.fire(tickMsg{})
	h.fire(tickMsg{})
	if strings.Contains(h.screen(), "♪") {
		t.Fatal("Spotify stopped: the block goes")
	}
}

func TestWithoutSpotifyNothingIsAsked(t *testing.T) {
	h, w := open(t, func(w *fakeWorld) { w.music = &render.Music{Name: "Song", Dur: 1} })
	h.fire(tickMsg{})
	h.fire(tickMsg{})
	if strings.Contains(h.screen(), "♪") {
		t.Fatal("IROOST_SPOTIFY=off, or not a Mac: no block")
	}
	_ = w
}

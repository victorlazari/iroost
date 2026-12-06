package legacy

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/victorlazari/iroost/internal/alert"
	"github.com/victorlazari/iroost/internal/collect"
	"github.com/victorlazari/iroost/internal/profile"
	"github.com/victorlazari/iroost/internal/spotify"
)

func petRows() []collect.Rows {
	return []collect.Rows{{Profile: "fx", Kind: profile.Local, Health: collect.Online, Sessions: []collect.Session{
		{Name: "api", State: collect.Work, IdleSecs: 5},
		{Name: "web", State: collect.Idle, IdleSecs: 400},
	}}}
}

// env sets what the bridge reads from the shell and which programs it finds.
func (f fixture) env(vars map[string]string, programs ...string) {
	f.Getenv = func(k string) string { return vars[k] }
	f.Has = func(name string) bool { return strings.Contains(" "+strings.Join(programs, " ")+" ", " "+name+" ") }
}

func (f fixture) art(t *testing.T, n string, files ...string) {
	for _, name := range files {
		f.put(t, "pokemon-art/"+n+"/"+name, "1\n2\n3\n")
	}
}

func TestPetsGivesEverySessionItsPokemonAndKeepsIt(t *testing.T) {
	f := newFixture(t)
	f.env(map[string]string{"IROOST_POKEMON": "text", "IROOST_POKEMON_SLEEP": "60"})
	f.put(t, "pokemon/fx/web", "143")
	p := f.Pets(petRows(), nil, false)
	if p.Mode != "text" || p.SleepAfter != 60 || p.Of["fx/web"] != 143 || p.Of["fx/api"] == 0 || p.Of["fx/api"] == 143 {
		t.Fatalf("%+v", p)
	}
	if got := strings.TrimSpace(f.get(t, "pokemon/fx/api")); got == "" {
		t.Fatal("the one it was given is kept")
	}
	if p.Pictures != nil || len(p.Blocks) != 0 {
		t.Fatalf("text tags need no art: %+v", p)
	}
	if f.has("web-sessions.json") || len(f.called(t)) != 0 {
		t.Fatal("no browser, and not a refresh: nothing written, nothing cut")
	}
}

func TestOffGivesNoPokemon(t *testing.T) {
	f := newFixture(t)
	f.env(map[string]string{"IROOST_POKEMON": "off"})
	if p := f.Pets(petRows(), nil, true); p.Mode != "off" || len(p.Of) != 0 || f.has("pokemon") {
		t.Fatalf("%+v", p)
	}
}

func TestSpritesNeedTheToolsThatCutThemAndATerminalThatDrawsThem(t *testing.T) {
	for _, c := range []struct {
		name     string
		vars     map[string]string
		programs []string
		mode     string
		pictures bool
	}{
		{"no ImageMagick", map[string]string{"TERM_PROGRAM": "ghostty"}, []string{"curl"}, "text", false},
		{"no curl", map[string]string{"TERM_PROGRAM": "ghostty"}, []string{"magick"}, "text", false},
		{"Ghostty", map[string]string{"TERM_PROGRAM": "ghostty"}, []string{"curl", "magick"}, "sprite", true},
		{"Ghostty by its folder", map[string]string{"GHOSTTY_RESOURCES_DIR": "/x"}, []string{"curl", "convert"}, "sprite", true},
		{"kitty", map[string]string{"KITTY_WINDOW_ID": "1"}, []string{"curl", "magick"}, "sprite", true},
		{"through tmux", map[string]string{"TERM_PROGRAM": "ghostty", "TMUX": "/tmp/x"}, []string{"curl", "magick"}, "text", false},
		{"another terminal", map[string]string{"TERM_PROGRAM": "Apple_Terminal"}, []string{"curl", "magick"}, "text", false},
		{"half blocks asked for", map[string]string{"TMUX": "/tmp/x", "IROOST_POKEMON_IMAGES": "halfblocks"}, []string{"curl", "magick"}, "sprite", false},
		{"pictures refused", map[string]string{"TERM_PROGRAM": "ghostty", "IROOST_POKEMON_IMAGES": "0"}, []string{"curl", "magick"}, "sprite", false},
		{"pictures forced", map[string]string{"TMUX": "/tmp/x", "IROOST_POKEMON_IMAGES": "1"}, []string{"curl", "magick"}, "sprite", true},
		{"the menu's text", map[string]string{"TERM_PROGRAM": "ghostty", "IROOST_POKEMON": "text"}, []string{"curl", "magick"}, "text", false},
	} {
		f := newFixture(t)
		f.env(c.vars, c.programs...)
		p := f.Pets(petRows(), nil, false)
		if p.Mode != c.mode || (p.Pictures != nil) != c.pictures {
			t.Errorf("%s: mode %s, pictures %v", c.name, p.Mode, p.Pictures != nil)
		}
	}
}

func TestSpritesComeWithTheirBlocksAndPictures(t *testing.T) {
	f := newFixture(t)
	f.env(map[string]string{"TERM_PROGRAM": "ghostty"}, "curl", "magick")
	f.put(t, "pokemon/fx/api", "25")
	f.put(t, "pokemon/fx/web", "143")
	f.art(t, "0025", "term.ans", "term.png", "term-sleep.png")
	f.put(t, "pokemon-art/0025/term-sleep.ans", "z\nz\nz\n")
	p := f.Pets(petRows(), nil, true)
	if got := p.Blocks[25]; strings.Join(got.Awake, "") != "123" || strings.Join(got.Asleep, "") != "zzz" {
		t.Fatalf("%+v", got)
	}
	if string(p.Pictures[25]) != "1\n2\n3\n" || string(p.Pictures[225]) != "1\n2\n3\n" || len(p.Pictures) != 2 {
		t.Fatalf("%v", p.Pictures)
	}
	if _, ok := p.Blocks[143]; ok {
		t.Fatal("snorlax is not cut yet")
	}
	// The art that is missing is cut in the background, by the zsh tool.
	if got := waitCalls(t, f, 1); len(got) != 1 || got[0] != "||_art 143" {
		t.Fatalf("%q", got)
	}
}

func TestOnlyARefreshCutsArtAndThreeAtATime(t *testing.T) {
	f := newFixture(t)
	f.env(map[string]string{"TERM_PROGRAM": "ghostty"}, "curl", "magick")
	rows := petRows()
	for _, n := range []string{"a", "b", "c", "d", "e"} {
		rows[0].Sessions = append(rows[0].Sessions, collect.Session{Name: n})
	}
	f.Pets(rows, nil, false)
	if len(f.called(t)) != 0 {
		t.Fatalf("the last run's rows cut nothing: %v", f.called(t))
	}
	f.Pets(rows, nil, true)
	if got := waitCalls(t, f, 3); len(got) != 3 {
		t.Fatalf("%q", got)
	}
}

func TestARefreshWritesTheBrowserStripsFile(t *testing.T) {
	f := newFixture(t)
	f.env(map[string]string{"IROOST_POKEMON": "text"}, "curl", "magick")
	f.put(t, "pokemon/fx/api", "25")
	f.put(t, "pokemon/fx/web", "143")
	f.put(t, "remote/session", "uuid=abc\ngwpid=77\n")
	f.Args = func(int) string { return "/x/iroost remote serve --listen 1 --base /abc/ --more" }
	f.Pets(petRows(), map[string]alert.Kind{"fx/web": alert.Done, "fx/api": alert.Done}, true)
	var got struct {
		At       int64
		Sessions []struct {
			Key, State string
			Idle, Dex  int
			Done       bool
		}
	}
	if err := json.Unmarshal([]byte(f.get(t, "web-sessions.json")), &got); err != nil {
		t.Fatal(err)
	}
	if got.At == 0 || len(got.Sessions) != 2 {
		t.Fatalf("%+v", got)
	}
	api, web := got.Sessions[0], got.Sessions[1]
	if api.Key != "fx/api" || api.State != "work" || api.Done || api.Dex != 25 || api.Idle != 5 {
		t.Fatalf("a working session is never done: %+v", api)
	}
	if web.Key != "fx/web" || web.State != "idle" || !web.Done || web.Dex != 143 || web.Idle != 400 {
		t.Fatalf("%+v", web)
	}
	// The strip walks sprites even when the panel shows text tags: their art is cut for it.
	if got := waitCalls(t, f, 2); len(got) != 2 {
		t.Fatalf("%q", got)
	}
}

func TestSetPokemonKeepsTheChoiceAndCutsItsArt(t *testing.T) {
	f := newFixture(t)
	f.env(nil, "curl", "magick")
	f.SetPokemon("fx", "api", 25)
	if f.get(t, "pokemon/fx/api") != "25" {
		t.Fatal(f.get(t, "pokemon/fx/api"))
	}
	if got := waitCalls(t, f, 1); len(got) != 1 || got[0] != "||_art 25" {
		t.Fatalf("%q", got)
	}
	// One that is cut already is not cut again, and without the tools nothing is.
	f.art(t, "0007", "term.png")
	f.SetPokemon("fx", "api", 7)
	f.env(nil)
	f.SetPokemon("fx", "api", 9)
	f.env(nil, "curl", "magick")
	f.SetPokemon("fx", "api", 25)
	if got := waitCalls(t, f, 2); len(got) != 2 || got[1] != "||_art 25" {
		t.Fatalf("%q", got)
	}
	time.Sleep(200 * time.Millisecond)
	if got := f.called(t); len(got) != 2 {
		t.Fatalf("%q", got)
	}
	f.SetPokemon("fx", "api", 152)
	if f.get(t, "pokemon/fx/api") != "25" {
		t.Fatal("152 is no Pokémon here")
	}
}

func TestSpritesAreTheOnesCutSoFar(t *testing.T) {
	f := newFixture(t)
	f.art(t, "0025", "term.ans")
	f.put(t, "pokemon-art/0007/term.ans", "only\ntwo\n")
	f.put(t, "pokemon-art/.tmp-0009/term.ans", "1\n2\n3\n")
	got := f.Sprites()
	if len(got) != 1 || strings.Join(got[25], "") != "123" {
		t.Fatalf("%v", got)
	}
}

func TestMusicIsTheTrackWithItsCover(t *testing.T) {
	f := newFixture(t)
	if f.Music(context.Background()) != nil {
		t.Fatal("no Spotify here")
	}
	dir := filepath.Join(f.Paths.State, "spotify")
	var ran []string
	f.Player = spotify.Player{Dir: dir,
		Run: func(_ context.Context, name string, args ...string) (string, error) {
			ran = append(ran, name+" "+args[len(args)-1])
			return "playing\x1fSong\x1fBand\x1fRecord\x1f30\x1f200000\x1fhttps://i.scdn.co/a\x1f50", nil
		},
		Get: func(context.Context, string) ([]byte, error) { return nil, os.ErrNotExist }}
	mu := f.Music(context.Background())
	if mu == nil || !mu.Playing || mu.Name != "Song" || mu.Artist != "Band" || mu.Album != "Record" || mu.Pos != 30 || mu.Dur != 200 ||
		mu.Volume != 50 || mu.Cover != nil {
		t.Fatalf("%+v", mu)
	}
	f.Play(context.Background(), "seek", 9)
	if ran[len(ran)-1] != `osascript tell application "Spotify" to set player position to 9` {
		t.Fatalf("%v", ran)
	}
}

func TestWithoutTheToolsThatCutNothingIsCut(t *testing.T) {
	f := newFixture(t)
	f.env(map[string]string{"IROOST_POKEMON": "sprite", "IROOST_POKEMON_IMAGES": "halfblocks"})
	f.Pets(petRows(), nil, true)
	// Nor for text tags with no browser to show a strip: nobody would see the art.
	f.env(map[string]string{"IROOST_POKEMON": "text"}, "curl", "magick")
	f.Pets(petRows(), nil, true)
	time.Sleep(200 * time.Millisecond)
	if got := f.called(t); len(got) != 0 {
		t.Fatalf("%q", got)
	}
}
